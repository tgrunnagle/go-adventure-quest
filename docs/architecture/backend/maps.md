# Maps

> **Covers**: How maps are defined and loaded, and who reads them.
>
> **Code**: [`backend/pkg/engine/game_maps/map.go`](../../../backend/pkg/engine/game_maps/map.go),
> [`backend/pkg/engine/game_maps/catalog.go`](../../../backend/pkg/engine/game_maps/catalog.go),
> [`backend/pkg/engine/game_maps/map_maker.go`](../../../backend/pkg/engine/game_maps/map_maker.go),
> [`backend/pkg/engine/game_maps/map_metadata.go`](../../../backend/pkg/engine/game_maps/map_metadata.go),
> [`backend/pkg/game/maps/`](../../../backend/pkg/game/maps/),
> [`backend/pkg/quest/maps/`](../../../backend/pkg/quest/maps/),
> [`frontend/public/RoomThemes.js`](../../../frontend/public/RoomThemes.js)
>
> **Related**: [Blocks](blocks.md), [Actions, data models and
> observation](../bot/actions-and-observation.md), [Rendering: sprites, blocks and render
> order](../frontend/rendering.md)

## Maps

| Item | Location |
|------|----------|
| `Map` interface | [game_maps/map.go](../../../backend/pkg/engine/game_maps/map.go) |
| `Catalog`: loads and lists the maps of a game | [game_maps/catalog.go](../../../backend/pkg/engine/game_maps/catalog.go) |
| Layout parser, block merging | [game_maps/map_maker.go](../../../backend/pkg/engine/game_maps/map_maker.go) |
| Map metadata parsing | [game_maps/map_metadata.go](../../../backend/pkg/engine/game_maps/map_metadata.go) |
| The game's maps, `game.Maps` | [game/maps.go](../../../backend/pkg/game/maps.go) |
| Map definition files | [game/maps/](../../../backend/pkg/game/maps/), [quest/maps/](../../../backend/pkg/quest/maps/) |

Maps are defined as JSON metadata + ASCII layout files, which are embedded in the binary. A map's
type is the name of its JSON file without the extension. The metadata (`MapMetadata` in
[map_metadata.go](../../../backend/pkg/engine/game_maps/map_metadata.go)) has:
- `map_name`: the name players see.
- `theme`: the art the client draws the map with (see below).
- `layout_file`: the layout file, next to the JSON file.
- `view_size`: the size of the map in cells of 20 px, `x` by `y` (`Map.GetSize()`).
- `screen_size`: for a map larger than the screen, the part a client shows at once, in cells
  (`Map.GetCanvasSize()`, sent as the canvas size). Without it a client shows the whole map.
- `spawn_indices`: the spawn locations, as cells of the layout.
- `origin_index`: the cell of the layout at the canvas's top left corner. It must be (0, 0), as in
  every shipped map: `buildMap` subtracts it from the spawn locations and `ViewLayout()`
  starts at it, but places the blocks from row 0 and column 0, so any other origin would put the
  spawns and the map preview out of line with the blocks.

Layout format: 'B' = block, '.' or any other character = empty. A game can give other characters a
meaning and read their cells with `Map.GetMarks()`. `GET /api/maps` sends each map's
layout with `B` and `.`.

A layout of the archery is exactly the map's size, and each cell on an edge of it is like the one on the
opposite edge: both `B`, or both not. A test checks both (`TestShippedLayouts_OppositeEdgesMatch`).
Whatever leaves the room at one edge comes back at the other, and a block on an edge is [solid up to
the wrap line](blocks.md#block), so a block on one edge only would block wraps there and leave a
ledge out of sight. A layout larger than the view would put blocks out of sight in the wrap area.

The archery ships one map, `default`, with blocks only and a canvas of 40×30 cells (800×600 px). Players
and bots play on it, and a room keeps the map it was created with. A test checks that a player
falling straight down from each spawn location of a shipped map lands on a block
(`TestShippedMaps_FallFromSpawnLandsOnBlock`). Two more maps, in
[`testdata/`](../../../backend/pkg/engine/game_maps/testdata/), have more blocks and gaps in the
roof and the floor. Only tests of the parser and of collisions use them.

The [quest](quest.md) ships three maps, all drawn with the theme `vale`:
- `vale`, of 100×75 cells (2000×1500 px) with a screen of 40×30 cells: 15 enemies, five checkpoints, a
  longsword and a bow in the camp at the start, and one more of each farther out. One archer stands alone
  south of the camp.
- `arena`, of 40×30 cells (800×600 px), so one screen: some cover, a longsword and a bow beside the start,
  and a skeleton, an archer and a brute, all of which see the start.
- `ruins`, of 40×30 cells: a skeleton and two marauders, each in a corner of its own between walls of 200 px
  or more with open ground around both ends, and a hunter at the top, right of the middle, beside a marauder.
  A wall below the two hides each from a hero that comes to the other one. No enemy sees the start, and a hero
  can meet each of them alone. The wall beside the start has a foot, in whose corner a hero is out of sight.
  The map has no items and no checkpoints.

Their layouts also have `C`, a checkpoint, and the homes of enemies: `E` for a skeleton, `A` for an archer,
`R` for a brute, `M` for a marauder and `H` for a hunter, the `cell` of each kind in `kinds.json`.
[Items](items.md) lie at `L`, a longsword, and `W`, a bow, the `cell` of each weapon in `items.json`.
`TestShippedMaps` checks that each map is closed, that everybody in it stands on free ground, and that a hero
can walk to every item.

The `theme` of the metadata names the art the game client draws the map with, a key of `ROOM_THEMES`
in [RoomThemes.js](../../../frontend/public/RoomThemes.js) (see
[frontend/rendering.md](../frontend/rendering.md#blocks-and-backdrop-blocklayerjs)). It changes
nothing in the game. The client draws a theme it does not know as its default one, so a test on each
side checks that every map names a known theme.

`buildMap` merges `B` cells into rectangles with a greedy row-major scan (extend right,
then down) and creates one block per rectangle, in scan order. Rectangles match bot2's `MapEncoder`,
which reads each block as its bounding box.
