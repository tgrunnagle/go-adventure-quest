# API client and WebSocket communication

> **Covers**: The HTTP API client, the WebSocket connection, message types, the order of updates and
> session state in the URL.
>
> **Code**: [`frontend/src/Api.js`](../../../frontend/src/Api.js),
> [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js)
>
> **Related**: [Login in the page](login.md), [Game engine and state](engine.md), [React application](react-app.md), [WebSocket
> protocol](../backend/websocket.md), [HTTP API](../backend/http-api.md)

## API Client ([Api.js](../../../frontend/src/Api.js))

Axios instance with 5s timeout. Base URL from `window.APP_CONFIG.BACKEND_API_URL`, or
`http://localhost:4000` when `config.js` leaves it out. `addBot()` waits up to 15 s
(`ADD_BOT_TIMEOUT_MS`), as the backend may take 12 s to add a bot.

With [login](login.md#renewing-the-token) each request carries the access token in `Authorization`, and one that the server
refuses with `login_required` is sent once more with a new token. Either can fail with a `LoginError`.

| Function | Endpoint | Request | Response |
|----------|----------|---------|----------|
| `createGame()` | POST `/api/createGame` | `{playerName, roomName}` | `{success, roomId, playerId, playerToken, roomCode, roomName, roomPassword, canvasSizeX, canvasSizeY, saved}`, or `{success, saved, error}` (see Creating and joining under [HTTP API](../backend/http-api.md#http-api)) |
| `joinGame()` | POST `/api/joinGame` | `{playerName, roomCode, roomPassword}` | `{success, roomId, playerId, playerToken, roomCode, roomName, isSpectator, canvasSizeX, canvasSizeY, saved, mapType?, trainingMode?, tickMultiplier?, maxGameDurationSec?, maxKills?}`, or `{success, saved, isSpectator, error}` (both false) (see Creating and joining under [HTTP API](../backend/http-api.md#http-api)) |
| `getMaps()` | GET `/api/maps` | | `{maps: [{type, name, fires: [{id, name}], ...}]}`; returns `maps`, for the names of the [travel window](travel-window.md#the-window) |
| `listBots(roomId, playerToken)` | GET `/api/rooms/{id}/bots` | `X-Player-Token` | `{success, bots: [{botId, playerName}]}`; returns `bots` |
| `addBot(roomId, playerToken, bot)` | POST `/api/rooms/{id}/bots` | `X-Player-Token`, `{difficulty, playerName}`, with `easy`, `medium` or `hard` | `{success, botId}` |
| `removeBot(roomId, playerToken, botId)` | DELETE `/api/rooms/{id}/bots/{botId}` | `X-Player-Token` | `{success}` |
| `changeSettings(roomId, playerToken, settings)` | PUT `/api/rooms/{id}/settings` | `X-Player-Token`, `{roomName}` | `{success}` |

## WebSocket Communication

### Connection

Each game has a connection of its own, which `initGame()` opens and `exitGame()` closes. The lobby
uses only HTTP, except to leave the game that the browser's Back button left open. The URL names the room, as `/ws?roomId=<roomId>`. With several backend pods, that
takes the connection to the pod that holds the room (see
[backend/concurrency.md](../backend/concurrency.md#several-pods)).

- **Join:** every time the connection opens, the client sends `RejoinGame` with the room, player and
  token of the game, and with login the access token, renewed first if it has run out.
- **Drop:** a socket error shows "Connection error" on the page. When the connection closes with any
  code but 1000 and 1001, the page shows "Connecting to server...", and the client tries again every 2 s (`RECONNECT_DELAY_MS`) until it connects or
  the player exits. At most one attempt is under way. The server keeps the player in the room
  meanwhile, for [60 s](../backend/rooms.md#without-a-connection) or until somebody joins with its
  [name or account](../backend/rooms.md#usernames) and takes its place.
- **After a successful rejoin** the page has the room that the server names, which may be another one than it asked for. The error on the page goes away. The server starts a rejoined player
  with no key held, so `resendMoveKeys()` sends a key-down for the walk keys that are still held.
- **A refused rejoin** closes the connection, and the client does not rejoin again. "Room not found", as after a
  server restart, and "Player not found in room" go to `onGone`, with which the page starts [the way
  back](react-app.md#the-way-back). Any other shows the server's error.
- **A rejoin refused for its login** is sent again once with a new access token, or tried again later on a new connection
  (see [Renewing the token](login.md#renewing-the-token)).
- **An exit** sends `ExitGame` and closes the connection once the server has answered, or after 2 s
  (`EXIT_TIMEOUT_MS`). On a connection that is not open yet it first sends `RejoinGame`, as `ExitGame` counts for
  the player of the connection (`leaveOn()`).
- **Late events:** a message or event of a connection that is no longer the current one is ignored.

### Into another zone

When the hero goes through a [passage](../backend/zones.md#passages), or comes back to life in another zone, the connection stays, and the server sends a
`RejoinGameResponse` that nobody asked for, with another `roomId`. `handleRejoinGameResponse()` treats it as the answer to a rejoin:

1. `GameStateManager.leaveZone()` drops the objects of the old zone and the hero of the [prediction](prediction.md), and the order of updates starts
   over. The numbers of the inputs go on.
2. The size of the map, the theme and the name of the zone are those of the new one.
3. The walk keys and the guard that are still held are sent again, as the server has let go of them.
4. `onGameInfoChange` tells the page, which shows the name and [replaces `roomId` in its address](react-app.md#gamepage-pagesgamepagejs).

The game stays open: `isOpenGame()` goes by the player alone.

### Message Types

**Client -> Server:**

`Key`, `Click`, `ClientState` and `Action` go out through `sendInput()`, which adds `seenMs`, the
[seen time](../backend/defence.md#seen-time) of the input: the `simTimeMs` of the update with the highest `seq` plus the time since it
came (`simTime`). After each rejoin they have none until the first update has come. Those that move the hero (`Key`, `Click`, `dodge` and
`guard`) go through `sendMove()`, which also adds their number `n` ([prediction](prediction.md#the-numbers)).

| Type | Payload | Location |
|------|---------|----------|
| `RejoinGame` | `{roomId, playerId, playerToken}`, with [login](login.md) also `accessToken` | GameModule.js `rejoinGame()`, `rejoinWithLogin()` |
| `Key` | `{key: "W"/"A"/"S"/"D"/"SPACE", isDown: bool}`. The first four are ways on the map, which `turnWalkKeys()` makes from the held keys, ways on the screen (see [Input](input.md#input-handling-gamemodulejs)). `SPACE` is the attack with X of a controller, not the space bar | GameModule.js `changeKeys()`, `sendWalkKeys()`, `resendMoveKeys()` |
| `Click` | `{x, y, isDown: true, button: 0}`, the [place](input.md#aim-aimjs) of the map to attack towards, for a left click or RT of a controller. With the mouse on an enemy also `height`, how far it is above the feet of that. The release sends nothing | GameModule.js `attack()` |
| `ClientState` | `{dir}` (aim in radians), while the server's aim for the living player differs, at most every 50 ms, or at once before an attack with X, an active skill or a guard (see [Aim](input.md#aim-aimjs)) | GameModule.js `sendDirection()` |
| `Action` | `{type: "pickup"}`, or `{type: "equip"/"drop", target}` with the ID of an item (see [Items](input.md#input-handling-gamemodulejs)). `{type: "dodge", direction}` for a roll, in radians. `{type: "guard", isDown}` for the [guard](input.md#input-handling-gamemodulejs), with `isRepeat: true` if it is still held after a rejoin. `{type: "raise"/"lower", target}` with the ID of an [attribute](../backend/progression.md#actions-with-attributes), and `{type: "resetAttributes"}`. `{type: "learn"/"unlearn", target}` with the ID of a [skill](../backend/progression.md#actions-with-skills), and `{type: "resetSkills"}`. `{type: "skill", target}` for an [active skill](input.md#input-handling-gamemodulejs), with `height` as for a click, and `{type: "assign", target, slot}` to put one in a [slot](../backend/progression.md#slots) from 1 to 4, or to empty it with an empty `target`. `{type: "talk", target}` with the ID of an NPC, without a `target` to end the [conversation](talk-window.md), `{type: "choose", target}` with the ID of a choice, and `{type: "travel", target}` with that of a [fire](travel-window.md) | GameModule.js `sendItemAction()`, `dodge()`, `pressGuard()`, `releaseGuard()`, `resendGuard()`, `raiseAttribute()`, `lowerAttribute()`, `resetAttributes()`, `learnSkill()`, `unlearnSkill()`, `resetSkills()`, `useSlot()`, `assignSlot()`, `interact()`, `choose()`, `leaveTalk()`, `travelTo()` |
| `ExitGame` | `{}` | GameModule.js `leaveOn()` |

**Server -> Client:**

| Type | Purpose |
|------|---------|
| `RejoinGameResponse` | Auth confirmation, or that the hero is in [another zone](#into-another-zone). Room and player info, the game, the zone, the size of the map, `moves` for the [prediction](prediction.md#the-numbers), and the theme (see [Ground](rendering.md#ground-blocklayerjs)); payload in [WebSocket protocol](../backend/websocket.md#websocket-protocol) |
| `GameState` | Object states + events + training info, numbered by `seq` (see [Order of updates](#order-of-updates)). A full update also carries `mapTheme` (see [Ground](rendering.md#ground-blocklayerjs)). Also carries `simTimeMs`, from which the client works out the `seenMs` of its inputs |
| `Party` | Who is in the world, and where the heroes of the zone are, for the [zone map](react-app.md#zone-map): `{seq, players: [{name, zone, isSpectator, id, x, y, dead}]}`, where the last four are left out for who is in another zone or spectates (see [Order of Party messages](#order-of-party-messages)). None in a training room |
| `ExitGameResponse` | Exit confirmation, after which the name or, with login, the account can join again |
| `ErrorMessage` | `{message}`, such as "Room not found", which the page shows through `onError` until a successful rejoin clears it (`handleErrorMessage()`; see [WebSocket protocol](../backend/websocket.md#websocket-protocol)) |

### Order of updates

The server sends updates in parallel, so two of them can arrive in the wrong order. Every
`GameState` message carries `seq`, which grows with each update of the room in the order the server
read the states. `GameStateManager` never goes back to an older state:

- What a message says about an object is dropped if a message with a higher `seq` about that object
  has been applied (`isOutdated()`). The rest of the message still applies, and its events still
  play.
- A full update says something about every object: one it leaves out is gone. So neither a removed
  object nor one missing from a newer full update comes back, and an older full update does not
  remove an object a newer message added.
- The theme follows the newest full update that carried `mapTheme`, so a late full update changes
  neither the blocks nor the theme.
- The game master follows the newest full update, which carries `gameMasterId` and `gameMasterName`
  unless the room has none (see [GamePage](react-app.md#gamepage-pagesgamepagejs)).
- Whether this person spectates follows the newest full update too: it does while that has no player
  object with its ID. After a lost connection the page keeps the role until the next one.
- `trainingInfo`, with the `roomState` beside it, follows the newest message that carried it.
- `settings` follows the newest full update; an older one is ignored. A full update without it, as
  in a training room, sets it to null.
- A successful `RejoinGameResponse` and `reset()` start over (`startUpdateOrder()`), since another
  room counts from 1 again. They also drop the settings. The server sends no
  update of the room before after that response.
- A message without `seq` always applies.

`objectSeqs` holds the `seq` of the newest message about an object only until a newer full update
covers it, so it does not grow.

### Order of Party messages

`Party` has a `seq` of its own, which goes on from zone to zone. `handleParty()` drops a message with a lower one than the
newest, also after the hero has gone into another zone. Until the first `Party` of a new zone has come, the page has that of the
zone before, so only a hero whose `zone` is the page's own has a mark on the map.

### Session State via URL

Game session data passed as query parameters (survives page refresh):

```
/game?roomId=...&playerId=...&playerToken=...&roomCode=...
      &canvasSizeX=...&canvasSizeY=...
      &trainingMode=...&tickMultiplier=...&maxGameDurationSec=...&maxKills=...
```

`gameUrl()` in [play.js](../../../frontend/src/play.js) makes it. `roomId` is the zone that the player was in last; the server takes that of any zone of the world. The training parameters are added by a join only when
the response has them.

**To watch a training room**, make the address by hand from the answer to a `POST /api/joinGame` with
`isSpectator: true` (see [HTTP API](../backend/http-api.md#http-api)): the same parameters, of the same names in the
answer, and `isSpectator=true`. The page itself never joins like that and never writes `isSpectator`. It counts
only until the first full update says whether this person has a hero, so it makes nobody a spectator.
