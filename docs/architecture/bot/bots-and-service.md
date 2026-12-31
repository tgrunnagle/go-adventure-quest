# Game client, bots and Bot Service

> **Covers**: The async game client, the bot that plays a model as a player, and the Bot Service
> that runs bots in live rooms.
>
> **Code**: [`bot2/src/bot/client/`](../../../bot2/src/bot/client/),
> [`bot2/src/bot/bots/`](../../../bot2/src/bot/bots/), [`bot2/src/bot/service/`](../../../bot2/src/bot/service/),
> [`bot2/Dockerfile`](../../../bot2/Dockerfile), [`bot2/models/`](../../../bot2/models/)
>
> **Related**: [Data models](data-models.md), [Enemies of live games](enemy-service.md), [Model registry
> and metrics](registry.md), [HTTP API](../backend/http-api.md), [Bot players and Bot Action
> API](../backend/bot-api.md), [WebSocket
> protocol](../backend/websocket.md)

## Game Client (`client/`)

Async communication with the Go backend.

| Reference | Description |
|-----------|-------------|
| [game_client.py](../../../bot2/src/bot/client/game_client.py) | `ClientMode` enum - WEBSOCKET or REST mode |
| [game_client.py](../../../bot2/src/bot/client/game_client.py) | `GameClient` - Unified HTTP/WebSocket client |
| [http_client.py](../../../bot2/src/bot/client/http_client.py) | `GameHTTPClient` - Low-level REST wrapper |

**WebSocket URL:** in WebSocket mode the client opens one connection per game, to `ws_url` with
`roomId=<room ID>` added to its query. A query that `ws_url` has already is kept. A dropped
connection is not opened again.

