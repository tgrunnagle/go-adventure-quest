# Concurrency model and several pods

> **Covers**: The locks and goroutines of the server, and how several backend pods pass requests for
> a room to the pod that holds it.
>
> **Code**: [`backend/pkg/engine/server/server.go`](../../../backend/pkg/engine/server/server.go),
> [`backend/pkg/engine/server/game_room.go`](../../../backend/pkg/engine/server/game_room.go),
> [`backend/pkg/engine/server/room_manager.go`](../../../backend/pkg/engine/server/room_manager.go),
> [`backend/pkg/engine/server/peers.go`](../../../backend/pkg/engine/server/peers.go),
> [`backend/pkg/engine/server/room_directory.go`](../../../backend/pkg/engine/server/room_directory.go),
> [`backend/pkg/engine/server/message_handlers.go`](../../../backend/pkg/engine/server/message_handlers.go),
> [`backend/pkg/engine/server/object_manager.go`](../../../backend/pkg/engine/server/object_manager.go)
>
> **Related**: [Server, rooms and events](rooms.md), [WebSocket protocol](websocket.md), [HTTP
> API](http-api.md), [SIEM events and client limits](siem-and-limits.md), [Worlds](worlds.md), [Zones and passages](zones.md)

## Concurrency Model

| Scope | Lock | Location | Protects |
|-------|------|----------|----------|
| Server | `serverLock` | [server.go](../../../backend/pkg/engine/server/server.go) | Connection maps, what each connection was last sent of the [party](websocket.md#websocket-protocol), activity tracking, the [enemy controllers](enemy-control.md) and their tokens |
| Room | `simLock` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) | The room's simulation: one event, reset, join, leave or state read at a time. Also every other field of `GameRoom` whose comment says `simLock` guards it, such as `updateSeq`, and the state of its [rules](ruleset.md#when-the-room-calls-the-rules), such as the stats |
| Room | `LockObject` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) | Player list and the connections of its players, episode and training start time, and the [game master](game-master.md#game-master) |
| Room | both `simLock` and `LockObject` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) | `closed`, whether the room is [about to be removed](rooms.md#closing-a-room): written with both held, read with either |
| World | `world.lock` | [world.go](../../../backend/pkg/engine/server/world.go) | What the rooms of a [world](zones.md) share: its name, its members with the room of each, when each was connected, the newest saved state, the number of the saved zones (`zonesRevision`), which the rules [ask for](main-quest.md#who-has-fallen) under `simLock`, what players that left have left behind, such as [cooldowns](progression.md#active-skills) (`keepsakes`), the revision, the number of the last `Party`, and whether it is closing. Its holder takes no other lock but that of the saver |
| World saver | `worldSaver.lock` | [world_saver.go](../../../backend/pkg/engine/server/world_saver.go) | The documents of [worlds](worlds.md#saving) that wait to be written. Its holder takes no other lock and does not wait for the database, so a document is handed on under `world.lock` |
| Stepped room | `stepLock` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) | One step at a time per stepped room |
| Room random | `lockedRand.mu` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) | Per-room random source (`*rand.Rand` is not concurrency-safe) |
| Spectator throttling | `SpectatorThrottler.mu` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) | The time of the last spectator update |
| SIEM event limit | `roomEventLimit.mu` | [siem_events.go](../../../backend/pkg/engine/server/siem_events.go) | The times of a room's last [events of one kind](siem-and-limits.md), as deaths or moves to another zone. Its holder takes no other lock |
| Room manager | `roomLock` | [room_manager.go](../../../backend/pkg/engine/server/room_manager.go) | The room registry (`gameRooms`) and the count of stepped rooms, so the room limits are checked in the same hold that adds a room. Also the version of the pod's [room list](#room-directory), so a higher version never has older rooms. And the codes of all worlds, and the places kept for rooms of worlds that are being made or woken (`openings`), which count for the limits |
| Room directory | `roomDirectory.mu` | [room_directory.go](../../../backend/pkg/engine/server/room_directory.go) | The room lists of the other pods, and which addresses are the pod itself. Its holder takes no other lock and makes no network call |
| Connection | `WriteMutex` | [server.go](../../../backend/pkg/engine/server/server.go) | Concurrent WebSocket writes |
| GameObject | `Mutex` | [base_game_object.go](../../../backend/pkg/engine/game_objects/base_game_object.go) | State read/write |
| ObjectManager | `Mutex` | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) | Object collection and its insertion order |
| EventManager | `mutex` | [event_manager.go](../../../backend/pkg/engine/server/event_manager.go) | Subscription lists |

