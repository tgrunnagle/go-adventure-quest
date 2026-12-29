# Server, rooms and events

> **Covers**: The `Server`, a `GameRoom`'s lifecycle and tick loop, spawning, the event system and counting kills, and object management.
>
> **Code**: [`backend/pkg/engine/server/server.go`](../../../backend/pkg/engine/server/server.go),
> [`backend/pkg/engine/server/game_room.go`](../../../backend/pkg/engine/server/game_room.go),
> [`backend/pkg/engine/server/event_manager.go`](../../../backend/pkg/engine/server/event_manager.go),
> [`backend/pkg/engine/game_objects/game_event.go`](../../../backend/pkg/engine/game_objects/game_event.go),
> [`backend/pkg/engine/server/object_manager.go`](../../../backend/pkg/engine/server/object_manager.go)
>
> **Related**: [Settings and the game master](game-master.md), [Concurrency model and several pods](concurrency.md),
> [Training step API and training mode](training-step.md)

## Server

Central coordinator managing WebSocket connections and game state broadcasting.

| Item | Location |
|------|----------|
| `Server` struct | [server.go](../../../backend/pkg/engine/server/server.go) |
| `NewServer()` | [server.go](../../../backend/pkg/engine/server/server.go) |
| `HandleWebSocket()` | [server.go](../../../backend/pkg/engine/server/server.go) |
| WebSocket message routing: `handleConnection()`, its `switch msg.Type` | [server.go](../../../backend/pkg/engine/server/server.go) |
| `sendGameUpdate()` | [server.go](../../../backend/pkg/engine/server/server.go) |

