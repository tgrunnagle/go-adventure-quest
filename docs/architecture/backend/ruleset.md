# The seam between the engine and the game

> **Covers**: What the engine and the game each do, the `Game`, `Ruleset` and `Room` interfaces, and
> when a room calls the rules.
>
> **Code**: [`backend/pkg/engine/ruleset.go`](../../../backend/pkg/engine/ruleset.go),
> [`backend/pkg/quest/rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [Server, rooms and events](rooms.md), [Concurrency](concurrency.md),
> [Training step API](training-step.md), [Worlds](worlds.md), [Zones and passages](zones.md), [The quest](quest.md)

## Engine and game

`backend/pkg/engine` runs rooms: players and connections, the tick loop, objects, events, updates,
training. `backend/pkg/quest` is [the quest](quest.md), the game that the server plays: its objects,
events, maps and rules. The game imports the engine, and no package of the engine imports the game.
`TestEngine_DoesNotImportGame`
([import_graph_test.go](../../../backend/pkg/engine/import_graph_test.go)) follows the imports of
every engine package to check it. Test files are exempt: those of `engine/server` play the quest
where a test needs a whole game.

They meet in five interfaces in [ruleset.go](../../../backend/pkg/engine/ruleset.go) and
[world.go](../../../backend/pkg/engine/world.go), whose comments are the contract:

| Interface | Implemented by | What it is |
|---|---|---|
| `Game` | the game (`quest.Quest`) | Its name, whether it has [bot players](bot-api.md#bot-players), the maps, and `NewRuleset()`, which makes the rules of a new room. `main.go` passes it to `server.NewServer()`. A server runs one game |
| `Ruleset` | the game (`rules`) | The rules of one room, with their state |
| `SavedGame` | the game (`quest.Quest`), if its worlds can be saved | A `Game` that reads what it has saved: `CheckWorld()` says why it cannot open a [world](worlds.md), `HeroZone()` in which zone a hero joins, and `SplitWorld()` makes zones and heroes of an older format |
| `SavedRuleset` | the game (`rules`), if its worlds can be saved | A `Ruleset` whose state can outlast its room: that of the zone, and that of each hero in it |
| `Room` | the engine (`GameRoom`) | What the rules may use of the room: its options, clock, map, passages, random source and objects, the maps of the zones of its world, and what those [have saved](main-quest.md#who-has-fallen) |

## When the room calls the rules

| Method | When |
|---|---|
| `NewPlayer()`, `PlayerLeft()` | A join and a leave. Outside of training rooms, `Join.Saved` is what the rules last saved for the account (`Join.Account`) or, without login, the [username](rooms.md#usernames) (`Join.Username`), in any zone, which the engine cannot read. A player that comes from another [zone](zones.md) also has a `Join.Arrival`, with what it had on it. `PlayerLeft()` can return a `Keepsake`: what the next join of the player into any zone of the world gets as `Join.Keepsake`, with how long ago it left. The world keeps it in memory for as long as it says that it counts (`keep()`, `takeKeepsake()` in world.go), and never saves it |
| `ParseAction()` | An input arrives: a WebSocket message, a [bot action](bot-api.md#bot-action-api) or an action of a [training step](training-step.md#training-step-api). It checks the action and returns its event |
| `ReleaseInput()` | A player's connection is gone: the event that lets go of its keys and its guard |
| `Moves()` | A player rejoins a room that is not for training: the numbers by which players move, for a client that [predicts](../frontend/prediction.md) them. The engine passes them on as `moves` and knows nothing of what is in them |
| `Controls()` | A training step or an [enemy controller](enemy-control.md) names an object, and once for the objects of a new room |
| `AfterTick()` | Every object has handled a tick. The result also names the players that leave for another [zone](zones.md#the-way-of-a-hero) (`Departures`) |
| `AfterEvent()` | An event that goes to the clients has been handled |
| `IsPublicEvent()` | An event was raised: whether it goes to the clients |
| `Reset()` | A reset, after the random source was reseeded |
| `RoomState()` | An update or a step result is built. It goes out as `roomState` |
| `Stats()` | A step result or `/api/rooms/{id}/stats` is built. It goes out as `playerStats` |
| `ViewArea()` | An update is built: which part of the map a player gets updates of (see [views](websocket.md#websocket-protocol)) |
| `EpisodeOver()` | An update of a training room is built |
| `Save()` | After each tick, input, join and leave, but in a training room: it returns what has changed since the last call, the zone and the heroes apart. What a player had that has left is among it |
| `NoteChanges()` | The room closes, before a last `Save()`: that one also returns the changes that the rules keep back until the next tick |
| `SaveZone()` | A new room: the state of its zone, before anything has changed |
| `Load()` | A world wakes, in the new room of each zone that is saved, without players. With an error, such as for an item that the game no longer has, the world stays asleep |

`ParseAction()`, `ReleaseInput()` and `Moves()` are called without a lock, and so read nothing that changes.
The room calls the others while it holds `simLock` (see [Concurrency](concurrency.md)), so the rules
need no lock for their state, and must not wait for anything that needs `simLock`.

A game's objects take part in events as before: they subscribe with `GetEventTypes()`. An actor that
is not a player and that actions can control, such as most enemies of the quest, is an object for which
`Controls()` returns true. A training step or, in
a live room, the [Bot Service](enemy-control.md) then controls it by its ID, and it can have an entry in
`Stats()`.

`TestToyGame_TwoActors_RunThroughAPIs`
([toy_game_test.go](../../../backend/pkg/engine/server/toy_game_test.go)) has the smallest game: a
player and an enemy on a line. Start from it to see what a ruleset needs.
