# Rendering: sprites, blocks and render order

> **Covers**: Sprites, the ground and the walls, the render loop and the render
> order.
>
> **Code**: in `frontend/public/`: [`Sprites.js`](../../../frontend/public/Sprites.js),
> [`BlockLayer.js`](../../../frontend/public/BlockLayer.js),
> [`Walls.js`](../../../frontend/public/Walls.js),
> [`RoomThemes.js`](../../../frontend/public/RoomThemes.js)
> and [`frontend/scripts/`](../../../frontend/scripts/)
>
> **Related**: [Game engine and state](engine.md), [Game objects](objects.md), [Effects, kill
> feed and sounds](effects.md), [Maps](../backend/maps.md)

## Sprites ([Sprites.js](../../../frontend/public/Sprites.js))

The art is PNG sheets in `frontend/public/sprites/`: `tiles.png`, `quest.png`, a backdrop per room theme, and in `actors/` a sheet for each layer of a hero.
An **art pixel** is one image pixel and one canvas pixel in game coordinates, everywhere. It is fully opaque or fully
transparent, and drawn without smoothing. `FRAMES` names each sprite's rectangle in its sheet. A
backdrop has no frames: it is drawn whole. `scripts/generate-room-art.js` writes `tiles.png` and the
backdrops, and `scripts/generate-quest-art.js` writes `quest.png`, with the enemies and NPCs from `scripts/figures.js`, so a change made to those files by hand is
lost on its next run. A unit test checks that every sheet has its file, and that every frame is used.

**Actor sheets.** A hero is drawn in [poses](figures.md), by layers: its body, and what it holds or wears. `scripts/generate-actor-art.js` writes
their sheets, and [ActorFrames.js](../../../frontend/public/ActorFrames.js) with the place of each frame and its offset from the feet
(`ACTOR_FRAMES`, by layer, part and clip), which `drawLayer()` reads. They are not in `FRAMES`.

**Player colours.** What has the colour of its player is grey in the lower half of the sheet of the body. `colouredSheet()` multiplies that half by the colour and
puts the upper one over it, once for the whole sheet and each colour.