**Background goroutines** (started on `NewServer()`):
- `runProcessGameUpdateQueue()` - Broadcasts game state to room connections
- `runProcessSpectatorUpdateQueue()` - Broadcasts spectator list updates
- `runPeriodicUpdates()` - Sends full state snapshot every 10 seconds
- `runCleanupInactiveRooms()` - Once a minute, removes the rooms that are inactive, have no people in
  them, or have had no person connected for a minute (a person who closed the page stays in the room
  so they can rejoin), and then the [bot players](bot-api.md#bot-players) that never connected.
  - A room is inactive after 10 minutes without activity (`ROOM_INACTIVE_TIMEOUT`), and while a
    person, player or spectator, is connected only after 4 hours (`ROOM_CONNECTED_INACTIVE_TIMEOUT`,
    `isInactiveLocked()`): who only watches sends nothing, and a forgotten tab must not hold a room
    forever.
  - Activity is a message, a join, a connection, a disconnection or an action over HTTP of a person,
    a request of the game master, a reset of the room, or a training step. So a click or a movement
    key starts the time over, also for a spectator.
  - Training and stepped rooms are inactive after 10 minutes, with a person connected or not, and are
    never removed for want of a connected person
- `runGameMasterChecks()` - Once a second, passes on the role of each [game
  master](game-master.md#game-master) that has had no connection for 30 s
- `runEnemyControl()` - Once a second, asks the Bot Service to [control the
  enemies](enemy-control.md) of the rooms that need it

**Key fields:**
- `gameStateUpdateQueue` (chan, buffer 100) - Queues game state broadcasts
- `spectatorUpdateQueue` (chan, buffer 100) - Queues spectator list broadcasts
- `connectionsByRoom` (map[string]map[string]*Connection) - Room → Connection tracking
- `roomManager` (*RoomManager) - All active game rooms
- `enemyControls` (map[string]*enemyControl) - Room → its enemy controller and control token

## GameRoom

Each room runs an independent tick loop with its own game state, except a stepped room, which has no
tick loop and advances only when stepped (see [Stepped Rooms](training-step.md#stepped-rooms)).

| Item | Location |
|------|----------|
| `GameRoom` struct | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `NewGameRoomWithTrainingConfig()` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `WithClock()` / `AsStepped()` / `WithSeed()` / `WithTeams()` room options | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `removePlayerObject()` (what a leave takes out of the game) | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `StartTickLoop()` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `Handle()` (event processing) | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `Reset()` (training episode reset) | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `TrainingOptions` struct | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |

**Tick configuration:**
- Default: 20ms (50 Hz)
- Min: 1ms (1000 Hz) - the highest tick frequency, used by `TickMultiplier` 20x
- Max: 1000ms (1 Hz)

**Construction options:** `NewGameRoom`, `NewGameRoomWithTickConfig` and
`NewGameRoomWithTrainingConfig` build wall-clock rooms. `WithClock(clock)` runs the room on a
different sim clock (see [Extrapolation](physics.md#extrapolation)). `WithSeed(seed)` seeds the
room's random source, which picks spawn locations (see the `random` field of `GameRoom`); without
it the room seeds itself from real entropy. `AsStepped()` makes a stepped room on a new manual
clock. `WithTeams()` gives a [stepped room](training-step.md#stepped-rooms) two teams. Objects
handle an event in the order they subscribed (the map's objects first), so two rooms with the same
seed, map and manual clock, fed the same inputs at the same ticks, play out the same game.

**Spawn locations:** a join, a respawn and a reset each draw a spawn location with the room's random
source, uniformly among the map's unoccupied locations, or among all of them when every one is
occupied.
- **Occupied location**: a spawn location within 100 px (`SpawnOccupiedDistancePx`) of a living
  player other than the one spawning. The distance is direct and ignores the room wrap; positions
  are those of the players' last handled events.
- During a reset only the players it has already placed occupy a location, so
  after a seeded reset the spawn locations depend only on the seed, not on where players stood
  before it.

## Role switch

A person in a room changes between playing and spectating with `SetSpectator` (see [WebSocket
Protocol](websocket.md#websocket-protocol)), as often as it likes, without leaving: it keeps its ID,
token, connection, place among the room's 16 and the role of [game
master](game-master.md#game-master). `setSpectator()` in
[role_switch.go](../../../backend/pkg/engine/server/role_switch.go) does it in one hold of `simLock`.

- **Spectator**: a person in a room without a player object (`ConnectedPlayer.IsSpectator`). It
  joined as one, or switched.
- **To spectator**: its player object goes as with a leave (`removePlayerObject()`). Its stats go
  too.
- **To player**: it gets a new player object as with a join (`Ruleset.NewPlayer()`), with no
  statistics. It is dead and respawns after the usual 5 s (`StartRespawning()`), without a death
  counted, so that switching twice skips no respawn. It is no join: a full room does not refuse it.
- **Refused**, without an answer: a bot player, everybody in a training or stepped room, a person
  that has the role already, and one that has left meanwhile.
- A switch sends the room a full update and the list of its spectators. It sends no [SIEM
  event](siem-and-limits.md#siem-events).

## Event System

Subscription-based event model with priority queue processing.

| Item | Location |
|------|----------|
| `GameEventManager` struct | [event_manager.go](../../../backend/pkg/engine/server/event_manager.go) |
| `Handle()` (event dispatch) | [event_manager.go](../../../backend/pkg/engine/server/event_manager.go) |
| `Subscribe()` | [event_manager.go](../../../backend/pkg/engine/server/event_manager.go) |
| Event types | [game_event.go](../../../backend/pkg/engine/game_objects/game_event.go) |
| `GameEvent` struct | [game_event.go](../../../backend/pkg/engine/game_objects/game_event.go) |

**Event types:**
| Event | Purpose |
|-------|---------|
| `game_tick` | Physics simulation step (fired by room tick loop) |
| `player_key_input` | Key press/release: W, A, S, D or SPACE |
| `player_keys_released` | Release of every key a player holds, when its connection closes or it rejoins |
| `player_click_input` | Mouse click for shooting and catching |
| `player_direction` | Aim direction update |
| `collision` | Object collision detected |
| `object_created` / `object_destroyed` | Lifecycle events |
| `player_died` | Player death (triggers respawn, stats update). |
| `arrow_caught` | A player caught another player's arrow. `objectID` is the player; `x` and `y` are where the arrow touched it |

**Stomps after a tick:** objects handle a tick one after another, in the order they subscribed, so a
check inside a player's own handler would compare a player that has moved with one that has not. So
the rules check players against each other: once every object has handled a `game_tick`,
`GameRoom.Handle()` calls `Ruleset.AfterTick()`, which calls `ResolveStomps`. It finds every stomp first, then kills the victims in the
order they joined, then bounces the stompers that did not die themselves. The `player_died` and
`object_created` events it returns join those of the tick, so stats and updates treat a stomp like
any other kill. [Player](game-objects.md#player) has the rule.

**Counting kills:** `player_died` names the victim (`objectID`) and the killer (`killerID`). A death
whose victim is its own killer would be a self-kill, a death and no kill, which nothing in the game
causes now.

**Events sent to clients:** `GameEventManager` passes on `object_created`,
`object_destroyed` and the event types that `Ruleset.IsPublicEvent()` names: `player_died`,
`arrow_caught` and `collision`.

## Object Management

| Item | Location |
|------|----------|
| `GameObjectManager` struct | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) |
| `HandleEvent()` (create/destroy) | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) |
| `GetDynamicObjects()` (all but the map's) | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) |

- A removed object leaves nothing behind: `GetObject(id)` returns `(nil, false)` for it, so a room
  that is never reset does not grow.
- `GetAllObjects` returns the map's objects first, in the order the map was built in, then the other
  objects in the order they were added.
- The manager holds the room's map (`CurrentMap()`), which never changes.
- `statesOf` and `GetAllStates` must not be called with the manager's `Mutex` held: a player's
  `GetState` waits for the event the player is handling.
