# Backend overview and directory tree

> **Covers**: What the game server does, its tech stack, the source tree of `backend/`, and where to
> extend it.
>
> **Code**: [`backend/`](../../../backend/)
>
> **Related**: [Server, rooms and events](rooms.md), [HTTP API](http-api.md), [WebSocket
> protocol](websocket.md), [Bot players and the Bot Action API](bot-api.md), [Arrows](arrows.md),
> [Architecture index](../README.md)

Go-based authoritative game server for an arena combat game. Handles real-time
physics simulation, WebSocket communication, and HTTP APIs for game management and ML bot
integration.

## Project Summary

The backend is a multiplayer game server that:
- Manages game rooms with independent tick loops (default 50 Hz)
- Takes the inputs of players and of the Bot Service's bots over WebSocket, and of training over
  HTTP: one [training step](training-step.md#training-step-api) request carries the inputs for many
  rooms
- Runs physics simulation with gravity, collision detection, and screen wrapping
- Runs matches of rounds, where the last one standing scores, in rooms created with them
- Supports training mode with higher tick frequencies (up to 20x) for ML bot training
- Tracks player statistics (kills/deaths) per session

## Tech Stack

- **Go 1.27+** with standard library HTTP server
- **gorilla/websocket** - WebSocket support
- **google/uuid** - Unique identifiers
- **gonum** - Numerical/geometry computations
- **OpenTelemetry Go** - Logs API and SDK, and the OTLP/HTTP exporter, for [SIEM
  events](siem-and-limits.md#siem-events)

## Directory Structure

```
backend/
├── main.go                           # Entry point: reads the environment variables (TRAINING_STEP_API_ENABLED, RATE_LIMIT_PROXY_HOPS,
│                                     #   BACKEND_PEERS_HOST, OTEL_EXPORTER_OTLP_ENDPOINT), builds the server, serves the routes,
│                                     #   with peers also the room directory on port 4002
├── go.mod / go.sum                   # Go module (go-ws-server)
├── Dockerfile                        # Container configuration
└── pkg/
    ├── server/
    │   ├── server.go                 # WebSocket server, update queues, connection mgmt
    │   ├── game_room.go              # Room lifecycle, tick loop, training mode
    │   ├── match.go                  # Phases, rounds and score of a match room
    │   ├── settings.go               # A room's settings and its optional features
    │   ├── settings_handlers.go      # The game master's endpoints: settings, pause, resume and teams
    │   ├── game_master.go            # Who the room's game master is, and when the role passes on
    │   ├── role_switch.go            # A person switches between playing and spectating
    │   ├── bot_lists.go              # Lists of a room's bots and of the bot models, from the Bot Service
    │   ├── http_handlers.go          # REST API endpoint implementations
    │   ├── http_types.go             # HTTP request/response DTOs
    │   ├── routes.go                 # HTTP route registration (RegisterRoutes)
    │   ├── message_handlers.go       # WebSocket message routing & event processing
    │   ├── room_manager.go           # Room registry and lookup
    │   ├── peers.go                  # Finds the pod that holds a room, and passes requests on to it
    │   ├── room_directory.go         # What the pod knows about which peer owns which rooms, and the rounds that copy it from the peers
    │   ├── object_manager.go         # Game object lifecycle management
    │   ├── event_manager.go          # Event subscription and dispatch
    │   ├── siem_events.go            # The SIEM events: names, attributes, how one is emitted, the limit of deaths
    │   ├── client_address.go         # Which client a request comes from, also behind proxies
    │   ├── client_limits.go          # Client limits: how often a client may do something, and how many clients are remembered
    │   │
    │   ├── simclock/
    │   │   └── simclock.go           # The sim clocks: WallClock and ManualClock
    │   │
    │   ├── constants/
    │   │   └── constants.go          # Physics constants, object types, state keys
    │   │
    │   ├── game_objects/
    │   │   ├── base_game_object.go   # GameObject interface + base implementation
    │   │   ├── clock.go              # Clock, the sim clock every object of a room reads
    │   │   ├── teams.go              # A player's team, and CanHarm(): who can harm whom
    │   │   ├── player_game_object.go # Player entity with input/combat
    │   │   ├── player_movement.go    # Player movement, wall push-out, room wrap
    │   │   ├── action_counts.go      # Stomp kills, catches, shots, dashes and pickups per player
    │   │   ├── player_dash.go        # Dash: start, direction, end rule
    │   │   ├── player_jump.go        # Jump and wall jump
    │   │   ├── player_catch.go       # Arrow catch: window, cooldown
    │   │   ├── player_countdown.go   # What a player can do during the countdown of a round
    │   │   ├── player_keys.go        # Held movement keys
    │   │   ├── player_stomp.go       # Stomps: the check after a tick, death, bounce
    │   │   ├── arrow_game_object.go  # Arrow projectile with physics
    │   │   ├── lava.go               # Who the lava of a match with sudden death kills, the check after a tick
    │   │   ├── tiles.go              # Jump pads and spikes of a map: whom they throw up and kill, the checks after a tick
    │   │   ├── crumble.go            # Crumbling platforms of a map: when one goes and comes back, the check after a tick
    │   │   ├── block_game_object.go  # Static collision geometry
    │   │   ├── game_event.go         # Event type definitions
    │   │   └── util.go               # Physics extrapolation utilities
    │   │
    │   ├── game_maps/
    │   │   ├── map.go                # Map interface and BaseMap implementation
    │   │   ├── map_maker.go          # Map factory from JSON metadata
    │   │   ├── map_metadata.go       # Map metadata parsing
    │   │   └── meta/                 # JSON metadata + layout files per map
    │   │
    │   ├── geo/
    │   │   └── shape.go              # Geometric primitives (Circle, Line, Polygon), collision detection
    │   │
    │   └── types/
    │       └── api_types.go          # WebSocket message types, game state DTOs
    │
    ├── siemexport/
    │   └── export.go                 # Sends the SIEM events to an OTLP/HTTP endpoint
    │
    └── util/
        └── util.go                   # Password/code generation, helpers
```

## Extension Points

| To add... | Modify |
|-----------|--------|
| New game object type | Implement `GameObject` interface, add to `game_objects/`. One that a map places goes in `CreateMapFromFile()`, with a character of the layout, as the jump pads and spikes do, and in `ViewLayout()` if the map preview should show it |
| New state key of a player | Add it to `constants.go` |
| New HTTP endpoint | Add handler in `http_handlers.go`, register it in `RegisterRoutes()` in `routes.go`, or for a path under `/api/rooms/{id}/` in `routeRoomRequest()` there. If it makes something without a login, count it towards a [client limit](siem-and-limits.md#client-limits) after its validation, as `HandleCreateGame` does |
| New WebSocket message | Add type to `types/api_types.go`, handler in `message_handlers.go`, and a `case` for it in the `switch msg.Type` of `handleConnection()` in `server.go` |
| New check of a token, password or player | Report a refusal with `reportDenied()`, as the handlers do, and list a new `operation` or `reason` in [SIEM Events](siem-and-limits.md#siem-events) |
| New SIEM event | Add a method to `siemEvents` in `siem_events.go`, with no text from a request, and a row in [SIEM Events](siem-and-limits.md#siem-events). If a client can cause it without a login, a [client limit](siem-and-limits.md#client-limits) has to bound it |
| New event type | Add to `game_event.go`, subscribe in relevant objects, and add it to `isExternalEvent()` if clients need it. |
| New map | Add JSON + layout file to `game_maps/meta/` (see [Maps](maps.md#maps)), with a `theme` from `ROOM_THEMES` and the canvas size of the other maps. Rooms with map rotation play it too. Every room that is not a training room reads every map when it is created (`loadRotation()` in `game_room.go`), so a map that does not load, or has another canvas size, stops all those rooms from being created. The shipped-map tests `TestShippedLayouts_OppositeEdgesMatch`, `TestCreateMapFromFile_ShippedMaps_FallFromSpawnMissesPadsAndSpikes` and `TestGetAllMapsMetadata_ShippedMaps_OneCanvasSize` check it. Add it to `MAP_TYPES` in bot2's [`models/scenarios.py`](../../../bot2/src/bot/models/scenarios.py): bot2's `TestMapTypes.test_match_backend` fails otherwise |
| New physics constant | Add to `constants/constants.go` |
