# Game objects

> **Covers**: The game object classes, each object, and the dash and commitment.
>
> **Code**: [`frontend/public/game_objects/`](../../../frontend/public/game_objects/)
>
> **Related**: [Game engine and state](engine.md), [Effects, kill feed and
> sounds](effects.md), [Game objects of the server](../backend/game-objects.md)

## GameObject Classes ([game_objects/](../../../frontend/public/game_objects/))

Base class hierarchy with dual state management:

```
GameObject                        # Server/client state separation
└── GameObjectWithPosition        # Drawn position and direction
    ├── PlayerGameObject          # Archer + name + arrow icons + shot indicator
    ├── HeroGameObject, EnemyGameObject  # Actors of the quest: figure, weapon, health bar
    ├── CheckpointGameObject      # A fire of the quest
    ├── BoltGameObject            # What archers and heroes with a bow shoot
    ├── ItemGameObject            # A weapon of the quest on the ground
    ├── ArrowGameObject           # Grounded/flying arrow
    └── BlockGameObject           # Static polygon, drawn by BlockLayer
```

**State management pattern** ([GameObject.js](../../../frontend/public/game_objects/GameObject.js)):
- `serverState` - Authoritative state from server
- `clientState` - Local predictions and UI state (initialized via `defaultClientState()`)
- `getStatePreferClient()` - Returns client state if set, else server state
- `setServerState()` - Updates server state, and the time it arrived
- `setClientState()` - Updates client state
- `changeSounds()`, `soundPlayerId()` - The sounds of a change of server state, and the player who
  causes them (see [Sounds](effects.md#sounds-soundsjs))
- `takeTimedSounds()` - The sounds that became due by a time and that no message says, each once
- `describe()` - The name and colour the kill feed shows for the object, null unless it is a player
  or an actor
- `layer` - What is drawn over what: objects of a lower layer first
- `isFollowed`, `drawHud()` - Whether a spectator's camera follows the object, and what its own player
  sees of it over the world
- `isBlock` - Whether `BlockLayer` draws the object, with the room

**Drawn position** (`interpPosition()` in [GameObject.js](../../../frontend/public/game_objects/GameObject.js)):
- Each server update snaps the drawn position to the server's
- Until the next update, the position is extrapolated by `dx`,`dy` from when the update arrived
- Returns `{predictedX, predictedY}` for rendering

**Drawn direction** (`interpDirection()` in [GameObject.js](../../../frontend/public/game_objects/GameObject.js)):
- Current player uses client-side direction (immediate mouse and controller response)
- Other players take the server's `dir` at once, which `wrapAngle()` (Aim.js) wraps into [-π, π]
  in constant time, since the server accepts any finite direction
- An update without a `dir` keeps the last direction
- Arrow sprites do not use it: they point along the exact `dir` last received

## Renderers ([registry.js](../../../frontend/public/game_objects/registry.js))

`RENDERERS` maps each `objectType` the server sends to the class that holds and draws it.
`GameStateManager` looks classes up in it, or in the map its constructor gets, and otherwise uses
only what `GameObject` defines. So a new type of object needs a class and an entry in `RENDERERS`. An
object of a type that is not in it is logged and skipped.

`player_died` also calls `onDiedAnimation()`, on an object whose `describe()` is not null.

## Individual Game Objects

| Class | File | Purpose |
|-------|------|---------|
| **PlayerGameObject** | [PlayerGameObject.js](../../../frontend/public/game_objects/PlayerGameObject.js) | Renders as an archer (`drawArcher()`, see [Player sprite](rendering.md#player-sprite-playerposejs)) tinted by `getPlayerColor()`, which turns the player ID into a hue at a fixed saturation and lightness, or with most of that colour gone while it is committed (see Dash and commitment below). Around and above it: the shot and catch cues (see [Shot cues](effects.md#shot-cues-playergameobjectjs) and [Catch cues and flash](effects.md#catch-cues-and-flash-playergameobjectjs)), the name, and an icon per arrow. Only the current player gets a marker above its name and a short dotted line from the bow at the exact aim. Death animation with blinking where the player died, for 3 s or until the player lives again: `setServerState()` ignores the velocity of a dead player, which a full update reports as falling. |
| **HeroGameObject**, **EnemyGameObject** | [ActorGameObject.js](../../../frontend/public/game_objects/ActorGameObject.js) | An actor of [the quest](../backend/quest.md), seen from above: a figure that looks to one of four sides (`facingOf()`) and walks in two frames, with its weapon and a health bar. The weapon of a hero is the one of its `wpn` (see Weapons of heroes below). A sword, a club or an axe goes back in the wind-up (`sw`) and crosses the arc once the blow falls (`weaponAngle()` in Weapons.js). It flashes when it is hit, and a dead one is not drawn. While it attacks it is drawn in the server's direction, also the player's own. A hero is tinted by its player's colour and has its name above; `drawHud()` shows its player its health, its kills, the name of its weapon and "You died" at the bottom left. The kinds of enemies are below. |
| **BoltGameObject** | [BoltGameObject.js](../../../frontend/public/game_objects/BoltGameObject.js) | A bolt, over every actor, turned to its `dir` with its tip at the front of the circle that hits. A plain circle until the quest sheet loads. |
| **ItemGameObject** | [ItemGameObject.js](../../../frontend/public/game_objects/ItemGameObject.js) | An [item](../backend/items.md) on the ground, over its shadow. One that a hero holds (`own`) is not drawn. `GameStateManager` calls `drawPrompt()` of the one that the player would pick up (`itemInReach()` in Inventory.js), which writes its name and the key below it: E, or Y while the player aims with a controller. |
| **CheckpointGameObject** | [CheckpointGameObject.js](../../../frontend/public/game_objects/CheckpointGameObject.js) | A fire. It burns for the player whose hero comes back there (`cp`), and is out for others. |
| **ArrowGameObject** | [ArrowGameObject.js](../../../frontend/public/game_objects/ArrowGameObject.js) | Renders as a sprite with its tail at the position and its tip 20 px ahead, like the server's hitbox, turned to the last `dir` the server sent. A landed arrow's state has no `dir`, so it keeps that angle, and one first seen landed points straight down (`flightDir`, set in the constructor and kept by `setServerState()`). One seen landing **quivers**: `quiverAngle()` turns it by up to `ARROW_QUIVER_MAX_RAD` (8 degrees) around its tip, settling within `ARROW_QUIVER_TIME_SEC` (0.25 s). A state with `d` (destroyed) true is not drawn. Destroy animation shows an expanding 'X' for `ARROW_DESTROY_ANIMATION_TIME`. |
| **BlockGameObject** | [BlockGameObject.js](../../../frontend/public/game_objects/BlockGameObject.js) | Static polygon from a points array. Keeps the base class's empty `render()`: `BlockLayer` tiles it, or calls `drawFlat()` for a flat green fill. No animations. |

**Kinds of enemies.** `ENEMY_LOOKS` in ActorGameObject.js has the look of each `kind` that the server
sends: its sprite, colour, weapon and the sound of its blow. An unknown kind looks like a skeleton. Each
shows its wind-up from the first moment:

| Kind | Weapon | In the wind-up |
|------|--------|----------------|
| `skeleton` | Bone club | Raises the club to one side |
| `archer` | Bow | Points the bow where it will shoot and draws it, fully after `ACTOR_BOW_DRAW_SEC` (0.3 s) |
| `brute` | Maul | Lowers its head (`bruteLow`) and holds the maul back, and stays so in the charge (`sw` is `strike`) |
| `marauder` | Axe | Raises the axe to one side |
| `hunter` | Bow of its own, violet as its hood | As the archer. Its bolts look like the archer's |

**Weapons of heroes.** `WEAPONS` in [Weapons.js](../../../frontend/public/Weapons.js) has what the client
knows of each weapon by its ID: the name, damage and attack set that the page shows, its sprite on the
ground, its frame and angle in the hands in each part of an attack, and the sound of its attack. A unit test
compares the first three with the server's `items.json`. An unknown weapon looks like a sword and is called
by its ID. A hero's bow is fully drawn after `HERO_BOW_DRAW_SEC` (0.12 s), since its wind-up is shorter than
the archer's.

A new kind of enemy needs an entry in `ENEMY_LOOKS`, a row in `generate-quest-art.js` and its frames in `Sprites.js`.

## Dash and commitment ([PlayerGameObject.js](../../../frontend/public/game_objects/PlayerGameObject.js))

The server decides both (see [backend/game-objects.md](../backend/game-objects.md#player)); every
client draws them for every player from its state.

- **Dash trail.** While `dsh` is true, `recordDashTrail()` keeps the figure just drawn (legs, head
  and torso, without the bow) at most every `DASH_TRAIL_INTERVAL_MS` (40), the last
  `DASH_TRAIL_COPIES` (3) of them. `drawDashTrail()` draws them under the player, each fading out
  over `DASH_TRAIL_FADE_MS` (200) from when it was kept, so the trail is gone 0.2 s after the dash.
  Copies stand only where the player was drawn, so a move across the room's wrap line leaves none in
  between. A death clears them.
- **Faded tint.** A player is committed while `jc` is at least `PLAYER_MAX_AIR_MOVES` (2), the
  server's `PlayerMaxJumps` (`isCommitted()`): it cannot steer until it lands, kicks off a wall or
  loops through the room. Meanwhile `getBodyColor()` tints it in its own hue at
  `PLAYER_COMMITTED_SATURATION_PCT`, one more tinted frame per player in the sprite cache. Its name,
  arrow icons and shot and catch cues do not change. A committed player cannot dash, so the
  `dashReady` sound waits until it can move again (see [Sounds](effects.md#sounds-soundsjs)).

Until the sprites load, the plain circle has the same tint and no trail.
