# Bot players and the Bot Action API

> **Covers**: Bot players, how the game master adds, lists and removes bots through the Bot Service,
> the bot models list, and the Bot Action API.
>
> **Code**: [`backend/pkg/engine/server/http_handlers.go`](../../../backend/pkg/engine/server/http_handlers.go),
> [`backend/pkg/engine/server/bot_lists.go`](../../../backend/pkg/engine/server/bot_lists.go),
> [`backend/pkg/engine/server/routes.go`](../../../backend/pkg/engine/server/routes.go),
> [`backend/pkg/engine/types/api_types.go`](../../../backend/pkg/engine/types/api_types.go)
>
> **Related**: [HTTP API](http-api.md), [Login](login.md), [Game master](game-master.md#game-master), [Game client,
> bots and Bot Service](../bot/bots-and-service.md)

## Bot players

**The quest has no bot players for now.** A game says whether the Bot Service has models that play it as players
(`Game.BotPlayers()`, see [the seam](ruleset.md)), and the quest says no: in its rooms,
listing and adding bots get 409 with an error that the game has no bot players, before any request to the Bot
Service, and the game page hides its [bots panel](../frontend/react-app.md#botspanel-componentsbotspaneljs).
The enemies of the quest are no bot players: the Bot Service
[controls them](enemy-control.md) in another way. What follows is for a game that has bot players.

**Bot players:** a bot player is a player that joined with `isBot: true`. `POST /api/joinGame`
accepts `isBot` (bool, default false), and together with `isSpectator` it gets 400. On a
server with [login](login.md) it gets 403: bots have no account. The bots of the
Bot Service set it. Training clients do not, so to the server they are ordinary players. It is the
caller's own word, but it only takes rights away, so a lie gains nothing:
- Only people keep a room alive. Nothing a bot player does is activity of its room: no message,
  join, connection or disconnection. Adding and removing a bot through the API is.
- A room whose only players are bot players is empty, so the next cleanup removes it. A
  [spectator](rooms.md#spectators) of a training room is a person.
- A bot player that loses its last connection leaves the room at once. It never rejoins.
- A bot joins over HTTP before it connects. The cleanup removes a bot player that has no connection
  30 s after its join (`BOT_CONNECT_TIMEOUT`).
- Its name is a [username](rooms.md#usernames) like any other, so a second bot of one name is refused.

**Bot Service URL:** the server reaches the Bot Service at `BOT_SERVICE_URL`, or
`http://localhost:8080` when it is unset (`getBotServiceURL()` in
[http_handlers.go](../../../backend/pkg/engine/server/http_handlers.go)), for adding, listing and removing
bots, for the list of models, and to ask for [enemy controllers](enemy-control.md).

**Adding a bot:** `POST /api/rooms/{id}/bots` takes
`{difficulty, botType, modelId, generation, playerName}` (`AddBotRequest`), with either `difficulty`
or `botType`:
- `difficulty` is `easy`, `medium` or `hard`. The Bot Service picks the model that plays it and appends
  the difficulty's mark, ` (E)`, ` (M)` or ` (H)`, to the bot's name (see [Bot
  Service](../bot/bots-and-service.md#bot-service-service)).
- `botType` is `neural_network`, and `modelId` or `generation` picks the model.

`playerName` is optional. A name has at most 64 characters, its mark included, so 60 with a
`difficulty`. One that already ends in a mark is refused, also with spaces or invisible characters
around the mark (`nameAsShown`), so only the Bot Service gives a bot a mark. `validateAddBotRequest`
answers 400 to these, and to another `difficulty` or `botType`, both or neither of them, and a
`modelId` or `generation` with a `difficulty`.

It asks the Bot Service (see
[bot/bots-and-service.md](../bot/bots-and-service.md#bot-service-service)) for a bot and answers
once the bot has joined or was refused, with `{success, botId}` or `{success: false, error}`:

| Case | Status |
|------|--------|
| The bot is in the room | 200 |
| The server refuses by itself: an invalid request, a wrong token, a player that is not the game master, an unknown or full room, a room whose game has no bot players (`Game.BotPlayers()`) | 400, 401, 403, 404, 409 |
| The Bot Service refuses, because the bot's join was refused, a limit of the service is reached, the model is unknown, no model plays the difficulty, or joining took too long | The status, error and `Retry-After` of the Bot Service. Without an error text in its answer, the error is "Bot Service error (status N)" |
| The answer of the Bot Service is no JSON, or is no success though its status says so | 502 |
| The Bot Service cannot be reached, or does not answer within 10 s | 503, "Bot Service unavailable" |

**Listing bots:** `GET /api/rooms/{id}/bots`, with the token of any player or spectator of the room,
returns `{success: true, bots: [{botId, playerName}]}`, or 409 if the room's game has no bot players. These are the
room's bots, in the order they were added. It asks the Bot Service's `GET /bots` with the room's code as `room_code`. All
[zones](zones.md) of a world share that code, so of the answer it keeps only the bots whose player is in the room, which
it knows by their names (`botsOf()`). Neither the room's code nor its password is in the response. A
missing token gets 401 and a token of nobody in the room 403, each reported as denied access with
the operation `list_bots`, an unknown room 404, and a Bot Service that cannot be reached 503 "Bot
Service unavailable". An error status or an answer that is no list of bots gets 502.

**Removing a bot** removes only a bot of the room: `DELETE /api/rooms/{id}/bots/{botId}` looks for it in the list
above first, and without it there, as for a bot in another zone or world, the response is 404 "Bot not found". The bot
plays on. A list that fails is answered as above.

**Bots and zones:** a bot joins its world like any player, so it comes into the first zone or that of its checkpoint,
which need not be the zone of the game master who added it. A game master of another zone neither sees nor removes it.

**Models:** `GET /api/botModels` needs no player token. It returns `{models: [{modelId, generation}]}` from
the Bot Service's `GET /bots/models`, and nothing else of their metadata, and `{models: []}` without
models. The pod answers from the Bot Service's last answer for 30 s (`botModelsCacheTTL`), so an
endpoint that everybody may ask, or with login every account, sends the Bot Service, which also runs
the live bots, at most one request per 30 s and pod; the Bot Service loads its models only when it
starts. Requests that come while one to the Bot Service runs wait for it and share its answer, and
one whose client gives up stops waiting. A failure is not cached. A Bot Service that cannot be
reached gets 503 `{error: "Bot Service unavailable"}`, an error status or an answer that is no list
of models 502.

**Only the game master manages bots:** `POST /api/rooms/{id}/bots` and `DELETE
/api/rooms/{id}/bots/{botId}` answer 403 with the error "Only the game master can do that" to the
token of any other player or spectator of the room (see [Game master](game-master.md#game-master)).
The check comes after that of the token, which answers 403 "Player token is not authorized for this
room" to a token of nobody in the room, and before any request to the Bot Service. With [several
pods](concurrency.md#several-pods) the owner of the room decides, as for every request about a room.

## Bot Action API

With [login](login.md#what-is-checked-where) this needs the access token of the player's account too.

For ML bot integration via HTTP POST to `/api/rooms/{id}/players/{pid}/action`:

```json
{
  "actions": [
    {"type": "key", "key": "W", "isDown": true},
    {"type": "click", "x": 400, "y": 300, "isDown": true, "button": 0},
    {"type": "direction", "direction": 1.57}
  ]
}
```

A `key` is `W` (up), `A` (left), `S` (down), `D` (right) or `SPACE` (attack), in any case; any
other is rejected with 400. A `click` has `button` 0 (left) and attacks towards its place; another button is
rejected too. [Actors](quest.md#actors) says what each does, and `pickup`, `equip` and `drop` are the
[actions with items](items.md#actions), and `dodge` is the [roll](defence.md#the-action-dodge), towards its
`direction`. A `click` and a `skill` can have the `height` of the [WebSocket messages](websocket.md#websocket-protocol), which only changes
where the bolts of a hero are drawn. A `guard` with `isDown` holds the [guard](defence.md#the-action-guard) or lets go of it, and `raise`, `lower` and
`resetAttributes` are the [actions with attributes](progression.md#actions-with-attributes), and `learn`, `unlearn` and `resetSkills` those
[with skills](progression.md#actions-with-skills). `skill` uses an [active skill](progression.md#the-action-skill), and `assign` puts one in a [slot](progression.md#slots). `talk` and `choose` are for a [conversation](npcs.md#the-actions), and `travel` takes the hero to another [fire](zones.md#travel). A `direction` is the aim in radians, as `direction`; the WebSocket's
`ClientState` names the same value `dir` (see [WebSocket protocol](websocket.md#websocket-protocol)).

The token is the player's, from `X-Player-Token` or, on a server without login, `Authorization: Bearer`. A success answers
`{success: true, actionsProcessed, timestamp}`, with `timestamp` in Unix milliseconds; a refusal
`{success: false, error}`:

| Case | Status |
|------|--------|
| Done | 200 |
| No token | 401, a denied access (`action`, `missing_token`) |
| An unknown room, after passing the request on to the pod that holds it | 404 "Room not found" |
| A player ID of nobody in the room | 404 "Player not found", a denied access (`player_not_found`) |
| A token that is not the player's | 401 "Invalid player token", a denied access (`invalid_token`); the other endpoints answer 403 |
| A stepped room | 409 |
| A body over 1 MiB or no JSON | 400 "Invalid request format" |
| An action of an unknown `type`, or an invalid `key` or `click` | 400 |

The actions are applied one by one, in order. On an invalid action the ones before it in the list
have already been applied when the 400 is sent. The [training step](training-step.md#training-step-api)
instead checks every action before it applies any.

Handler: [http_handlers.go](../../../backend/pkg/engine/server/http_handlers.go) (search for
`HandleBotAction`)
