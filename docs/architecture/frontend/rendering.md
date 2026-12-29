# Rendering: sprites, blocks and render order

> **Covers**: Sprites, blocks and the backdrop, the render loop and the render
> order.
>
> **Code**: in `frontend/public/`: [`Sprites.js`](../../../frontend/public/Sprites.js),
> [`BlockLayer.js`](../../../frontend/public/BlockLayer.js),
> [`MapPreview.js`](../../../frontend/public/MapPreview.js),
> [`RoomThemes.js`](../../../frontend/public/RoomThemes.js)
> and [`frontend/scripts/`](../../../frontend/scripts/)
>
> **Related**: [Game engine and state](engine.md), [Game objects](objects.md), [Effects, kill
> feed and sounds](effects.md), [Maps](../backend/maps.md)

## Sprites ([Sprites.js](../../../frontend/public/Sprites.js))

The art is PNG sheets in `frontend/public/sprites/`: `tiles.png`, `quest.png`, and a backdrop per room theme.
They are at one image pixel per **art pixel**, with every
pixel fully opaque or fully transparent. An art pixel is drawn as 2×2 canvas pixels in game
coordinates (`ART_SCALE`), without smoothing. `FRAMES` names each sprite's rectangle in its sheet. A
backdrop has no frames: it is drawn whole. `scripts/generate-room-art.js` writes `tiles.png` and the
backdrops, and `scripts/generate-quest-art.js` writes `quest.png`, so a change made to those files by hand is
lost on its next run. A unit test checks that every sheet has its file, and that every frame is used.

The shared `sprites` instance:

| Method | Purpose |
|--------|---------|
| `load()` | Starts loading the sheets, once, from `Game.initGame()` or the first `whenLoaded()`. A sheet that fails logs one error |
| `whenLoaded()` | Resolves once a sheet loads, never if it fails. Starts loading; used by the lobby's map preview |
| `isLoaded()` | Whether the named sheets can be drawn |
| `draw()` | Draws a frame, optionally mirrored or tinted |
| `tintedFrame()` | A frame multiplied by a colour, cached per frame and colour |
| `reset()` | Drops the tinted frames, from `GameStateManager.reset()` |

**Plain-shape fallback.** The game never waits for art. Until a sheet loads, or if it fails,
whatever needs it draws a plain shape: a circle for an actor and a bolt, a bar for an item, a ring with ticks for
the reticle, a flat green polygon for a block, a plain colour for the backdrop.

`nginx.conf` serves `.png` with `Cache-Control: no-cache`, so browsers check for a new sheet on each
load and new code does not draw an old sheet.

## Blocks and backdrop ([BlockLayer.js](../../../frontend/public/BlockLayer.js))

`BlockLayer` draws the backdrop and every block of the world once to an offscreen canvas, which `render()` copies
to the screen each frame. It redraws only when the blocks' points, the world's size or the theme
change, or the tile sheet or the theme's backdrop loads, so the periodic full update does not redraw
it.

**Theme.** `ROOM_THEMES` in [RoomThemes.js](../../../frontend/public/RoomThemes.js) lists the themes
a room can be drawn with, for now `vale`. Each map of the server names one, which
arrives as `mapTheme` in `RejoinGameResponse` and in every full update, and goes to `setTheme()`.
`handleGameStateUpdate()` ignores the `mapTheme` of a full update older than the last full one it
applied, like its blocks (see [Order of updates](protocol.md#order-of-updates)). A name this client
does not know, or none, gives `DEFAULT_THEME`. `GameStateManager.reset()` forgets the theme. Until
it is known the backdrop is `BACKDROP_COLOR`, and until its sheet loads the theme's own
`backdropColor`, which also fills the edges that a shake uncovers.

**Backdrop.** The ground, 400×300 art pixels, which is 800×600 px (`GROUND_WIDTH_PX`, `GROUND_HEIGHT_PX`).
`drawBackdrop()` repeats it over the world at its own size. Its colours are pale, since names and the reticle
are dark: `generate-room-art.js` fails on one that is too dark.

**Tiles.** Each 20 px cell of a block is a 10×10 art pixel tile from the theme's row of `tiles.png`,
whose columns are `TILES` in Sprites.js. The server merges cells into rectangles, so one wall
can be several blocks: `tileCells()` looks at the cells of all of them. A cell with no block below it is the
front of a rock, with a shadow at its foot, and the others are its top. Some free cells above blocks
get a plant. Plants and shadows are only for show, and the choice of a tile depends on nothing but the cell's position, so every player
sees the same ones. `gridCells()` returns null for a block that is not a rectangle on the grid, and it gets a
flat fill instead.

**Map preview.** `drawMapPreview()` in [MapPreview.js](../../../frontend/public/MapPreview.js) draws
the layout of `GET /api/maps` in the lobby: `B` as blocks, with the same tiles as
in the arena, and any other character as open space.

## Rendering

### Render Loop

Once per display frame via `requestAnimationFrame` ([GameModule.js](../../../frontend/public/GameModule.js)):

```javascript
animate(timestamp) {
    if (!this.isRunning) return;
    const padChanges = this.updatePad();
    this.updateAim(timestamp);
    // isPadAttack: whether the pad pressed X or LB in this frame
    this.sendDirection(timestamp, { immediately: isPadAttack });
    if (padChanges) this.sendPadChanges(padChanges);
    this.updateCanvasScale();
    this.updateCursor();
    this.gameStateManager.render(this.ctx, timestamp);
    this.animationFrame = requestAnimationFrame(this.animate);
}
```

### Render Order ([GameStateManager.js](../../../frontend/public/GameStateManager.js))

Steps 1 to 3 are the world, which the camera moves (see [Camera](engine.md#camera-camerajs)) and a kill
can shake, and hold still as one picture (see [Kill
effects](effects.md#kill-effects-killeffectsjs)).

1. Copy the cached backdrop and block layer, which covers the whole world
2. Render all game objects, by `layer`, then the name and key of the item that the player can
   pick up
3. Render the animations
4. Draw the player's HUD - bottom-left
5. Draw spectator list - top-left
6. Draw training info overlay, then the kill feed below it - top-right
7. Draw the reticle at the pointer, over everything else
