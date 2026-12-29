# The seam between the engine and the game

> **Covers**: What the engine and the game each do, the `Game`, `Ruleset` and `Room` interfaces, the
> archery's ruleset.
>
> **Code**: [`backend/pkg/engine/ruleset.go`](../../../backend/pkg/engine/ruleset.go),
> [`backend/pkg/game/ruleset.go`](../../../backend/pkg/game/ruleset.go)
>
> **Related**: [Server, rooms and events](rooms.md), [Concurrency](concurrency.md),
> [Training step API](training-step.md), [The quest](quest.md)

## Engine and game

`backend/pkg/engine` runs rooms: players and connections, the tick loop, objects, events, updates,
training. A server can run several games. `backend/pkg/quest` is [the quest](quest.md), and `backend/pkg/game` is the archery: its objects, events, constants, maps and rules. The
game imports the engine, and no package of the engine imports the game. `TestEngine_DoesNotImportGame`
([import_graph_test.go](../../../backend/pkg/engine/import_graph_test.go)) follows the imports of
every engine package to check it. Test files are exempt: those of `engine/server` play the archery.

They meet in three interfaces in [ruleset.go](../../../backend/pkg/engine/ruleset.go), whose comments
are the contract:

| Interface | Implemented by | What it is |
|---|---|---|
| `Game` | the game (`game.Archery`) | Its name, whether it has [bot players](bot-api.md#bot-players), the maps, and `NewRuleset()`, which makes the rules of a new room. `main.go` passes the first to `server.NewServer()` and any other with `server.WithGame()`. A room plays the game of its map (`gameOf()`), so map types are unique among the games |
| `Ruleset` | the game (`ruleset`) | The rules of one room, with their state |
| `Room` | the engine (`GameRoom`) | What the rules may use of the room: its options, clock, map, random source and objects |

## When the room calls the rules

| Method | When |
|---|---|
| `NewPlayer()`, `PlayerLeft()` | A join and a leave, and both directions of a [role switch](rooms.md#role-switch) |
| `ParseAction()` | An input arrives: a WebSocket message, a [bot action](bot-api.md#bot-action-api) or an action of a [training step](training-step.md#training-step-api). It checks the action and returns its event |
| `ReleaseInput()` | A player's connection is gone: the event that lets go of its keys |
| `Controls()` | A training step or an [enemy controller](enemy-control.md) names an object, and once for the objects of a new room |
| `AfterTick()` | Every object has handled a tick |
| `AfterEvent()` | An event that goes to the clients has been handled |
| `IsPublicEvent()` | An event was raised: whether it goes to the clients |
| `Reset()` | A reset, after the random source was reseeded |
| `RoomState()` | An update or a step result is built. It goes out as `roomState` |
| `Stats()` | A step result or `/api/rooms/{id}/stats` is built. It goes out as `playerStats` |
| `ViewArea()` | An update is built: which part of the map a player gets updates of (see [views](websocket.md#websocket-protocol)) |
| `EpisodeOver()` | An update of a training room is built |

`ParseAction()` and `ReleaseInput()` are called without a lock, and so read nothing that changes.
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

## The archery's rules

- **Players**: `NewPlayer()` spawns a player (see [spawn locations](rooms.md#gameroom)), puts
  it on a team in a room with teams (`smallerTeam()`), and applies the room's respawn options.
- **Actions**: `key` (`W`, `A`, `S`, `D` or `SPACE`, in any case), `click` and `direction`. Only
  players take them.
- **After a tick**: the stomps (see [Stomps after a tick](rooms.md#event-system)).
- **Statistics** (`PlayerStats`): kills and deaths from `player_died`, the rest from the player's
  [action counts](training-step.md#training-step-api). A player that left keeps its kills and deaths
  there, with its action counts at 0. One that spectates has none.
- **Room state** (`RoomState`): `{"totalKills": 3}`, the deaths of the room since its last reset by
  whatever cause.
- **Episode end**: `totalKills` has reached the room's `MaxKills`.
- **Reset** (`Reset()`): removes everything that is not a player, spawns the players in the order they
  joined, and clears the statistics.
