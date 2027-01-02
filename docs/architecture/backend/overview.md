# Backend overview and directory tree

> **Covers**: What the game server does, its tech stack, the source tree of `backend/`, and where to
> extend it.
>
> **Code**: [`backend/`](../../../backend/)
>
> **Related**: [Server, rooms and events](rooms.md), [The seam between
> the engine and the game](ruleset.md), [HTTP API](http-api.md), [WebSocket
> protocol](websocket.md), [Bot players and the Bot Action API](bot-api.md), [The quest](quest.md),
> [Architecture index](../README.md)

Go-based authoritative game server for a co-op game, [the quest](quest.md). Handles real-time
simulation, WebSocket communication, and HTTP APIs for game management and ML bot
integration.

## Project Summary

The backend is a multiplayer game server that:
- Manages game rooms with independent tick loops (default 50 Hz)
- Takes the inputs of players and of the Bot Service's bots over WebSocket, and of training over
  HTTP: one [training step](training-step.md#training-step-api) request carries the inputs for many
  rooms
- Runs the simulation: heroes and enemies that walk among walls, attacks, items and checkpoints
- Supports training mode with higher tick frequencies (up to 20x) for ML bot training
- Tracks the kills, deaths and damage of each player per room
- Joins the rooms of the maps of a world, its [zones](zones.md), into one: heroes walk from one to another
- Keeps worlds in a Postgres database, if it has one, and opens them again with their code

## Tech Stack

- **Go 1.27+** with standard library HTTP server
- **gorilla/websocket** - WebSocket support
- **google/uuid** - Unique identifiers
- **pgx** - Postgres, for [worlds](worlds.md)
- **go-oidc** - Checks access tokens, for [login](login.md)
- **gonum** - Numerical/geometry computations
- **OpenTelemetry Go** - Logs API and SDK, and the OTLP/HTTP exporter, for [SIEM
  events](siem-and-limits.md#siem-events)

## Directory Structure

```
backend/
├── main.go                           # Entry point: reads the environment variables (TRAINING_STEP_API_ENABLED, RATE_LIMIT_PROXY_HOPS,
│                                     #   BACKEND_PEERS_HOST, DATABASE_URL, OTEL_EXPORTER_OTLP_ENDPOINT, those of login), builds the server, serves the routes,
│                                     #   with peers also the room directory on port 4002, and saves the worlds when it is asked to stop
├── go.mod / go.sum                   # Go module (go-ws-server)
├── Dockerfile                        # Container configuration
└── pkg/
    ├── engine/                       # Rooms, network, objects, maps: what does not depend on the rules
    │   ├── ruleset.go                # Game, Ruleset and Room: the seam between the engine and a game
    │   ├── login.go                  # Account and LoginChecker: what the engine needs of a login
    │   ├── world.go                  # SavedGame, SavedRuleset and WorldStore: what the engine needs to save worlds
    │   ├── server/                   # Rooms and network
    │   │   ├── server.go             # WebSocket server, update queues, connection mgmt
    │   │   ├── game_room.go          # Room lifecycle, tick loop, training mode
    │   │   ├── settings.go           # The name of the world, which a game master can change
    │   │   ├── settings_handlers.go  # The game master's settings endpoint
    │   │   ├── login.go              # Which requests need a login, and what they get without
    │   │   ├── game_master.go        # Who the room's game master is, and when the role passes on
    │   │   ├── username.go           # Which names stand for one hero
    │   │   ├── view.go               # What of an update goes to a player that gets a part of the map only
    │   │   ├── enemy_control.go      # Asks the Bot Service to control the enemies of live rooms, and takes its messages
    │   │   ├── bot_lists.go          # Lists of a room's bots and of the bot models, from the Bot Service
    │   │   ├── http_handlers.go      # REST API endpoint implementations
    │   │   ├── http_types.go         # HTTP request/response DTOs
    │   │   ├── routes.go             # HTTP route registration (RegisterRoutes)
    │   │   ├── message_handlers.go   # WebSocket message routing & event processing
    │   │   ├── room_manager.go       # Room registry and lookup
    │   │   ├── lost_players.go       # Removes people without a connection
    │   │   ├── room_closing.go       # Closes a world before the cleanup removes its rooms
    │   │   ├── world.go              # What the rooms of a world share: its members, name and newest state; joining and closing it
    │   │   ├── party.go              # Party messages: who is in a world, and where the heroes of the zone are
    │   │   ├── zones.go              # The zones of a world, and the way of a player from one to another
    │   │   ├── worlds.go             # Makes, saves and wakes the rooms of worlds
    │   │   ├── world_saver.go        # Writes the documents of worlds to the store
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
    │   ├── constants/constants.go    # Units, cell size, state keys any object may have
    │   ├── geo/                      # Geometric primitives (Circle, Line, Polygon, Box), collision detection
    │   ├── grid/grid.go              # Uniform grid: finds what is near a place
    │   ├── movement/slide.go         # Moves a circle among solids seen from above, sliding along them
    │   ├── simclock/simclock.go      # The sim clocks: WallClock and ManualClock
    │   └── types/api_types.go        # WebSocket message types, game state DTOs
    │
    ├── quest/                        # The co-op game
    │   ├── quest.go, maps/           # The game, its actions and its maps
    │   ├── kinds.go, kinds.json      # The numbers of each kind of actor, the attack mechanics; the JSON is embedded in the binary
    │   ├── constants.go              # State keys, events
    │   ├── actor.go                  # Heroes and enemies, their inputs and attacks; checkpoints
    │   ├── bolt.go                   # What archers, bows and spells shoot, and explosions
    │   ├── brain.go                  # The script of an enemy that inputs can control
    │   ├── raid.go                   # The script of a script-only enemy with a sweep
    │   ├── stalk.go                  # The script of a script-only enemy with a shot
    │   ├── boss.go                   # The script of a boss, its hall, and what it leaves
    │   ├── paths.go                  # The ways of script-only enemies around walls
    │   ├── stamina.go, roll.go, guard.go # Stamina, the dodge roll of heroes, the guard of heroes and shieldbearers
    │   ├── hold.go                   # When a player pressed, and when a blow on a hero is settled
    │   ├── moves.go                  # What a client needs to predict its hero
    │   ├── weapons.go, items.json    # The weapons of heroes and their attack sets
    │   ├── item.go                   # Items on the ground and held, the actions with them
    │   ├── progression.go, progression.json # The levels of heroes, and how experience gives them
    │   ├── attributes.go             # The attributes of heroes, and the points that they spend on them
    │   ├── skills.go                 # The skill trees, and the ranks that heroes learn
    │   ├── active.go                 # The active skills: their attacks, numbers and cooldowns
    │   ├── challenge.go              # The heal and the taunt of Challenge
    │   ├── mana.go                   # The mana of heroes, which spells cost
    │   ├── slow.go                   # How spells slow enemies
    │   ├── chain.go                  # The strikes of Chain Lightning, one after the other
    │   ├── hotbar.go                 # The slots of heroes for their active skills
    │   ├── passage.go                # Passages to other zones, and what a hero takes along
    │   ├── fires.go                  # The fires that a hero has touched
    │   ├── travel.go                 # The travel of heroes between them
    │   ├── gate.go                   # Gates, their levers and their bosses
    │   ├── story.go, story.json      # The main quest: its chapters, goals and last words
    │   ├── npcs.go, npcs/            # NPCs, their files, and the conversations of heroes
    │   ├── saved.go                  # What of the rules is saved with a world, and loaded again
    │   └── rules.go                  # The rules of a room: the tick, blows, death, reset, views
    │
    ├── store/
    │   ├── store.go                  # Worlds in Postgres: the only SQL
    │   └── storetest/                # Databases and a proxy for tests
    │
    ├── login/
    │   ├── login.go, keys.go         # Checks access tokens against the provider's keys; the settings of login
    │   └── logintest/                # A stand-in for a provider, for tests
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
| New game object type | Implement `GameObject` interface, add to `quest/`, or to `engine/game_objects/` if it does not depend on the rules. One that a map places goes in `buildMap()` in `engine/game_maps/map_maker.go`, with a character of the layout, and in `Catalog.ViewLayout()` if the layouts of `GET /api/maps` should show it |
| New rule of a room, or new action, statistic or room state | See [The seam between the engine and the game](ruleset.md) |
| New state of the quest that a world keeps | Add it to `savedZone` or `savedHero` in `quest/saved.go`, and set `rules.zoneChanged` or `Actor.hasChanged` where it changes (see [Worlds](worlds.md#what-is-saved)) |
| New table or column of the database | Add a migration to `migrations` in `store/store.go` (see [Worlds](worlds.md#the-database)) |
| New state key of an actor | Add it to `quest/constants.go` and `Actor.publish()` |
| New kind of enemy | Add it to `quest/kinds.json` and its copy in bot2, its cell to a layout, and its look to `ActorGameObject.js` (see [The quest](quest.md#actors)). A new way to attack is a `Mechanic` in `quest/kinds.go`, with its part in `strike()` in `quest/rules.go` and `canHit()` in `quest/brain.go`. A script-only kind needs a script for its mechanic in `scripts` there |
| New weapon of the quest | Add it to `quest/items.json` and its copy in bot2, its cell to a layout, and its look to `Weapons.js` (see [Items](items.md#weapons-and-attack-sets)) |
| New NPC, or a new line of one | Add it to the file of its map in `quest/npcs/` (see [NPCs and conversations](npcs.md#the-files)), and a new look to `FRAMES` in the client's [Sprites.js](../../../frontend/public/Sprites.js) |
| New HTTP endpoint | Add handler in `http_handlers.go`, register it in `RegisterRoutes()` in `routes.go`, or for a path under `/api/rooms/{id}/` in `routeRoomRequest()` there. If it makes something without a login, count it towards a [client limit](siem-and-limits.md#client-limits) after its validation, as `HandleCreateGame` does |
| New WebSocket message | Add type to `types/api_types.go`, handler in `message_handlers.go`, and a `case` for it in the `switch msg.Type` of `handleConnection()` in `server.go` |
| New check of a token, password or player | Report a refusal with `reportDenied()`, as the handlers do, and list a new `operation` or `reason` in [SIEM Events](siem-and-limits.md#siem-events) |
| New SIEM event | Add a method to `siemEvents` in `siem_events.go`, with no text from a request, and a row in [SIEM Events](siem-and-limits.md#siem-events). If a client can cause it without a login, a [client limit](siem-and-limits.md#client-limits) has to bound it |
| New event type | Add to `quest/constants.go`, subscribe in relevant objects, and add it to `IsPublicEvent()` in `quest/rules.go` if clients need it. |
| New map | Add JSON + layout file to `quest/maps/` (see [Maps](maps.md#maps)), with a `theme` from `ROOM_THEMES` and its `order` in the list, and its type to `MAP_TYPES` in bot2's [`models/scenarios.py`](../../../bot2/src/bot/models/scenarios.py): bot2's `TestMapTypes.test_match_backend` fails otherwise. `TestShippedMaps` checks the map. A zone of the world also needs [passages](maps.md#passages) there and back, and an [`id_prefix`](maps.md#ids-that-worlds-keep) |