**Directions.** An enemy is drawn in five directions of the screen (`ACTOR_POSES`: `Down`, `DownSide`, `Side`, `UpSide`,
`Up`), each in two frames of a step, such as `skeletonDownSide1`. The three to the left are the ones to the right, mirrored, so it shows
eight (see [how an actor turns](objects.md#individual-game-objects)). `figures.js` has each figure as a small solid model of balls and limbs, which the script looks at from
each direction, in moonlight from the upper left: so a change to the model changes all of its pictures alike. An NPC has one picture, by its look (`maren`).

**Brightness.** The brightness of a colour is `0.299 r + 0.587 g + 0.114 b`, from 0 to 255. Everything in play has to stand out from the
dark ground (see [Backdrop](#ground-blocklayerjs)): of each frame of an actor, NPC, weapon, shield, bolt, guard, item and burning
fire at least a quarter of the opaque pixels are 130 or more, for a hero in every colour of a player. A dark outline separates it
from what is lighter. The colours of players are 110 or more (`PLAYER_COLOR_LIGHTNESS_PCT`), and the texts in the world and the reticle
180 or more, inside of an outline of 60 or less. Unit tests check all of these.

The shared `sprites` instance:

| Method | Purpose |
|--------|---------|
| `load()` | Starts loading the sheets, once, from `Game.initGame()`. A sheet that fails logs one error |
| `isLoaded()` | Whether the named sheets can be drawn |
| `draw()` | Draws a frame, optionally mirrored, or all in one colour (`fill`) |
| `filledFrame()` | A frame filled with a colour, cached per frame and colour |
| `drawLayer()` | Draws a frame of a layer of a hero at its place on the ground |
| `colouredSheet()` | The sheet of a body in the colour of a player, cached per colour |
| `reset()` | Drops what was coloured, from `GameStateManager.reset()` |

**Plain-shape fallback.** The game never waits for art. Until a sheet loads, or if it fails,
whatever needs it draws a plain shape: a circle for an actor and a bolt, a bar for an item, a ring with ticks for
the reticle, blocks in three plain colours for the walls, a plain colour for the ground. A hero needs the quest sheet and that of its body. If only the sheet of its weapon is missing, it is drawn without that.

`nginx.conf` serves `.png` with `Cache-Control: no-cache`, so browsers check for a new sheet on each
load and new code does not draw an old sheet.

## Ground ([BlockLayer.js](../../../frontend/public/BlockLayer.js))

`BlockLayer` draws the ground of the whole world, a diamond as the [projection](engine.md#camera-camerajs) shows it, and the
shadows of the walls once to an offscreen canvas, which `render()` copies to the screen each frame. It redraws only when the
blocks' points, the world's size or the theme change, or the theme's backdrop loads, so the periodic full update does not redraw it.

**Theme.** `ROOM_THEMES` in [RoomThemes.js](../../../frontend/public/RoomThemes.js) lists the themes
a room can be drawn with, for now `vale` and `crypt`. Each map of the server names one, which
arrives as `mapTheme` in `RejoinGameResponse` and in every full update, and goes to `setTheme()`.
`handleGameStateUpdate()` ignores the `mapTheme` of a full update older than the last full one it
applied, like its blocks (see [Order of updates](protocol.md#order-of-updates)). A name this client
does not know, or none, gives `DEFAULT_THEME`. `GameStateManager.reset()` forgets the theme. Until
it is known the backdrop is `BACKDROP_COLOR`, and until its sheet loads the theme's own
`backdropColor`.

**Backdrop.** The picture of the ground, a diamond of 560×280 pixels, is a square of 20×20 cells of the world (`GROUND_CELLS`).
`drawBackdrop()` repeats it over the world. The ground is dark, so that actors, which
are light, and what glows stand out from it: no colour of it is brighter than 90, where a quarter of each actor is 130 or
more (see [Brightness](#sprites-spritesjs)). `generate-room-art.js` fails on a brighter one, and a unit test
checks the pictures, `backdropColor` and `BACKDROP_COLOR`.

**Shadows** lie to the east of the blocks, `WALL_SHADOW_PX` (10) wide.

## Walls ([Walls.js](../../../frontend/public/Walls.js))

Each block stands up as a wall, `WALL_HEIGHT_PX` (56) high on the screen. `Walls.setBlocks()` cuts the blocks into their 20 px cells, and
each cell is drawn by itself (`WallCell`), in order with the objects. The server merges cells into rectangles, so one wall can be
several blocks: a cell looks for its neighbours in all of them.

- **Tiles.** A cell is a top and the two sides that face the viewer, left (south) and right (east), from the theme's row of `tiles.png`,
  whose columns are `TILES` in Sprites.js. A side against another cell is left out. The choice of a tile depends on nothing but the
  cell's position, so every player sees the same ones.
- **Off the grid.** `gridCells()` returns null for a block that is not a rectangle on the grid. It is drawn as one plain shape of the
  same height (`PlainWall`), as all cells are until the tiles load.
- **See-through.** `update()` gets the `bodyBox()` of each object. A cell in front of one, which covers a part of it, gets see-through down to
  `WALL_FADED_ALPHA` (0.35) in `WALL_FADE_SEC` (0.15 s), with the cells up to `WALL_FADE_CELLS` (2) beside it. It gets solid again as fast
  once it covers nothing. This goes for every hero, enemy, item, fire, passage, lever and bolt that the page holds, so
  walls hide none of them.
- **In view.** `update()` returns only the cells that the view shows, and only those are drawn.

## Rendering

### Render Loop

Once per display frame via `requestAnimationFrame` ([GameModule.js](../../../frontend/public/GameModule.js)):

```javascript
animate(timestamp) {
    if (!this.isRunning) return;
    this.updateCanvasScale();
    const padChanges = this.updatePad();
    this.updateAim(timestamp);
    // isPadAttack: whether the pad pressed X in this frame
    this.sendDirection(timestamp, { immediately: isPadAttack });
    if (padChanges) this.sendPadChanges(padChanges);
    this.updateCursor();
    this.gameStateManager.render(this.ctx, timestamp, this.seenMs());
    this.animationFrame = requestAnimationFrame(this.animate);
}
```

### Render Order ([GameStateManager.js](../../../frontend/public/GameStateManager.js))

Steps 1 to 3 are the world, which the camera moves (see [Camera](engine.md#camera-camerajs)) and a kill
can shake, and hold still as one picture (see [Kill
effects](effects.md#kill-effects-killeffectsjs)).

1. Fill the canvas with the dark colour of what is past the edges of the map, and copy the cached ground
2. Render all game objects and walls, in the three parts of [an object](objects.md#gameobject-classes-game_objects): what lies flat on the
   ground, such as the shadows of actors, bolts and items (`renderGround()`); then what stands or flies, objects, bolts and cells of walls
   together, by `x + y` of their places, so that what is nearer to the viewer covers what is behind it (`render()`); then what is over
   everything, such as names and health bars
   (`renderOver()`). After that come the name and key of the item that the player can pick up, and
   those of the [NPC](talk-window.md#the-prompt) that it can talk to, and the key at the [fire](travel-window.md#the-prompt) from which it can travel
3. Render the animations
4. Draw the player's HUD, with the bar of its active skills beside it - bottom-left, and the health of a boss that fights - in the middle of the lower edge,
   above the height of that bar. All of it is above the [goal](effects.md#the-main-quest-storyjs), which is drawn first. Then the last words of a boss or a new goal
5. Draw training info overlay, then the kill feed below it - top-right
6. Draw the reticle at the pointer

Steps 4 and 5, and the names and prompts of step 2, are at the overlay scale (see [Camera](engine.md#camera-camerajs)):
`drawAtScale()` in GameObject.js draws at a place of the world in pixels of the overlay. The
[overlay of the page](react-app.md#overlay-and-menu), of HTML, lies over all of it.
