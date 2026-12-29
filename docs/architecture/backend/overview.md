# Backend overview and directory tree

> **Covers**: What the game server does, its tech stack, the source tree of `backend/`, and where to
> extend it.
>
> **Code**: [`backend/`](../../../backend/)
>
> **Related**: [Server, rooms and events](rooms.md), [The seam between
> the engine and the game](ruleset.md), [HTTP API](http-api.md), [WebSocket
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
    ├── engine/                       # What any game needs
    │   ├── ruleset.go                # Game, Ruleset and Room: the seam between the engine and a game
    │   ├── server/                   # Rooms and network
    │   │   ├── server.go             # WebSocket server, update queues, connection mgmt
    │   │   ├── game_room.go          # Room lifecycle, tick loop, training mode
    │   │   ├── settings.go           # The room's name, which its game master can change
    │   │   ├── settings_handlers.go  # The game master's settings endpoint
    │   │   ├── game_master.go        # Who the room's game master is, and when the role passes on
    │   │   ├── role_switch.go        # A person switches between playing and spectating
    │   │   ├── view.go               # What of an update goes to a player that gets a part of the map only
    │   │   ├── enemy_control.go      # Asks the Bot Service to control the enemies of live rooms, and takes its messages
    │   │   ├── bot_lists.go          # Lists of a room's bots and of the bot models, from the Bot Service
    │   │   ├── http_handlers.go      # REST API endpoint implementations
    │   │   ├── http_types.go         # HTTP request/response DTOs
    │   │   ├── routes.go             # HTTP route registration (RegisterRoutes)
    │   │   ├── message_handlers.go   # WebSocket message routing & event processing
    │   │   ├── room_manager.go       # Room registry and lookup
    │   │   ├── peers.go              # Finds the pod that holds a room, and passes requests on to it
    │   │   ├── room_directory.go     # What the pod knows about which peer owns which rooms, and the rounds that copy it from the peers
    │   │   ├── object_manager.go     # Game object lifecycle management
    │   │   ├── event_manager.go      # Event subscription and dispatch
    │   │   ├── siem_events.go        # The SIEM events: names, attributes, how one is emitted, the limit of deaths
    │   │   ├── client_address.go     # Which client a request comes from, also behind proxies
    │   │   └── client_limits.go      # Client limits: how often a client may do something, and how many clients are remembered
    │   ├── game_objects/
    │   │   ├── base_game_object.go   # GameObject interface + base implementation
    │   │   ├── block_game_object.go  # Static collision geometry
    │   │   ├── clock.go              # Clock, the sim clock every object of a room reads
    │   │   └── game_event.go         # GameEvent, and the event types of the engine
    │   ├── game_maps/
    │   │   ├── catalog.go            # Loads and lists the maps of a game
    │   │   ├── map.go                # Map interface and BaseMap implementation
    │   │   ├── map_maker.go          # Layout parser, block merging
    │   │   └── map_metadata.go       # The fields of a map's JSON file
    │   ├── constants/constants.go    # Units, wrap distance, cell size, state keys any object may have
    │   ├── geo/                      # Geometric primitives (Circle, Line, Polygon, Box), collision detection
    │   ├── grid/grid.go              # Uniform grid: finds what is near a place
    │   ├── movement/slide.go         # Moves a circle among solids seen from above, sliding along them
    │   ├── simclock/simclock.go      # The sim clocks: WallClock and ManualClock
    │   └── types/api_types.go        # WebSocket message types, game state DTOs
    │
    ├── game/                         # The archery game
    │   ├── ruleset.go                # The rules of a room: joins, actions, stomps, statistics, reset
    │   ├── constants.go              # Physics, player and arrow constants, object types, state keys
    │   ├── events.go                 # The event types of the game
    │   ├── maps.go, maps/            # The game's maps: JSON metadata + layout files
    │   ├── teams.go                  # A player's team, and CanHarm(): who can harm whom
    │   ├── player_game_object.go     # Player entity with input/combat
    │   ├── player_movement.go        # Player movement, wall push-out, room wrap
    │   ├── action_counts.go          # Stomp kills, catches, shots, dashes and pickups per player
    │   ├── player_dash.go            # Dash: start, direction, end rule
    │   ├── player_jump.go            # Jump and wall jump
    │   ├── player_catch.go           # Arrow catch: window, cooldown
    │   ├── player_keys.go            # Held movement keys
    │   ├── player_stomp.go           # Stomps: the check after a tick, death, bounce
    │   ├── arrow_game_object.go      # Arrow projectile with physics
    │   └── util.go                   # Physics extrapolation utilities
    │
    ├── quest/                        # The top-down co-op game
    │   ├── quest.go, maps/           # The game, its actions and its maps
    │   ├── kinds.go, kinds.json      # The numbers of each kind of actor, the attack mechanics
    │   ├── constants.go              # State keys, events
    │   ├── actor.go                  # Heroes and enemies, their inputs and attacks; checkpoints
    │   ├── bolt.go                   # What archers and bows shoot
    │   ├── brain.go                  # The script of an enemy that inputs can control
    │   ├── raid.go                   # The script of a script-only enemy with a sweep
    │   ├── stalk.go                  # The script of a script-only enemy with a shot
    │   ├── paths.go                  # The ways of script-only enemies around walls
    │   ├── weapons.go, items.json    # The weapons of heroes and their attack sets
    │   ├── item.go                   # Items on the ground and held, the actions with them
    │   └── rules.go                  # The rules of a room: the tick, blows, death, reset, views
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
| New game object type | Implement `GameObject` interface, add to `game/` or `quest/`, or to `engine/game_objects/` if any game can use it. One that a map places goes in `buildMap()` in `engine/game_maps/map_maker.go`, with a character of the layout, and in `Catalog.ViewLayout()` if the map preview should show it |
| New rule of a room, or new action, statistic or room state | See [The seam between the engine and the game](ruleset.md) |
| New state key of a player | Add it to `game/constants.go`, or for an actor of the quest to `quest/constants.go` and `Actor.publish()` |
| New kind of enemy | Add it to `quest/kinds.json`, its cell to a layout, and its look to `ActorGameObject.js` (see [The quest](quest.md#actors)). A new way to attack is a `Mechanic` in `quest/kinds.go`, with its part in `strike()` in `quest/rules.go` and `canHit()` in `quest/brain.go`. A script-only kind needs a script for its mechanic in `scripts` there |
| New weapon of the quest | Add it to `quest/items.json` and its copy in bot2, its cell to a layout, and its look to `Weapons.js` (see [Items](items.md#weapons-and-attack-sets)) |
| New HTTP endpoint | Add handler in `http_handlers.go`, register it in `RegisterRoutes()` in `routes.go`, or for a path under `/api/rooms/{id}/` in `routeRoomRequest()` there. If it makes something without a login, count it towards a [client limit](siem-and-limits.md#client-limits) after its validation, as `HandleCreateGame` does |
| New WebSocket message | Add type to `types/api_types.go`, handler in `message_handlers.go`, and a `case` for it in the `switch msg.Type` of `handleConnection()` in `server.go` |
| New check of a token, password or player | Report a refusal with `reportDenied()`, as the handlers do, and list a new `operation` or `reason` in [SIEM Events](siem-and-limits.md#siem-events) |
| New SIEM event | Add a method to `siemEvents` in `siem_events.go`, with no text from a request, and a row in [SIEM Events](siem-and-limits.md#siem-events). If a client can cause it without a login, a [client limit](siem-and-limits.md#client-limits) has to bound it |
| New event type | Add to `game/events.go`, subscribe in relevant objects, and add it to `IsPublicEvent()` in `game/ruleset.go` if clients need it. |
| New map | Add JSON + layout file to `game/maps/` (see [Maps](maps.md#maps)), with a `theme` from `ROOM_THEMES`. The shipped-map tests `TestShippedLayouts_OppositeEdgesMatch` and `TestShippedMaps_FallFromSpawnLandsOnBlock` check it. A map of the quest goes to `quest/maps/` and to `MAP_TYPES` in bot2's [`models/scenarios.py`](../../../bot2/src/bot/models/scenarios.py): bot2's `TestMapTypes.test_match_backend` fails otherwise |
| New physics constant | Add to `game/constants.go` |
