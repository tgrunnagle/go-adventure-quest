# HTTP API

> **Covers**: Every REST endpoint of the game server, room codes and passwords, and the request and
> response types. Bot players and the Bot Action API are in [their own file](bot-api.md).
>
> **Code**: [`backend/main.go`](../../../backend/main.go),
> [`backend/pkg/engine/server/routes.go`](../../../backend/pkg/engine/server/routes.go),
> [`backend/pkg/engine/server/http_handlers.go`](../../../backend/pkg/engine/server/http_handlers.go),
> [`backend/pkg/engine/server/bot_lists.go`](../../../backend/pkg/engine/server/bot_lists.go),
> [`backend/pkg/engine/server/settings_handlers.go`](../../../backend/pkg/engine/server/settings_handlers.go),
> [`backend/pkg/engine/server/http_types.go`](../../../backend/pkg/engine/server/http_types.go),
> [`backend/pkg/engine/types/api_types.go`](../../../backend/pkg/engine/types/api_types.go),
> [`backend/pkg/util/util.go`](../../../backend/pkg/util/util.go)
>
> **Related**: [Login](login.md), [Bot players and the Bot Action API](bot-api.md), [WebSocket protocol](websocket.md),
> [Training step API and training mode](training-step.md), [SIEM events and client
> limits](siem-and-limits.md), [Settings and the game
> master](game-master.md), [API client and WebSocket communication](../frontend/protocol.md),
> [Game client, bots and Bot Service](../bot/bots-and-service.md)

## HTTP API

Entry point: [main.go](../../../backend/main.go) builds the server and calls `RegisterRoutes()` in
[routes.go](../../../backend/pkg/engine/server/routes.go), which registers every route on a `ServeMux`.
Every `/api/rooms/{id}/...` path goes to `routeRoomRequest()` in the same file, which picks the
handler by the path's suffix.

Handlers: [http_handlers.go](../../../backend/pkg/engine/server/http_handlers.go),
[bot_lists.go](../../../backend/pkg/engine/server/bot_lists.go) for the lists of bots and models, and
[settings_handlers.go](../../../backend/pkg/engine/server/settings_handlers.go) for the settings