**Order of full updates:** updates can arrive in another order than the server read their states in
(see [backend/websocket.md](../backend/websocket.md#websocket-protocol)). The client drops a full
update whose `seq` is lower than that of the last full one it applied to its cached state, so a late
one cannot bring back an older state. It still passes the message to its handlers, which read
the cached state. Other updates apply whatever their `seq`: they carry no blocks. A new
connection starts the order again. So does a `RejoinGameResponse` with another `roomId`, which comes when the player
has gone into another [zone](../backend/zones.md): the client takes over the room and the size of its map, and drops the
cached state until the first full update.

**Key methods:** `connect()`, `create_game()`, `join_game()`, `get_game_state()`,
`wait_for_game_state()`, `send_keyboard_input()`, `send_mouse_input()`, `send_direction()`,
`register_message_handler()` / `unregister_message_handler()`, `get_stats()`,
`exit_game()`, `wait_closed()`, `close()`. It has no step method: the stepped environment steps
rooms itself (below).

**Key endpoints:** `/api/createGame`, `/api/joinGame`, `/api/rooms/{id}/state`,
`/api/rooms/{id}/players/{pid}/action`. The stepped environment calls `/api/createGame`,
`/api/joinGame` and `/api/training/step` itself, with one synchronous `httpx.Client`. In REST mode
`get_game_state()` polls `/api/rooms/{id}/state`, which carries no `trainingComplete`, so
such a state is never over.

---

## Bot Implementations (`bots/`)

A **bot player** is a model on the seat of a player in a live room. It needs a
[game whose learner is a player](training.md#games-with-a-player-as-the-learner), and there is none for now:
the backend refuses bots in every game ([games with bot players](../backend/bot-api.md#bot-players)), and no
model for them ships. What follows works with any game that has them, and is tested with the
[toy game](../../../bot2/tests/unit/toy_game.py).

[neural_net_bot.py](../../../bot2/src/bot/bots/neural_net_bot.py) has `NeuralNetBot`, which decides, and
`NeuralNetBotRunner`, which connects it to a game client.

**NeuralNetBot** takes an SB3 model (anything with `predict(observation, deterministic=...)`, the
`ControlsModel` protocol) and the adapter of its game. Each step it parses the
[room's state](data-models.md#state-of-a-room-modelsgame_statepy), builds the game's observation at the sim
time of the state and with the controls it chose last, takes controls from the model (deterministically by
default), returns the control mapping's events, and keeps `controls_in_effect()` as the next previous
controls. `NeuralNetBotRunner` sends every one of them, as keys, clicks and directions (`send_bot_action()`).

**Sim time:** the server sends its sim clock as `simTimeMs` with every update and room state (see
[backend/websocket.md](../backend/websocket.md#websocket-protocol)), and `RoomState.sim_time_ms` holds it. The
bot reads times from it, never from a clock of its own, which can be apart from it. A state without it raises
a `ValueError`.

**Decision interval:** the least wall time between two decisions of a live bot. `NeuralNetBotRunner`
skips a state that arrives sooner than that after its last decision, sends nothing for it, and
leaves the previous controls unchanged; it decides on the first state after the interval, and at
once after `reset()`. The interval is `NeuralNetBotConfig.decision_interval_ms`, timed on a
monotonic clock. Each model's interval is its own: the Bot Service sets it to `20 × decision_ticks`
ms of the model's metadata (`ModelMetadata.decision_interval_ms`, see [Model
Registry](registry.md#model-registry-trainingregistry)), 80 ms for every model whose metadata
predates the field. It equals one decision of the model's training
(`TICK_MS * ticks_per_step * decision_steps`), so the policy decides at close to the cadence it was
trained at. The config's own default, used where no
model's metadata is at hand, is 80 ms (`TICK_MS * DEFAULT_TICKS_PER_STEP`). It is a minimum, checked
only when a state arrives: a state that comes slightly early is skipped, and the next interval
starts from the decision that was made, so a live step runs somewhat longer than a training step,
about 90 ms on average in a local room. It also breaks a feedback loop: the server broadcasts a
state for every key event, so a bot that decided on every state and re-sent its held move key each
time would prompt its own next decision without limit.

---

## Bot Service (`service/`)

The Bot Service runs live bots: it joins games with them and plays until they leave. Players reach
it only through the backend, whose `GET` and `POST /api/rooms/{id}/bots`,
`DELETE /api/rooms/{id}/bots/{botId}` and `GET /api/botModels` ask it (see
[backend/bot-api.md](../backend/bot-api.md#bot-players)). It has no authentication, so it must not be
public. `task bot2:service` starts it, and `task bot2:service:dev` with auto-reload on
`127.0.0.1` only, both with `bot2/models/` as the registry unless `MODEL_REGISTRY_PATH` is set.

| Reference | Description |
|-----------|-------------|
| [bot_service.py](../../../bot2/src/bot/service/bot_service.py) | The HTTP API (FastAPI) |
| [bot_manager.py](../../../bot2/src/bot/service/bot_manager.py) | `BotManager` - Adds and removes bots, and keeps the limits |
| [difficulties.py](../../../bot2/src/bot/service/difficulties.py) | `DifficultyMap`, `load_difficulty_map()` - Which bot plays each difficulty |
| [websocket_bot.py](../../../bot2/src/bot/service/websocket_bot.py) | `WebSocketBotClient` - The connection of one bot |
| [enemy_controller.py](../../../bot2/src/bot/service/enemy_controller.py) | `EnemyManager` - Plays [enemies of live games](enemy-service.md) |
| [\_\_main\_\_.py](../../../bot2/src/bot/service/__main__.py) | Entry point, reads the environment variables |

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/bots/spawn` | POST | Add a bot to a room |
| `/bots/{bot_id}` | DELETE | Remove a bot from its room; with `room_code`, only a bot of that world |
| `/bots`, `/bots/{bot_id}` | GET | The bots that have joined, in the order they joined, with `room_code` only those of that world; and one of them (404 while it is still starting) |
| `/bots/models` | GET | The models that loaded |
| `/enemies/control` | POST | Control the [enemies of a live room](enemy-service.md) |
| `/health` | GET | Health check |

| Variable | Default | Meaning |
|----------|---------|---------|
| `BOT_SERVICE_HOST`, `BOT_SERVICE_PORT` | `0.0.0.0`, `8080` | Where the service listens |
| `GAME_SERVER_HTTP_URL`, `GAME_SERVER_WS_URL` | `http://localhost:4000`, `ws://localhost:4000/ws` | The game server |
| `MODEL_REGISTRY_PATH` | none | The [model registry](registry.md#model-registry-trainingregistry). Without it, or with a registry of no usable model, the service has no bot players. The image sets it to its [shipped models](#bot-service-service). The [difficulty map](#bot-service-service) and the models of [enemies](enemy-service.md) are read from it too |
| `DEFAULT_DEVICE` | `cpu` | Where the models run. The image has no CUDA |

**Models** are loaded once, when the service starts, and all bots of a model share it. A model that
does not load, does not fit its game's observation and controls (`ModelSpaceMismatchError`), predates the SB3
format (`LegacyModelError`), or is of a game without bot players, such as the quest, is left out with one line
in the log, as is one whose metadata does not validate, such as a `decision_ticks` outside 1 to 50. Each
bot decides at its model's [decision interval](#bot-implementations-bots), `20 × decision_ticks` ms
of the model's metadata, and `/bots/models` returns each model's `ModelMetadata`. A model
added to the registry later is not seen until a restart. Reading a registry writes nothing, so it
can be on a read-only filesystem. The process uses one torch thread, as one process has one CPU.

**Difficulty map:** `difficulties.yaml` in the registry's directory says which model plays each
difficulty, `easy`, `medium` and `hard`. An entry is `{model_id: <id>}`, a loaded model, or null, as is a
difficulty that the file leaves out: nobody plays that one, and a bot of it is refused. The shipped map,
[`bot2/models/difficulties.yaml`](../../../bot2/models/difficulties.yaml), names no model. It changes only
through a reviewed PR, like the models. Without a registry, or with one that has no such file, the service
uses `BUILT_IN_DIFFICULTY_MAP`, which names none either, and logs that.

The map is read once, at the start, after the models. The service does not start with a file that is not a
valid map, with an error that names the file and the difficulty (`DifficultyMapError`): an unknown key, a
value of another type, or a model that did not load. So a bot's mark never names a difficulty that it does
not play.

**Shipped model:** a trained model in `bot2/models/`, a model registry in the repository that the
service's image contains. None for bot players ships; those of [enemies](enemy-service.md) have a registry
of their own in it, `enemies/`. `/bots/models` lists the shipped models of bots, not those of
enemies, and adding a `neural_network` bot of any other model answers 400, "Model '<id>' is not available". Loading a model can run code from its file, so models come
only through a reviewed PR, which copies one there from the registry it was trained in (see the
[bot2 README](../../../bot2/README.md#shipping-a-model)). `TestShippedModels` fails if one does not
load or fit. The model files are stored in Git LFS, and the image build fails when one is an
LFS pointer rather than the model; it builds with no models, and fails without the
`index.yaml` of either registry.

**Deployment:** `task compose` runs the image built from `bot2/Dockerfile` and sets
`BOT_SERVICE_URL` on the backend. It is never published to a host port.

**Adding a bot:** the body of `/bots/spawn` is `room_code`, `room_password` (default `""`) and
`bot_config`: `player_name` (default `Bot`) and either `difficulty`, or `bot_type` (only
`neural_network`) with `model_id` or else `generation` (the first loaded model of that generation).
With `difficulty` the model of the difficulty map plays, and the service appends the **difficulty
mark**, ` (E)`, ` (M)` or ` (H)` (`DIFFICULTY_MARKS`), to the name. A bot is described (`BotInfo`) by
`bot_id`, `bot_type`, `model_id`, `difficulty` (null for a bot added by `bot_type`), `player_name`
(with its mark), `room_code` and `is_connected`; for a bot added by difficulty, `model_id` is that of the
map's entry.
`/bots/spawn` answers once the bot has joined (its WebSocket connection included)
or was refused, and after 8 s at the latest (`SPAWN_TIMEOUT_SEC`), below the 10 s for which the
backend waits. A bot that has not joined by then is given up, and what it holds is closed after the
answer. If its join did succeed, the server removes the player that never connected. The join is
sent once and never retried, as a lost answer may hide a join that succeeded. A refusal has the body
`{"success": false, "bot_id": null, "error": "..."}`:

| Case | Status |
|------|--------|
| The bot joined | 200 |
| The bot's join was refused | That of the join, with its error and `Retry-After` |
| A difficulty that no model plays | 409, "No bot plays the difficulty \<difficulty>" |
| A limit of the service | 409 for the world, 503 for the service |
| A model that did not load or does not exist, or no loaded model of the `generation` | 400 |
| A `bot_type` without a model, or an unknown one; both or neither of `difficulty` and `bot_type`; a `difficulty` with a model, or an unknown one | 422, FastAPI's own answer, without `error` |
| Any other failure | 500, "The bot could not be added" |
| Joining took over 8 s, or the game server did not answer | 504 |

Any other exception is only logged, as its text can hold internal addresses.

**Limits:** at most 4 bots in a world (`MAX_BOTS_PER_ROOM`, counted by the code that its rooms
share) and 50 in all (`MAX_BOTS`). A bot holds
its place from the start of the spawn until the spawn fails or the bot leaves. A spawn that timed
out frees its place with its answer, so for a moment the game server can hold a player more than the
limits allow. That one never plays: the cleanup of the spawn or of the server removes it.

**The world of a request:** `GET /bots` and `DELETE /bots/{bot_id}` take an optional query parameter
`room_code`, which the backend always sends. It is the code of a world, which all its
[zones](../backend/zones.md) share. With it, `GET /bots` lists only the bots of that world, and
`DELETE` answers 404 for a bot of another world, which plays on. The service does not know the zone of
a bot: the backend [narrows the list to the zone](../backend/bot-api.md#bot-players) itself. The code
matches in any case, as the game server finds a world by its code in any case.

**When a bot leaves:** a bot joins with `isBot: true`, as a [bot
player](../backend/bot-api.md#bot-players), so it does not keep its room alive. It leaves the service
when it is removed, when its connection closes, or when it got no `GameState` for 30 s
(`GAME_STATE_TIMEOUT_SEC`). The server sends every room a full update each 10 s, and removing a room
closes no connection, so that is how a bot notices that its room is gone.

**The client of a join:** the bot's join carries the `X-Forwarded-For` of the spawn request, so that
it counts for the client that added the bot (see [Client
Limits](../backend/siem-and-limits.md#client-limits)). The header holds an address, so it is logged
nowhere. uvicorn runs without proxy headers for that reason: with them it would write the address
into its access log.