**Simulation lock:** a lock per room (`simLock`). Its holder is the only one that advances or
changes the room's simulation. The ticks and inputs of a wall-clock room arrive on separate
goroutines, and these hold the lock from start to end:
- Handling an event with everything it raises and counts (`applyEvent` in
  [message_handlers.go](../../../backend/pkg/engine/server/message_handlers.go)), so two ticks never work
  on the same object.
- A reset (`reset`), a join (`takeIn`) and a leave (`RemovePlayer`), also those of a player that goes to another zone. A
  rename by the game master with its check (`rename`) too. An event is applied before a reset or after it,
  never across it, so no bolt from before a reset survives it.
- Reading the states that go into an update and taking its `seq`: `eventUpdate` applies an event and
  reads the states it changed in one hold, `fullUpdate` reads all of them. `/state` and
  `/api/training/step` read theirs under it too (`getTimedObjectStates`, `steppedResult`).
- Advancing a stepped room's manual clock by a tick (`stepTick` in
  [http_handlers.go](../../../backend/pkg/engine/server/http_handlers.go)).

When ticks fall behind, the waiting ones run one after another. Each moves the room to the sim
clock's time by then, so a late one does little.

**Lock order:** `stepLock`, then `simLock`, then `LockObject`, then
the ObjectManager's `Mutex` or `world.lock`, and after that one the saver's. Nothing that holds one of the later ones waits for `simLock`. **Nobody holds the
`simLock` of two rooms:** a player leaves one [zone](zones.md#the-way-of-a-hero) and joins the next in two holds, and is on its way in between. No
connection is written to while it is held: an update is queued after its release, and each
connection is written to on a goroutine of its own (`writeToRoomConnection`), so one that stopped
reading holds up only itself, and a write that takes longer than 10 s closes the connection
(`Connection.writeLocked()`, `WEBSOCKET_WRITE_TIMEOUT`). The deadline is for each write, and nothing
limits how many wait for `WriteMutex`: the goroutines of a client that reads, but more slowly than
its updates come, pile up until it disconnects. A connection's `WriteMutex` comes before
`serverLock`: `writeToRoomConnection` checks, holding both, that the connection is still in the
room, and `handleControlEnemies` takes a room's enemies and answers before any update. So never write to a connection, or wait for its `WriteMutex`, while holding `serverLock`.
Two more hold it around a change of `connectionsByRoom` and the message that tells the client: `connectTo` for a rejoin, and `tellMove` for a connection that
follows its player to another zone. Nobody who holds a `WriteMutex` puts anything into the update queues, whose workers may wait for it.
`serverLock` comes before a room's `LockObject`: the cleanup asks a room whether it has people, and
the server tells a world who has a connection, while holding it. So a holder of `LockObject`, `simLock` or `world.lock`
never waits for `serverLock`.

**Joins and rejoins of one name or account** can race, and one hold of `world.lock` decides each, for all zones. `admit` finds the
player of the [name or account](rooms.md#usernames), checks that it has no connection and puts the new player in its place among the members
in one hold. The object of the old one goes after that, in the room where it is. `claimConnection` finds the player of a rejoin,
checks its token and marks it as connected in one hold. So a rejoin either comes first, and the joins are
refused, or finds its player gone. `registerPlayer` calls it with `serverLock` held, and records the connection
in `connectionsByRoom` before it lets go, so `syncConnectedPlayersLocked` never misses it.
`forgetLost` checks that a player has no connection and takes it out of the members in one hold too, with `simLock` and `LockObject` of its room around
it.

**On its way:** a member without a room is on its way between two zones. Its `settled` channel is closed when it has arrived, or is no
member any more. `zoneOf` waits for that, so whoever calls it holds no lock. An exit, a lost connection and a rejoin do.

**The keys of a lost connection** are released after `serverLock` is free, so its player may be back by then.
`releaseLostKeys` asks the world for a connection and releases in one hold of `simLock`: the keys that a player presses
on a new connection come after that, and it keeps them.

`serverLock` also comes before the RoomManager's `roomLock`, and `RemoveGameRoom` stops the room's tick loop
and waits for it with `roomLock` held. The holder of `roomLock` takes no other lock but the SIEM queue's
(`onAdd` of `AddGameRoomBelowLimit` and `finishOpening`). The cleanup takes `serverLock` only to look for the
reason to remove a room and to forget it, and not while it waits for the database or closes the room.

**Worlds:** taking what has changed from the rules is in the same hold of `simLock` as the change. Putting it into the state of the
world, taking the document and handing it on are one hold of `world.lock`, so the
revisions of a world are in the order of its changes, whichever zone they are in. No lock is held while the server waits for the database.
A world wakes once however many join: the first keeps the place of its rooms under `roomLock` (`startWaking`),
and the others wait for them (`opening.done`).

**Objects:** an object's `Mutex` guards each state value for readers without the simulation lock. The
[rules](ruleset.md#when-the-room-calls-the-rules) run under `simLock` alone, and so do the fields of the
quest's actors, which only `Actor.publish()` copies into the state. An object may read the ObjectManager
from inside an event, so its `GetState` is never called with the manager's `Mutex` held, and an event never
takes `simLock` or `LockObject`.

**Pattern:** Per-room tick goroutine (none for stepped rooms, which advance on the request goroutine
of `/api/training/step`) + per-connection read goroutine, and one that sends its
[pings](websocket.md#websocket-protocol) + one goroutine per world, but not for training, that sends its `Party` messages (`runParty()`) + worker goroutines for update queues.

**Client limits:** `clientLimits.mu` guards what is remembered of the clients
([client_limits.go](../../../backend/pkg/engine/server/client_limits.go)). Its holder takes no other lock
but that of the SIEM queue. The open rooms of a client are counted under the `RoomManager`'s
`roomLock`, in the same hold that adds the room. The holder of `roomLock` never takes
`clientLimits.mu`.

**SIEM events:** emitting one only puts a record into a queue in memory, so it is allowed while any
lock is held. The queue's own lock comes last. A goroutine of its own sends what is queued (see
[SIEM Events](siem-and-limits.md#siem-events)).

## Several Pods

The backend can run as several pods behind one address, and a game can be joined and played through
any of them. Implemented in [peers.go](../../../backend/pkg/engine/server/peers.go) and
[room_directory.go](../../../backend/pkg/engine/server/room_directory.go).

- **Owner**: the backend pod whose memory holds a room. It is the pod that created it, for the
  room's whole life.
- **Peer**: any backend pod of the same deployment, the asking one included.
- **Pass on**: to send a request to the owner and return the owner's answer.

`BACKEND_PEERS_HOST` names a DNS name that resolves to the address of every peer; in Kubernetes that
would be a headless Service (this repository has no manifests yet). All peers serve on port 4000, and
their room directories on port 4002. Without the variable, as under docker compose and in training,
a server never looks beyond itself: it has no directory, runs no rounds and leaves port 4002 closed.
A server with the variable cannot have a [database](worlds.md#one-server-for-a-database), and does not start with
both.

**Finding the owner:** a request for a room that the pod does not hold comes to `passOn` at the
point where the answer would be "Room not found". All checks before that, such as of the method, the
body of a join and the presence of a token, are made by the pod the request reached.

1. If the pod's [room directory](#room-directory) names an owner, by the room's ID or its code, the
   pod asks that peer alone with `GET /internal/rooms?code=<code>` or `?id=<roomId>`. On 204 it is
   the owner. The pod asks before it sends the request, as a join must never be sent twice. This
   needs no DNS.
2. If the directory does not know the room, such as one made a moment ago, or the peer answers 404,
   or it cannot be asked, the pod resolves the peers, asks all of them at once in the same way, and
   takes the first that answers 204.

A peer answers from its own memory only. After the second step:

| Peers | Answer to the client |
|-------|----------------------|
| One holds the room | The owner's |
| All answer that they do not hold it | "Room not found", as from a single server |
| None holds it and one could not be asked, or the name does not resolve | 503, "Game server unavailable" |
| The owner cannot be reached, or closes the connection before it answers | 503, "Game server unavailable" |

**A new room's code:** a create asks the peers in the same way whether one holds the code the room
drew, and draws again if so (`Server.addRoomWithFreeCode()` in
[server.go](../../../backend/pkg/engine/server/server.go)). It asks before it takes `roomLock`, under which
`AddGameRoomBelowLimit` then checks the code against the pod's own rooms, so no lock is held during
a network call. If the peers cannot be asked, the create logs that once, asks no more and checks
only its own rooms, so a pod that is down delays a create by at most 2 s and never stops it.
While a peer cannot be asked, two rooms on different pods can get the same code. Two creates that
draw the same code on different pods at the same moment can too, even when every peer answers,
because neither has added its room when the other asks.

**Passing on:** the body goes along whole, up to 1 MiB; a longer one gets 400. The request carries
`X-Adventure-Quest-Forwarded: 1`, and a pod that receives the header answers by itself, so a request is
passed on at most once. Anyone can send the header, so it proves nothing about the sender. A
passed-on request is never sent again: a join whose answer was lost may have added its player. A
request that could not be passed on leaves one line in the log, without its query, which can hold a
player token.

**WebSockets:** `/ws` does the same before the upgrade, for the room in `roomId`. The pod then
copies the bytes of the connection both ways and reads no message. It logs one line when it passes a
connection on and one when that ends. When either end closes, the other end closes too. If the owner
is lost, the client sees a connection that ended without a close frame, and tries to connect again.
If no peer holds the room, the pod takes the connection itself, and `RejoinGame` gets "Room not
found".

| Timeout | Time |
|---------|------|
| Asking the owner that the directory names | 1 s |
| Resolving and asking all peers, together | 2 s |
| A directory round, resolving included | 2 s |
| Connecting to a peer | 1 s |
| The owner's start of its answer. Adding a bot may take it 10 s | 12 s |

### Room directory

- **Room directory**: what a pod knows about which peer owns which rooms. It has at most one room
  list per owner, by the owner's address, and never the pod's own rooms.
- **Room list**: the IDs and codes of all rooms one owner holds at one moment. It is always
  complete, so a room that is missing from a newer list is closed.
- **Round**: one exchange, in which a pod copies the directory of one other pod.

**Rounds:** 2 s after a round has ended the next one starts (`StartDirectoryRounds`, which `main`
calls). The pod resolves the peers, chooses one at random and copies its answer to `GET
/internal/roomDirectory`, of at most 1 MiB. The answer has the peer's own room list and the lists it
learned from others, so what a pod knows spreads without every pod asking every other. Only the pod
that asks learns something. An address that turns out to be the pod itself is remembered and not
asked again. A failed round changes nothing. The log says so once when 5 rounds in a row have
failed, and once when a round next works.

```json
{"own": {"server": "<random ID of the process>", "version": 17, "rooms": [{"id": "<roomId>", "code": "ABCD"}]},
 "learned": [{"server": "...", "version": 9, "address": "<ip>:4000", "ageMs": 1800, "rooms": []}]}
```

**How rooms leave the directory:** nobody announces a closed room or a lost pod.

- A newer list of an owner replaces the older one whole. The list from the owner itself always
  does, one learned through another pod only with a higher `version`. So an old copy cannot bring a
  closed room back. The version rises with every answer of the owner and starts at the time its
  process started, so it rises when the server restarts too.
- When an owner answers a lookup with 404, the pod forgets that room at once.
- After each resolve that works, for a round or for a request, the lists of addresses that are no
  longer peers are dropped. A learned list of such an address is ignored.
- A list is dropped 30 s after its owner made it: it is neither used nor passed on. This covers an
  owner that is in DNS but does not answer, and a time without DNS. Lists carry their age and not a
  time, so the clocks of two nodes are never compared. The age counts from before the request, so it
  may be too high but never too low.

**Port 4002** serves the directory and nothing else, and is not authenticated. The directory has
every room code, and a password has only 4 characters, so the port is in no Service: the pods dial
each other's addresses, and neither the tunnel nor the frontend can reach it. A program inside the
cluster can. If the pods cannot reach each other's port 4002, as under a network policy or while a
rollout still runs pods without it, the rooms are found by asking all peers.

### Lost pods, DNS and limits

**A lost pod** ends the games it owns, as rooms are only in memory. A player of another pod's game
who plays through the lost pod loses the connection for a moment, and the client connects again
through another pod. With N pods, about (N-1)/N of the players play through a second pod. The other
pods drop its rooms from their directories with the first resolve that no longer lists it.

**DNS lags behind the pods**, by about 2 s in kind, whose CoreDNS does not cache the names of the
cluster. Where it does, the lag can reach the time to live of the cached answer. Until a new pod is
listed, its rooms are "Room not found" on the others. While a deleted one is still listed, an
unknown room gets 503 instead of 404. While the name does not resolve at all, rooms in the directory
are still found, until their list is 30 s old.

**What stays per pod:** the limit of 50 rooms, the [client
limits](siem-and-limits.md#client-limits), `/api/training/sessions` and `/api/training/step`. A
refused request leaves its [SIEM event](siem-and-limits.md#siem-events) on the pod that refused it,
so one without a token for a room on another pod has no `room.id`.

`/internal/rooms` is not authenticated. With the Cloudflare tunnel, which routes every path of the
API hostname to the backend, anyone can call it. It tells no more than `/api/joinGame` does, which
answers 404 only for an unknown code.