| Endpoint | Method | Handler | Purpose |
|----------|--------|---------|---------|
| `/health` | GET | `HandleHealth` | Health check: `{status: "ok", timestamp}` |
| `/ws` | GET | `HandleWebSocket` | WebSocket upgrade |
| `/api/maps` | GET | `HandleGetMaps` | List available maps: `{maps: [{type, name, game, theme, layout, fires, canvas_size_x, canvas_size_y}]}` (`MapInfo`), by the `order` of each map, `fires` being the `id` and the `name` of each [checkpoint](maps.md#fires) in the order of the file, `game` being the game's name, whose size keys are the only snake_case keys of the API (see [Maps](maps.md#maps)) |
| `/api/botModels` | GET | `HandleGetBotModels` | List the models that bot players can play, from the Bot Service |
| `/api/createGame` | POST | `HandleCreateGame` | Create new room (see Creating and joining below) |
| `/api/joinGame` | POST | `HandleJoinGame` | Join existing room (see Creating and joining below) |
| `/api/rooms/{id}/state` | GET | `HandleGetRoomState` | Get current game state |
| `/api/rooms/{id}/reset` | POST | `HandleResetGame` | Reset game: any room that is not stepped, and whose world is neither [saved](worlds.md) nor has several [zones](zones.md) (see Reset below) |
| `/api/rooms/{id}/stats` | GET | `HandleGetRoomStats` | Get the statistics of each player (see [Player stats](training-step.md#training-step-api)) |
| `/api/rooms/{id}/players/{pid}/action` | POST | `HandleBotAction` | Submit bot actions (see [Bot Action API](bot-api.md#bot-action-api)) |
| `/api/rooms/{id}/bots` | GET | `HandleListBots` | List the room's bots of the Bot Service; 409 in a game without [bot players](bot-api.md#bot-players), as is adding one |
| `/api/rooms/{id}/bots` | POST | `HandleAddBot` | Add a bot of the Bot Service (see [Bot players](bot-api.md#bot-players)) |
| `/api/rooms/{id}/bots/{botId}` | DELETE | `HandleRemoveBot` | Remove such a bot of the room |
| `/api/rooms/{id}/settings` | PUT | `HandleChangeSettings` | The game master changes the room's settings |
| `/api/training/sessions` | GET | `HandleGetTrainingSessions` | List the training rooms of the pod, stepped ones included: `{sessions: [{roomId, roomCode, tickMultiplier, playerCount, spectatorCount, duration}]}`. It needs no player token, so anyone, or with login every account, can read their room codes, though not their passwords |
| `/api/training/step` | POST | `HandleTrainingStep` | Step many stepped rooms in one request (only with `TRAINING_STEP_API_ENABLED=true`; see [Training Step API](training-step.md#training-step-api)) |
| `/internal/rooms` | GET | `handlePeerRooms` | Tell a peer whether this pod holds a room: 204 or 404 (only with `BACKEND_PEERS_HOST`; see [Several Pods](concurrency.md#several-pods)) |
| `/internal/roomDirectory` | GET | `handleRoomDirectory` | Give a peer the pod's rooms and what it learned of the rooms of others (on port 4002 only, and only with `BACKEND_PEERS_HOST`; see [Room directory](concurrency.md#room-directory)) |

**Login:** with [login](login.md#what-is-checked-where) on, every `/api/` request needs the access token of an account in
`Authorization: Bearer`, and its player token in `X-Player-Token` only. Without a good one it gets 401 with `reason`
`login_required`, or 503 with `login_unavailable` while tokens cannot be checked. A create and a join then use the
account's name, ignore `playerName`, and answer 403 for an account without a usable name or for `isBot`. Where the
rest of this file says otherwise, it describes a server without login.

**Authentication:** Player token via `X-Player-Token` header or `Authorization: Bearer <token>`.
Only `/api/rooms/{id}/state` and `/api/rooms/{id}/stats` also accept the query param `playerToken`,
which they read first. `/api/training/step` takes a player token per room in its body instead.

**Room codes and passwords:** a room's code and its password are each 4 characters from A-Z and 0-9, and
the password of a [world](worlds.md) 8, as it can be tried for longer
(`GenerateRoomCode()` and `GeneratePassword()` in
[util.go](../../../backend/pkg/util/util.go)). Both are compared without regard to case:
`RoomManager.GetGameRoomByCode()` and `GameRoom.isPassword()` upper-case what the client sends. A new
room's code is one that no room on any pod, and no world, has when it is created: when the drawn code is taken, the
room draws again, up to 100 times (`Server.addRoomWithFreeCode()`). Peers that cannot be
asked are skipped rather than fail the create, and then only the pod's own codes are checked (see
[Several Pods](concurrency.md#several-pods)). When no free code is found, `POST /api/createGame`
answers 503 "The server is full, try again later". An unknown code on `/api/joinGame` gets 404 "Room
not found" (after asking the other pods, see Rooms on other pods below). A wrong password gets 403
"invalid room password", and is reported as a denied access (`join`, `wrong_password`).

**Creating and joining:** `POST /api/createGame` takes the `mapType` of one of the maps of `GET /api/maps`, and
answers 400 for another one with an error that lists the valid ones. Without a `mapType`, as the lobby sends it, the world begins on the first of them, the Vale. A training or stepped room needs a `mapType`, and gets 400 without one. A room
that is not for training gets the other [zones](zones.md) of its world too, and `roomId` is that of the zone that the player is in. It answers `{success, playerId, playerToken, roomId,
roomCode, roomName, roomPassword, canvasSizeX, canvasSizeY, saved}`, and in a training room also the
training options it took (`trainingMode`, `tickMultiplier`, `maxGameDurationSec`,
`disableRespawnTimer`, `disableRespawn`, `maxKills`, `stepped`). `POST /api/joinGame` takes
`{playerName, roomCode, roomPassword, isSpectator, isBot}` and answers `{success, playerId,
playerToken, roomId, roomCode, roomName, isSpectator, canvasSizeX, canvasSizeY, saved}`, for a saved room
also its `mapType`, the map that the world began with, and for a training room also `trainingMode`, `tickMultiplier`, `maxGameDurationSec` and `maxKills`. `canvasSizeX` and
`canvasSizeY` are the screen of the map (800x600 px for every shipped map, see [Maps](maps.md#maps)), the limit
of the client's [view](../frontend/engine.md#camera-camerajs). A refusal of either is
`{success: false, saved: false, error}`, and a refused join also carries `isSpectator: false`.

**Watching:** a join with `isSpectator: true` makes a [spectator](rooms.md#spectators) of a training room, which has no
hero. For any other room it gets 400 "Only a training room can be watched", once the code and the password are
right, and changes nothing: a [world](worlds.md) that is asleep stays asleep. A wrong password gets 403 as in every join.

`saved` says whether the [world](worlds.md) of the room is saved, and so outlasts it: not in a training room, nor on a
server without a database. The page lists only saved ones ([the list of
worlds](../frontend/react-app.md#the-list-of-worlds)).

**Worlds:** on a server with a database, a create answers once the [world](worlds.md) is saved, and a join with
the code and password of a world that is asleep wakes it. Besides the refusals below:

| Case | Status |
|------|--------|
| A create, or a join that would wake a world, while the database cannot be used, after at most 3 s, or while the server stops | 503. No world and no room is made |
| A join to a world that this server does not know how to open, such as one on a map that it no longer has, or one with [heroes of accounts](worlds.md#whose-hero-it-is) on a server without login | 409 "This world cannot be opened: " and the reason, which only the right password gets. Without a reason if the saved password cannot be read. The world stays as it is |
| A join that would wake a world, by a client with 10 open rooms | 429 "You have too many open games" |
| A join that would wake a world, at 50 rooms | 503 "The server is full, try again later" |

A world that is awake can be joined in all these cases, except while the server stops: then the join gets 503.

**Reset:** `POST /api/rooms/{id}/reset` takes the token of any player or spectator of the room, with
no game master check and no rate limit, from `X-Player-Token` or `Authorization: Bearer` only. Its
body is optional: `{"roomPassword": "..."}`, and a password that is given must be the room's. It
answers `{success: true}` or `{success: false, error}`:

| Case | Status |
|------|--------|
| Done | 200 |
| No token | 401, a denied access |
| An unknown room, after passing the request on to the pod that holds it | 404 |
| A token of nobody in the room | 403 "Player token is not authorized for this room", a denied access |
| A stepped room | 409 |
| A room whose [world](worlds.md) is saved or has several [zones](zones.md): any player may send a reset, and it would take the items of all | 409 "A world cannot be reset" |
| A body that is no JSON | 400 "Invalid request format" |
| A wrong `roomPassword` | 403 "Invalid room password", a denied access (`reset`, `wrong_password`) |

**Stepped rooms:** `POST /api/createGame` accepts `stepped` (bool) and `seed` (optional int64).
`seed` seeds the room's random source, which the quest draws the [damage of attacks](items.md#weapons-and-attack-sets) from; without it the room seeds itself from real
entropy. `stepped: true` requires `trainingMode: true` and a server started with
`TRAINING_STEP_API_ENABLED=true` (400 otherwise), and at most 256 stepped rooms may exist at once
(429 beyond that). A stepped room accepts simulation input only through `/api/training/step`, and
only with the token of the player who created it: `/api/rooms/{id}/players/{pid}/action` and
`/api/rooms/{id}/reset` return 409 for it, and WebSocket `Key`, `Click` and `ClientState` messages
for it are dropped. `/api/joinGame`, `/state` and `/stats` work as for any room.

**Scripted enemies:** `POST /api/createGame` accepts `scriptedEnemies` (bool, default false), which keeps the
Bot Service from [controlling the room's enemies](enemy-control.md). It changes nothing in a room without
enemies. The lobby does not offer it.

**Room limit:** at most 50 rooms, not counting stepped ones, may exist at once (`MaxRooms`).
All [zones](zones.md) of a world count as one room, here and for the open rooms of a client.
`POST /api/createGame` returns 503 with the error "The server is full, try again later" beyond that,
until the cleanup removes a room. A server started with `TRAINING_STEP_API_ENABLED=true` is marked
for training and has no room limit, only the one of 256 stepped rooms.

**Client limits:** with the [client limits](siem-and-limits.md#client-limits) on,
`POST /api/createGame` and `POST /api/joinGame` return 429 with the error "Too many requests, try
again later" to a client that is over its rate, and `Retry-After` says in how many seconds the next
request is allowed. `Access-Control-Expose-Headers` lets the page read that header, although the API has another
origin. `POST /api/createGame`
also returns 429 to a client with 10 open rooms, with the error "You have too many open games" and
no `Retry-After`.

**Training options:** with `trainingMode`, `POST /api/createGame` also accepts `maxGameDurationSec`
(0 to 3600, 0 for no limit) and `maxKills` (0 or more, 0 for no limit); a value outside those gets
400 (see [Training Mode](training-step.md#training-mode)).

**Accelerated rooms:** a training room with a `tickMultiplier` above 1 costs about as much as that
many rooms. `POST /api/createGame` returns 400 for one unless the server was started with
`TRAINING_STEP_API_ENABLED=true`. A `tickMultiplier` that is not between 1 and 20 gets 400 either
way, and without `trainingMode` it is ignored.

**Player limit:** a world holds at most 16 players and spectators in all of its zones together (`MaxRoomPlayers`). Bots
count as players. A player that lost its connection stays in the world and keeps its place [for 60
s](rooms.md#without-a-connection), so a rejoin works in a full room too, and so does a join that takes its place (see Usernames below). Only a bot player leaves with its connection. A bot that is removed
(`DELETE /api/rooms/{id}/bots/{botId}`) exits the room and frees its place. `/api/joinGame` and
`POST /api/rooms/{id}/bots` return 409 with the error "Room is full" for a full room, the first only
if the password is right. The second checks before it asks the Bot Service. The room can fill up
before the bot joins, and then the bot's own join gets the 409.

**Player names** have at most 64 characters (`MaxPlayerNameLength`). `/api/createGame`,
`/api/joinGame` and `POST /api/rooms/{id}/bots` return 400 for a longer one. The first two do so for
an empty one too, while a bot without a name is called "Bot".

**Usernames:** outside of training rooms a name, or with [login](login.md) an account, stands for one hero of the world, in whichever zone it is (see
[Usernames](rooms.md#usernames)). `/api/joinGame` returns 409 with the error "\<name> is playing in this game"
for the name or account of a player that has a connection, or joined less than 10 s ago and has none yet;
\<name> is as that player wrote it. For one that has lost its connection the join succeeds, and that player's
token gets 403 from then on. This check comes after the password, and before the player limit.

**Room names** are required, may not be only spaces, and have at most 64 characters
(`MaxRoomNameLength`), as player names. `/api/createGame` returns 400 for an empty, blank or longer
`roomName` and creates no room, and so does `PUT /api/rooms/{id}/settings`, which then changes
nothing. The game master of any zone renames a running world with `roomName` in its
[settings](game-master.md#settings).

**Settings:** `PUT /api/rooms/{id}/settings` takes `{"roomName": "..."}`, as `settings` in a full
update writes it (see [WebSocket Protocol](websocket.md#websocket-protocol)), and renames the room
at once. Without `roomName` it changes nothing, and other keys are ignored. It answers `{success:
true}` or `{success: false, error}`, and checks in the order of `POST /api/rooms/{id}/bots`, before
it reads the body:

| Case | Status |
|------|--------|
| Done, or a change that changes nothing | 200 |
| No token | 401, a denied access |
| An unknown room, after passing the request on to the pod that holds it | 404 |
| A token of nobody in the room | 403 "Player token is not authorized for this room", a denied access |
| A token of a player or spectator that is not the game master, also when the role passed while the request was handled | 403 "Only the game master can do that", a denied access |
| A training room | 409 "A training room has no settings" |
| A room that the cleanup is removing | 404 |
| A body over 1 MiB or no JSON | 400 "Invalid request format" |
| An empty or blank `roomName`, or one over 64 characters | 400 |

The denied accesses have the operation `change_settings`. There is no rate limit: only the game
master can make a change, in its own room, and one that changes nothing sends nothing.

**Rooms on other pods:** with `BACKEND_PEERS_HOST` set, `/api/joinGame` and every
`/api/rooms/{id}/...` endpoint return the answer of the pod that holds the room, whichever pod the
request reached. They return 503 with the error "Game server unavailable" if that pod cannot be
found or reached (see [Several Pods](concurrency.md#several-pods)).

**Request/Response types:**
- [http_handlers.go](../../../backend/pkg/engine/server/http_handlers.go): `CreateGameHTTPRequest`,
  `JoinGameHTTPRequest`, their `...HTTPResponse` types, `GetRoomStateResponse`,
  `ResetGameHTTPRequest`/`Response`, `AddBotRequest`/`Response` and `RemoveBotResponse`
- [http_types.go](../../../backend/pkg/engine/server/http_types.go): `GetMapsResponse` and `MapInfo`,
  `GetRoomStatsHTTPResponse` and `PlayerStatsDTO`, `GetTrainingSessionsResponse` and
  `TrainingSessionInfo`, `TrainingStepRequest`, `TrainingStepResponse` and `HealthCheckResponse`
- [settings_handlers.go](../../../backend/pkg/engine/server/settings_handlers.go):
  `ChangeSettingsHTTPResponse`
- [bot_lists.go](../../../backend/pkg/engine/server/bot_lists.go): `ListBotsResponse`, `BotSummary`,
  `GetBotModelsResponse` and `BotModel`
- [types/api_types.go](../../../backend/pkg/engine/types/api_types.go): `BotActionRequest`,
  `Action` and `BotActionResponse`
