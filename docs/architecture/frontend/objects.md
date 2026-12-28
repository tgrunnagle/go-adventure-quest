# Game objects

> **Covers**: The game object classes, each object, and the dash and commitment.
>
> **Code**: [`frontend/public/game_objects/`](../../../frontend/public/game_objects/)
>
> **Related**: [Game engine and state](engine.md), [Effects, replay, kill feed, match score and
> sounds](effects.md), [Game objects of the server](../backend/game-objects.md)

## GameObject Classes ([game_objects/](../../../frontend/public/game_objects/))

Base class hierarchy with dual state management:

```
GameObject                        # Server/client state separation
├── TileGameObject                # Cell of a map, drawn by GameStateManager over the blocks
│   ├── JumpPadGameObject         # Jump pad, which opens when it throws somebody
│   └── SpikesGameObject          # Spikes
├── CrumbleGameObject             # Crumbling platform, drawn by GameStateManager over the blocks
└── GameObjectWithPosition        # Drawn position and direction
    ├── PlayerGameObject          # Archer + name + arrow icons + shot indicator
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

## Individual Game Objects

| Class | File | Purpose |
|-------|------|---------|
| **PlayerGameObject** | [PlayerGameObject.js](../../../frontend/public/game_objects/PlayerGameObject.js) | Renders as an archer (`drawArcher()`, see [Player sprite](rendering.md#player-sprite-playerposejs)) tinted by `getPlayerColor()`, which turns the player ID into a hue at a fixed saturation and lightness, or in a match with teams gives every player of a team the hue of its team (`sideColor()`, `TEAM_HUES`: orange for team 1, blue for team 2), or with most of that colour gone while it is committed (see Dash and commitment below). Around and above it: the shot and catch cues (see [Shot cues](effects.md#shot-cues-playergameobjectjs) and [Catch cues and flash](effects.md#catch-cues-and-flash-playergameobjectjs)), the name, and an icon per arrow. Only the current player gets a marker above its name and a short dotted line from the bow at the exact aim. The leader of a match wears a crown above that (see [Match score](effects.md#match-score-matchscorejs)). Death animation with blinking where the player died, for 3 s or until the player lives again: `setServerState()` ignores the velocity of a dead player, which a full update reports as falling. |
| **ArrowGameObject** | [ArrowGameObject.js](../../../frontend/public/game_objects/ArrowGameObject.js) | Renders as a sprite with its tail at the position and its tip 20 px ahead, like the server's hitbox, turned to the last `dir` the server sent. A landed arrow's state has no `dir`, so it keeps that angle, and one first seen landed points straight down (`flightDir`, set in the constructor and kept by `setServerState()`). One seen landing **quivers**: `quiverAngle()` turns it by up to `ARROW_QUIVER_MAX_RAD` (8 degrees) around its tip, settling within `ARROW_QUIVER_TIME_SEC` (0.25 s). A state with `d` (destroyed) true is not drawn. Destroy animation shows an expanding 'X' for `ARROW_DESTROY_ANIMATION_TIME`. |
| **JumpPadGameObject**, **SpikesGameObject** | [TileGameObject.js](../../../frontend/public/game_objects/TileGameObject.js) | A jump pad and spikes, cells of a map (see [Blocks and backdrop](rendering.md#blocks-and-backdrop-blocklayerjs)). Keep the base class's empty `render()`: `drawTile()` draws them. |
| **CrumbleGameObject** | [CrumbleGameObject.js](../../../frontend/public/game_objects/CrumbleGameObject.js) | A crumbling platform (see [Blocks and backdrop](rendering.md#blocks-and-backdrop-blocklayerjs)). Keeps the base class's empty `render()`: `GameStateManager.drawWorld()` calls `drawCrumble()`, which draws its cells with cracks (unless its theme leaves them out), shaking until `goesMs`, or only its outline while it is gone. `changeSounds()` plays `crumble` as it goes. |
| **BlockGameObject** | [BlockGameObject.js](../../../frontend/public/game_objects/BlockGameObject.js) | Static polygon from a points array. Keeps the base class's empty `render()`: `BlockLayer` tiles it, or calls `drawFlat()` for a flat green fill. No animations. |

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
