# Settings and the game master

> **Covers**: The game master role, and the settings of a room that it can change.
>
> **Code**: [`backend/pkg/engine/server/game_master.go`](../../../backend/pkg/engine/server/game_master.go),
> [`backend/pkg/engine/server/settings.go`](../../../backend/pkg/engine/server/settings.go),
> [`backend/pkg/engine/server/settings_handlers.go`](../../../backend/pkg/engine/server/settings_handlers.go)
>
> **Related**: [Server, rooms and events](rooms.md), [Zones and passages](zones.md), [HTTP API](http-api.md), [Bot players and the Bot
> Action API](bot-api.md), [WebSocket protocol](websocket.md)

## Settings

**Settings** are the choices of a room that its game master can change while it runs. The only one
is the name, `roomName`, which is that of the whole [world](zones.md): the `world` keeps it in `name`, which `world.lock` guards
and `RoomName()` reads. A training room has a name too, but no settings: nobody can change it.

`PUT /api/rooms/{id}/settings` (see [HTTP API](http-api.md#http-api)) changes them, at once
(`rename()` in [settings.go](../../../backend/pkg/engine/server/settings.go)). A request without `roomName`
keeps the name. The check of the game master and the change are one hold of `simLock`, with
`LockObject` taken inside it for the role, so the role cannot pass in between. A
change sends a full update with the new `settings` to every zone; one that changes nothing sends none.

## Game master

Each room has a game master, so each [zone](zones.md) of a world has its own, and only it may add and remove the room's bots and change the room's
[settings](#settings). Implemented in [game_master.go](../../../backend/pkg/engine/server/game_master.go).

- **Game master**: the player or spectator of a room who may manage its bots and change its
  [settings](#settings). Not the owner of a room, which is the pod that holds it (see [Several
  Pods](concurrency.md#several-pods)), nor its creator, the client that the limit of open rooms
  counts (see [Client Limits](siem-and-limits.md#client-limits)).
- **Candidate**: who the role can pass to (`gameMasterCandidatesLocked()`): a player with an open
  connection that is no [bot player](bot-api.md#bot-players). Only while there is no such player, a
  spectator with an open connection. A bot player never is one, and in a training or stepped room a
  spectator never is: the room's client may drive it over HTTP without a connection, and whoever
  watches would take the role over after 30 s.

The server keeps no other role. A closed browser tab sends no exit, so its player or spectator stays
in the room [without a connection](rooms.md#without-a-connection) for 60 s, and the role passes on before that:

- The player who created the world is the game master of its first zone from the start.
- Every other zone, and each of a [world](worlds.md#waking) that wakes, starts without a game master, whoever had the role
  before. The first candidate that is connected there gets it, also one that comes from another zone.
- A game master that goes to another zone loses the role, which passes on at once as when it exits.
- The role passes to a random candidate when the game master exits (`RemovePlayer`), or has had no
  connection for 30 s (`GameMasterTimeout`). A creator that has not connected yet counts as without
  a connection from its join on. `runPlayerChecks()` looks once a second, so the role passes 30
  to 31 s after the loss.
- Without a candidate, a game master that is still in the room keeps the role. After 30 s without a
  connection, the next candidate to connect gets it, which may be the same player.
- If the game master exits and there is no candidate, as when only bot players and people without a
  connection are left, the room has none. The next candidate to connect gets the role.
- A game master that switches between playing and spectating keeps the role and its rights (see
  [Role switch](rooms.md#role-switch)).
- A spectator that has the role keeps it when a player joins or connects. The role passes from it
  only as from a player.
- Who joins with the [name](rooms.md#usernames) of a game master without a connection takes its place, and
  the role with it if it comes into the same zone. A bot player does not: then the role passes on as when the game master exits.
- A player that lost the role and comes back is an ordinary player. A player that rejoins within 30
  s keeps it.
- Choosing and setting the role is one step, under `LockObject`, in the same hold that removes a
  player that exits. So two exits at the same moment leave exactly one game master, who is in the
  room.
- The role ends with the room. A reset of the room does not change it.
- Every full update names the game master (`gameMasterId` and `gameMasterName`, see [WebSocket
  Protocol](websocket.md#websocket-protocol)), and a change of the role sends one at once.
- The room learns who has a connection from the server: after each change to `connectionsByRoom`,
  and under `serverLock`, the server hands it the set of players with a connection
  (`syncConnectedPlayersLocked()`), for all zones of the world, so the two never disagree, also when a connection moves to
  another player. It reads the wall clock for this, which tests replace (`withWallClock()`).
