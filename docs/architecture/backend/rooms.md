# Server, rooms and events

> **Covers**: The `Server`, a `GameRoom`'s lifecycle and tick loop, the options of a room, usernames and joining again, players without a connection, the event system, and object management.
>
> **Code**: [`backend/pkg/engine/server/server.go`](../../../backend/pkg/engine/server/server.go),
> [`backend/pkg/engine/server/game_room.go`](../../../backend/pkg/engine/server/game_room.go),
> [`backend/pkg/engine/server/event_manager.go`](../../../backend/pkg/engine/server/event_manager.go),
> [`backend/pkg/engine/game_objects/game_event.go`](../../../backend/pkg/engine/game_objects/game_event.go),
> [`backend/pkg/engine/server/object_manager.go`](../../../backend/pkg/engine/server/object_manager.go)
>
> **Related**: [Settings and the game master](game-master.md), [Concurrency model and several pods](concurrency.md),
> [Training step API and training mode](training-step.md), [Worlds](worlds.md), [Zones and passages](zones.md)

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
  them, or have had no person connected for a minute, and then the [bot players](bot-api.md#bot-players) that never connected.
  - A room is inactive after 10 minutes without activity (`ROOM_INACTIVE_TIMEOUT`), and while a
    person, player or spectator, is connected only after 4 hours (`ROOM_CONNECTED_INACTIVE_TIMEOUT`,
    `isInactiveLocked()`): who only watches sends nothing, and a forgotten tab must not hold a room
    forever.
  - Activity is a message, a join, a connection, a disconnection or an action over HTTP of a person,
    a request of the game master, a reset of the room, or a training step. So a click or a movement
    key starts the time over, also for a spectator.
  - The rooms of a [world](zones.md) go together, once none of them has a reason to stay. The cleanup first closes the world (`world.close()`, see [Closing a room](#closing-a-room)). It is
    saved before, and goes to sleep (see [Worlds](worlds.md#going-to-sleep)).
  - Training and stepped rooms are inactive after 10 minutes, with a person connected or not, and are
    never removed for want of a connected person
- `worldSaver.run()` and `runChecks()` - Only with a database: write the [worlds](worlds.md#saving), and look
  every 5 s whether another server has the database
- `runPlayerChecks()` - Once a second, passes on the role of each [game
  master](game-master.md#game-master) that has had no connection for 30 s, and removes the people that
  have had none for 60 s (see [Without a connection](#without-a-connection))
- `runEnemyControl()` - Once a second, asks the Bot Service to [control the
  enemies](enemy-control.md) of the rooms that need it

**Key fields:**
- `gameStateUpdateQueue` (chan, buffer 100) - Queues game state broadcasts
- `spectatorUpdateQueue` (chan, buffer 100) - Queues spectator list broadcasts
- `connectionsByRoom` (map[string]map[string]*Connection) - Room → Connection tracking
- `roomManager` (*RoomManager) - All active game rooms, all zones of a world among them, and the codes of all worlds
- `worlds` (*worldSaver) - What waits to be saved, or nil without a database
- `enemyControls` (map[string]*enemyControl) - Room → its enemy controller and control token

## GameRoom

Each room runs an independent tick loop with its own game state, except a stepped room, which has no
tick loop and advances only when stepped (see [Stepped Rooms](training-step.md#stepped-rooms)). Each
room is a [zone](zones.md) of a `world`, most often one of several. The world has the name, the members, when
they were connected, and what is saved. A room of a training game is the only one of its world.

| Item | Location |
|------|----------|
| `world`: what the rooms of one game share | [world.go](../../../backend/pkg/engine/server/world.go) |
| `GameRoom` struct | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `NewGameRoomWithTrainingConfig()` | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
| `WithClock()` / `AsStepped()` / `WithSeed()` room options | [game_room.go](../../../backend/pkg/engine/server/game_room.go) |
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
different sim clock (see [Sim clock](physics.md#sim-clock)). `WithSeed(seed)` seeds the
room's random source (`Room.Intn()`), which the rules may draw from and the quest does not; without it the
room seeds itself from real entropy. `AsStepped()` makes a stepped room on a new manual clock. Objects
handle an event in the order they subscribed (the map's objects first), so two rooms with the same
seed, map and manual clock, fed the same inputs at the same ticks, play out the same game.

**Where players appear:** the [ruleset](ruleset.md) places them. In the quest a hero comes to life on
the first free place in rings around the first spawn location of the map, or around its
[checkpoint](quest.md#actors) once it has one, and on the middle only when no place is free (`spawnPlace()`). A
hero that comes from another zone stands beside the [passage](zones.md#passages) in the same way.

### Closing a room

`removeInactiveRooms()` treats all worlds at the same time, and holds no lock for longer than one step of
`removeWorldIfIdle()` ([room_closing.go](../../../backend/pkg/engine/server/room_closing.go)), which removes all rooms of
a world: it finds the reason to remove the world, saves it if it is saved at all, notes how many have joined or connected so far
(`world.arrivals`), looks for the reason again, and closes the world only if nobody has come or is on the way between two zones, and nothing
that is saved has changed since. Nobody holds the `simLock` of two rooms, so the rooms close one after the other. From
the start of it nobody comes into the world or goes to another zone, and if something that is saved has changed until the last one is closed, all open again. A join records its activity before it adds the player, so the cleanup
notices it one way or the other.

A **closed room** (`GameRoom.closed`) ignores ticks and inputs, joins, leaves, rejoins, role switches, renames
and resets until it is removed a moment later. A join that meets one waits for that (`world.gone`), and looks for the
code again (`joinByCode()`): then the world wakes, or without one the code is of no room any more.

## Usernames

**Username**: the name that a player joins with. In one [world](zones.md), in all of its zones together, it stands for one hero. Names are the same if
they differ only in case or in spaces around them (`username()` in
[username.go](../../../backend/pkg/engine/server/username.go)). Any name is accepted, without a proof.
Training rooms, stepped ones included, have no such rule.

- **After a leave** or a switch to spectator, the world keeps what the [ruleset](ruleset.md) saved of the name. In the quest
  that is its [items and checkpoint](items.md#death-leaving-and-reset). Who joins with the name gets it, in the zone of the checkpoint. With a
  database it [lasts longer](worlds.md) than the rooms.
- **While it has a connection**, playing or spectating, a name cannot join again: 409, "\<name> is playing in
  this game".
- **Without one**, its player is still in the room for [60 s](#without-a-connection), in training and stepped rooms until it
  exits, and can rejoin with its token. Whoever joins with the name
  first takes its place (`world.join()`), whichever zone it is in: the old player leaves, its token is worth nothing any more, and the new
  one gets what the name had, and the role of [game master](game-master.md#game-master) if the old one had it in the same zone. A
  full world does not refuse it, as nobody is added. The rooms of both get a full update and the
  list of their spectators.
- **Joined but never connected**, a player keeps its name for 10 s (`NAME_CONNECT_TIMEOUT`). A page connects
  right after its join, and of two joins at once the second must not take the player from the first.

That a player has no connection and its replacement are one hold of the world's `lock`, and so are the check of a
rejoin and its connection (see [Concurrency](concurrency.md#concurrency-model)). Bot players follow the same
rules.

## Without a connection

Who closes the page sends no exit. It stays in the room, as its hero does, and can rejoin with its token. A
player or spectator that has had no connection for 60 s (`LOST_PLAYER_TIMEOUT`), or has never connected in the
60 s after its join, leaves: `removeLostPlayers()` in
[lost_players.go](../../../backend/pkg/engine/server/lost_players.go) does what an exit does, so its
[username](#usernames) keeps what it had, and its place is free. The server looks once a second. The room gets a
full update and the list of its spectators.

- That it still has no connection and its removal are one hold of the world's `lock`, as is a rejoin. So either the
  rejoin comes first and the player stays, or it is refused with "Player not found in room".
- [Bot players](bot-api.md#bot-players) leave with their connection. In training and stepped rooms nobody is
  removed, since a client may drive them over HTTP alone.
- A page that is refused joins its world again by itself (see [The way back](../frontend/react-app.md#the-way-back)).

## Role switch

A person in a room changes between playing and spectating with `SetSpectator` (see [WebSocket
Protocol](websocket.md#websocket-protocol)), as often as it likes, without leaving: it keeps its ID,
token, connection, place among the world's 16 and the role of [game
master](game-master.md#game-master). `setSpectator()` in
[role_switch.go](../../../backend/pkg/engine/server/role_switch.go) does it in one hold of `simLock`.

- **Spectator**: a person in a room without a player object (`ConnectedPlayer.IsSpectator`). It
  joined as one, or switched.
- **To spectator**: its player object goes as with a leave (`removePlayerObject()`), in the quest with its
  items. Its stats go too.
- **To player**: it gets a new player object as with a join (`Ruleset.NewPlayer()`), with no
  statistics, but with what the world kept for its [username](#usernames). In the quest its hero is
  dead and returns to life after the usual time, without a death counted, so that switching twice gets
  nobody out of a fight. It is no join: a full room does not refuse it.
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

**Event types of the engine:**
| Event | Purpose |
|-------|---------|
| `game_tick` | A step of the simulation (fired by the tick loop or a training step) |
| `object_created` / `object_destroyed` | An object enters or leaves the room |

A game adds its own: those of the inputs that `Ruleset.ParseAction()` returns, and those that tell clients
what happened ([events of the quest](quest.md#state-keys-and-events)).

**After a tick:** objects handle a tick one after another, in the order they subscribed, so a check of two
objects against each other inside a handler would compare one that has moved with one that has not. So once
every object has handled a `game_tick`, `GameRoom.Handle()` calls `Ruleset.AfterTick()`, which sees them
all at the same time. The quest does its whole [tick](quest.md#the-tick) there. The events it returns join
those of the tick.

**Events sent to clients:** `GameEventManager` passes on `object_created`,
`object_destroyed` and the event types that `Ruleset.IsPublicEvent()` names: `actor_hit`, `actor_defended` and `actor_died`
in the quest.

## Object Management

Everything in a room implements `GameObject`. Each object's state also has `id` and `objectType` (such as
`hero`, `enemy`, `bolt` or `block`), which `BaseGameObject.GetState()` adds. Clients create the object that
an `objectType` names.

| Item | Location |
|------|----------|
| `GameObject` interface, `BaseGameObject`, `GameObjectHandleEventResult` | [base_game_object.go](../../../backend/pkg/engine/game_objects/base_game_object.go) |
| `GameObjectManager` struct | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) |
| `HandleEvent()` (create/destroy) | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) |
| `GetDynamicObjects()` (all but the map's) | [object_manager.go](../../../backend/pkg/engine/server/object_manager.go) |

- A removed object leaves nothing behind: `GetObject(id)` returns `(nil, false)` for it, so a room
  that is never reset does not grow.
- `GetAllObjects` returns the map's objects first, in the order the map was built in, then the other
  objects in the order they were added.
- The manager holds the room's map (`CurrentMap()`), which never changes.
- `statesOf` and `GetAllStates` must not be called with the manager's `Mutex` held: an object's
  `GetState` may wait for the event the object is handling, and an object may read the manager from inside
  one.
