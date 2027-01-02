# WebSocket protocol

> **Covers**: The WebSocket messages between clients and the server, and the updates the server
> sends.
>
> **Code**:
> [`backend/pkg/engine/server/message_handlers.go`](../../../backend/pkg/engine/server/message_handlers.go),
> [`backend/pkg/engine/server/server.go`](../../../backend/pkg/engine/server/server.go),
> [`backend/pkg/engine/server/party.go`](../../../backend/pkg/engine/server/party.go),
> [`backend/pkg/engine/types/api_types.go`](../../../backend/pkg/engine/types/api_types.go)
>
> **Related**: [HTTP API](http-api.md), [Login](login.md), [Control of enemies in live games](enemy-control.md), [Concurrency model and several pods](concurrency.md), [Zones and passages](zones.md), [Settings
> and the game master](game-master.md), [API client and WebSocket
> communication](../frontend/protocol.md), [Game client, bots and Bot
> Service](../bot/bots-and-service.md)

## WebSocket Protocol

Message handlers: [message_handlers.go](../../../backend/pkg/engine/server/message_handlers.go)

**Connection URL:** a client opens one connection per game and names its room in the URL, as
`/ws?roomId=<roomId>`. The `RejoinGame` message that follows joins the connection to the room that the player is in, which may be another [zone](zones.md) of the same world; the Bot
Service's [enemy controller](enemy-control.md) sends `ControlEnemies` instead. With
[several pods](concurrency.md#several-pods), `roomId` takes the connection to the pod that holds the
room, and the upgrade is refused with 503 if that pod cannot be found or reached. A client that
leaves `roomId` out stays on the pod it reached, which works only if that pod holds the room.
The upgrade accepts every origin (`upgrader.CheckOrigin` in
[server.go](../../../backend/pkg/engine/server/server.go)), so any web page can open a game connection,
and the HTTP endpoints send `Access-Control-Allow-Origin: *` (see [client
limits](siem-and-limits.md#client-limits) for what bounds a client).

**Envelope:** every message in either direction is `{type, payload}` (`types.Message`). The server
only logs a message whose `type` it does not know or whose payload does not parse
(`handleConnection()` in [server.go](../../../backend/pkg/engine/server/server.go)), and answers nothing.

**With login** a connection that joins no room within 10 s is closed, and so is one that sends a message over 64 KiB (see
[Login](login.md#what-is-checked-where)).

**Deadline of a write:** a write to a connection that takes longer than 10 s
(`WEBSOCKET_WRITE_TIMEOUT`) closes the connection, without a close frame, and it then counts as lost.
So a client has to keep reading.

**Pings:** the server pings every connection every 10 s (`WEBSOCKET_PING_INTERVAL`,
`Connection.sendPings()`), and closes one from which nothing came for 30 s
(`WEBSOCKET_SILENCE_TIMEOUT`, `closeWhenSilent()`): no message, no ping and no answer to one. So a
laptop that sleeps loses its connection. Browsers and the `websockets` library of bot2 answer pings by
themselves, so who does nothing stays. After that the player has no connection, as after any other loss
of it: it stays in the room, and can rejoin with its token, for 60 s ([without a
connection](rooms.md#without-a-connection)) or until somebody joins with its [name or account](rooms.md#usernames).

An input that the game does not know, such as another key or type of `Action`, is dropped without an answer
(`Ruleset.ParseAction()`).

**Seen time of an input:** `Key`, `Click`, `ClientState` and `Action` can carry `seenMs`, a number: the sim time that the
page showed as the player did it, which is the `simTimeMs` of the newest update plus the milliseconds since that came. The
game may count the input from then, as the quest does with a [roll and a guard](defence.md#seen-time). It is taken as never
later than now nor more than 200 ms ago, so no value is an error, and it does nothing in a training or stepped room. Without it an input counts from its arrival.

**Number of an input:** `Key`, `Click` and `Action` can carry `n`, a whole number from 1 that is higher than that of the input
before. The quest tells the player in the state of its hero which has arrived (`ack`, [the numbers](../frontend/prediction.md#the-numbers)). No value is an error: the
input counts whatever its `n`. A rejoin begins the numbers anew. In another [zone](zones.md) they may go on or begin anew.

**Height of a click or a skill:** `Click`, and `Action` with the type `click` or `skill`, can carry `height`, a number: how many pixels over the feet of an
enemy the player points. The quest limits it to 4 to 32 (`shotHeight()` in [bolt.go](../../../backend/pkg/quest/bolt.go)), and each bolt of that attack of a hero has it as its
`z`. Without one, and for every enemy, `z` is 18. It changes only where the bolt is drawn. Like any field of the wrong type, one that is no number makes the message unreadable, and it is dropped.

**Client -> Server:**
| Type | Handler | Purpose |
|------|---------|---------|
| `RejoinGame` | `handleRejoinGame` | Reconnect to the game, as `{roomId, playerId, playerToken}`, and with [login](login.md) also `accessToken`. `roomId` may be that of any zone of the world |
| `Key` | `handleAction` | Movement or attack input, as `{key, isDown}`: `W`, `A`, `S`, `D` or `SPACE` (the attack), in any case |
| `ClientState` | `handleAction` | Aim direction in radians, as `{dir}` (the Bot Action API calls it `direction`) |
| `Click` | `handleAction` | Attack towards a place of the map, as `{x, y, isDown, button}` with `button` 0 for left, and maybe `height`; another button is dropped |
| `Action` | `handleAction` | Any input as the training step API has it (`types.Action`): `{type, ...}` with the fields of the type. The client sends the [actions with items](items.md#actions) this way: `{"type": "pickup"}`, `{"type": "equip", "target": "item-11-13"}`, `{"type": "drop", "target": "item-11-13"}`, and the [dodge](defence.md#the-action-dodge), `{"type": "dodge", "direction": 1.57}`, and the [guard](defence.md#the-action-guard), `{"type": "guard", "isDown": true}`, with `"isRepeat": true` if it is still held after a rejoin, and the [actions with attributes](progression.md#actions-with-attributes): `{"type": "raise", "target": "str"}`, `{"type": "lower", "target": "str"}`, `{"type": "resetAttributes"}`, and the [actions with skills](progression.md#actions-with-skills): `{"type": "learn", "target": "vigor"}`, `{"type": "unlearn", "target": "vigor"}`, `{"type": "resetSkills"}`, and the [active skills](progression.md#the-action-skill): `{"type": "skill", "target": "bash"}`, maybe with `height`, and the [slots](progression.md#slots) for them: `{"type": "assign", "target": "bash", "slot": 3}`, with an empty `target` to empty one, and the [conversations](npcs.md#the-actions): `{"type": "talk", "target": "npc-maren"}`, without a `target` to end one, and `{"type": "choose", "target": "npc-maren.hello.1"}`, and the [travel](zones.md#travel) to another fire: `{"type": "travel", "target": "checkpoint-8-8"}` |
| `ExitGame` | `handleExitGame` | Leave room, with the payload `{}` |
| `ControlEnemies` | `handleControlEnemies` | The Bot Service takes control of the room's enemies, as `{roomId, controlToken}` (see [Control of enemies](enemy-control.md#messages)) |
| `ActorActions` | `handleActorActions` | Actions of the room's enemies from their controller, as `{actors: {<enemyId>: [action, ...]}}` |

**Server -> Client:**
| Type | Purpose |
|------|---------|
| `GameState` | Object states + events + training info, numbered by `seq` and timed by `simTimeMs` (see GameState below) |
| `Party` | Who is in the world, and where the heroes in the zone of the recipient are, as `{seq, players}` (see Party below) |
| `ExitGameResponse` | Answer to `ExitGame`, always `{success: true, error: ""}`, sent after the player and its connection have been removed from the room. A failed exit gets an `ErrorMessage` instead |
| `RejoinGameResponse` | Answer to `RejoinGame`, and also sent unasked when the player has gone to another [zone](zones.md#the-way-of-a-hero): after the last update of the old room and before the first of the new one. Always with every field but `moves`: on success `success: true`, an empty `error`, and `roomId, roomName, roomCode, roomPassword, playerName, playerId, mapTheme, game, mapSizeX, mapSizeY, zone, zoneName` (the room that the player is in, the name of the room's game, the size of its map in pixels, and the type and the name of the map). So every rejoining player gets the room's password, and `mapTheme` is the theme of the room's map at the time of the rejoin (see [Maps](maps.md#maps)); full updates carry it too. `moves` has the numbers by which a player moves, which the rules of the game supply (`Ruleset.Moves()`; [those of the quest](../frontend/prediction.md#the-numbers)); a training room leaves it out. On failure `success: false` with `error` "Room not found", "Player not found in room" or "Invalid player token" and the other fields empty; the last two are denied accesses (`rejoin`). With [login](login.md) also "Sign in to play" with `reason` `login_required`, or `reason` `login_unavailable` while the login cannot be checked; the connection then stays open for another try. Nothing changes on a failure: a connection that was joined to a room still is. "Player not found in room" is also the answer to a player that has left after [60 s without a connection](rooms.md#without-a-connection), or whose place somebody took who joined with its [name or, with login, account](rooms.md#usernames) |
| `ControlEnemiesResponse` | Answer to `ControlEnemies`, as `{success, error, mapSizeX, mapSizeY}` (see [Control of enemies](enemy-control.md#messages)) |
| `ErrorMessage` | `{message}`: "Room not found" or "Player not found", sent by `findRoomAndPlayer()` when a `Key`, `ClientState`, `Click`, `Action` or `ExitGame` arrives on a connection whose room or player is gone. An input of a player that is on its way to another zone is dropped without one. The game client shows it to the player |

**GameState:** a `GameState` message (`types.GameUpdate`) has `seq`, `simTimeMs`, `fullUpdate`,
`objectStates`, a map from object ID to state in which `null` means the object was removed,
`events`, a list of `{type, data}`, and `roomState`, the state of the game's rules, which is
`{"totalKills": 3}` in the [quest](quest.md#state-keys-and-events). The [goal](main-quest.md#the-goal) of the main quest is in the state of a hero. A
training room adds `trainingInfo`, as `{episode, elapsedTime, tickMultiplier}`, and `trainingComplete` once its end conditions are met (see [Training
Mode](training-step.md#training-mode)). The other fields are below.

**Order of updates:** each update is sent on goroutines of its own, so a slow client does not hold
up the others, and two updates can arrive in the wrong order. Every `GameState` message carries
`seq`, an integer that grows with each update of its room, from 1. Each [zone](zones.md) counts for itself, so a client starts over with a `RejoinGameResponse`. It is taken in the same hold of
the simulation lock as the states the message carries (`eventUpdate` and `fullUpdate`), so of two
updates the one whose states were read later has the higher `seq`. A client may miss numbers, such
as those of updates throttled for spectators. The game client drops what a message says about an
object when it has applied a newer message about it (see
[frontend/protocol.md](../frontend/protocol.md#order-of-updates)). bot2 drops a full update older
than the last full one it applied, and otherwise ignores `seq` (see
[bot/bots-and-service.md](../bot/bots-and-service.md#game-client-client)).

**Sim time:** every `GameState` message carries `simTimeMs`, the room's sim clock (see
[Sim clock](physics.md#sim-clock)) in milliseconds, read in the same hold of the simulation
lock as its states. The response of `/api/rooms/{id}/state` carries it too. A
client that needs to know how much time passed in the game compares these and never uses its own clock.
Live bots do (see
[bot/bots-and-service.md](../bot/bots-and-service.md#bot-implementations-bots)).

**Map theme:** every full update carries `mapTheme`, the theme of the map whose blocks it carries
(see [Maps](maps.md#maps)). Other updates leave it out.

**Views:** a game can limit what a player gets to a part of the map, the box that
`Ruleset.ViewArea()` returns. `addViews()` in
[view.go](../../../backend/pkg/engine/server/view.go) then works out each such player's own version
of an update, and the room remembers which objects the player's client knows. An object whose center
comes into the box is sent with its whole state, and one that leaves it as `null`, as if it were
gone. Events with a place (`x`, `y`) outside the box are left out, and an update with nothing for the
player is not sent. An event without a place, such as the [last words](main-quest.md#the-last-words) of a boss, goes to everyone in the zone. The map's own objects go to everyone. Spectators of training rooms, the [enemy
controller](enemy-control.md), step results and
`/api/rooms/{id}/state` have the whole map. The places of the other heroes in the zone are the one exception: a
player gets them wherever they are, in `Party`.

**Party:** `types.Party`, `{seq, players: [{name, zone, isSpectator, id, x, y, dead}]}`, tells the players and spectators of a
[world](zones.md) who is in it ([party.go](../../../backend/pkg/engine/server/party.go)). `zone` is the name that players
see. `id`, `x`, `y`, in whole pixels, and `dead` are there only for a hero in the zone of the recipient, and are left out
for everybody else. It names no enemy, and nobody who is on the way between two zones. The players are sorted by name.

- **When:** at once after a `RejoinGameResponse`, asked for or not. Otherwise in rounds, every 250 ms (`PARTY_INTERVAL`), and only if
  `players` is not what the connection was last sent (`Connection.takeParty()`). A page that got its first between two rounds sits out the
  next one.
- **Not to** anybody in a training or stepped room, nor to an [enemy controller](enemy-control.md). Bot players get it, and
  bot2 ignores it.
- **Order:** `seq` grows with each message of the world, also across zones, and has nothing to do with that of `GameState`. Of two
  messages that arrive in the wrong order the one with the higher `seq` is newer.

**Settings:** every full update of a room that is not a training room carries the room's
[settings](game-master.md#settings), as `"settings": {"roomName": "Friday"}`. `roomName` is the
room's name now, which the game master may have changed since `RejoinGameResponse` sent it. Other
updates, and every update of a training room, leave `settings` out.

**Game master:** every full update carries `gameMasterId`, the ID of the room's [game
master](game-master.md#game-master), and `gameMasterName`, the name it joined with, and leaves both
out while the room has none. The two are read in one hold of `LockObject`, so they always belong
together. The name is there because a player gets no state of a game master who is far away (see Views above).
Other updates always leave both out. A change of the role sends a full update at once.

An update is written to a connection only while that connection is in the room. So after a
`RejoinGameResponse` a client gets no update of the room it was in before, whose `seq` would be
unrelated.

**Event processing flow:** `applyEvent()` and `eventUpdate()` in
[message_handlers.go](../../../backend/pkg/engine/server/message_handlers.go)
