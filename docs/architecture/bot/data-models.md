# Data models

> **Covers**: The Pydantic models of what bot2 and the server exchange: timing constants, the state of a
> room, and the messages of the HTTP and WebSocket APIs.
>
> **Code**: [`bot2/src/bot/models/`](../../../bot2/src/bot/models/)
>
> **Related**: [Gym environment](gym.md), [Game client, bots and Bot Service](bots-and-service.md),
> [WebSocket protocol](../backend/websocket.md), [HTTP API](../backend/http-api.md)

The models of the server's messages use `model_config = ConfigDict(populate_by_name=True)` with field
aliases, which map snake_case to camelCase. `RoomSettings` and `ScenarioSpec`
([Room settings](gym.md#stepped-vector-environment-gymstepped_envpy)) are frozen and refuse unknown keys.

Nothing here knows a game. What an object of a room means is for the game's adapter to say
([the game adapter](overview.md#the-game-adapter)). The controls, the state and the observation of the
quest are in [Training enemies of the quest](quest-training.md). `ModelMetadata`, the record of a trained
model, is under [Model Registry](registry.md#model-registry-trainingregistry).

## Constants (`models/constants.py`)

| Reference | Description |
|-----------|-------------|
| `TICK_MS`, `DEFAULT_TICKS_PER_STEP` | 20 ms and 4: the length of a tick and of a training step, shared by training and live bots |
| `MAX_TICKS_PER_STEP` | 50 (1 s): the most ticks one decision may span, as the server allows per training step |

`MAP_TYPES` ([scenarios.py](../../../bot2/src/bot/models/scenarios.py)) lists the maps of the quest, which a
`ScenarioSpec` may name. `TestMapTypes.test_match_backend` compares it with the files in
[`backend/pkg/quest/maps/`](../../../backend/pkg/quest/maps/).

## State of a room (`models/game_state.py`)

| Reference | Description |
|-----------|-------------|
| `GameUpdate`, `GameUpdateEvent` | An update message of the WebSocket |
| `RoomState` | What a client knows of a room: the state of each object by its ID, as the server wrote it |
| `RoomState.from_update()` | The state after an update: a full one replaces it, another one changes what it names, and an object whose state is `null` is gone |
| `RoomState.require_sim_time_ms()` | The room's sim clock; a `ValueError` if the server did not say |

The [stepped environment](gym.md#stepped-vector-environment-gymstepped_envpy) builds its states from step
results instead.

## API models (`models/api.py`)

Requests and responses of the REST API: `CreateGameRequest`, `JoinGameRequest`, `GetGameStateResponse`,
`BotActionRequest` and so on. `PlayerStatsDTO` has the kills and deaths of a player, the two statistics that
every game has. The stepped environment builds its room requests as plain dicts, not from these models.

## WebSocket models (`models/websocket.py`)

The messages of the [WebSocket protocol](../backend/websocket.md#websocket-protocol) that the game client
speaks: `KeyStatusRequest` (`Key`), `PlayerClickRequest` (`Click`), `ClientStateRequest` (`ClientState`),
`RejoinGameRequest/Response`, `ExitGameRequest/Response`, and the server's `ErrorMessage`. `GameClient` builds
and reads these messages as plain dicts, and ignores an `ErrorMessage`.
