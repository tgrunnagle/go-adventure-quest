# Maps

> **Covers**: How maps are defined and loaded, and who reads them.
>
> **Code**: [`backend/pkg/server/game_maps/map.go`](../../../backend/pkg/server/game_maps/map.go),
> [`backend/pkg/server/game_maps/map_maker.go`](../../../backend/pkg/server/game_maps/map_maker.go),
> [`backend/pkg/server/game_maps/map_metadata.go`](../../../backend/pkg/server/game_maps/map_metadata.go),
> [`backend/pkg/server/game_maps/meta/`](../../../backend/pkg/server/game_maps/meta/),
> [`frontend/public/RoomThemes.js`](../../../frontend/public/RoomThemes.js)
>
> **Related**: [Blocks](blocks.md),
> [Matches: rounds, phases and lava](matches.md), [Actions, data models and
> observation](../bot/actions-and-observation.md), [Rendering: sprites, blocks and render
> order](../frontend/rendering.md)

## Maps

| Item | Location |
|------|----------|
| `Map` interface | [game_maps/map.go](../../../backend/pkg/server/game_maps/map.go) |
| `CreateMap()` factory | [game_maps/map_maker.go](../../../backend/pkg/server/game_maps/map_maker.go) |
| Map metadata parsing | [game_maps/map_metadata.go](../../../backend/pkg/server/game_maps/map_metadata.go) |
| Map definition files | [game_maps/meta/](../../../backend/pkg/server/game_maps/meta/) |

Maps are defined as JSON metadata + ASCII layout files. The metadata (`MapMetadata` in
[map_metadata.go](../../../backend/pkg/server/game_maps/map_metadata.go)) has:
- `map_name`: the name players see.
- `theme`: the art the client draws the map with (see below).
- `layout_file`: the layout file, next to the JSON file in `meta/`.
- `view_size`: the canvas in cells of 20 px, `x` by `y`.
- `spawn_indices`: the spawn locations, as cells of the layout.
- `origin_index`: the cell of the layout at the canvas's top left corner. It must be (0, 0), as in
  every shipped map: `CreateMapFromFile` subtracts it from the spawn locations and `ViewLayout()`
  starts at it, but places the blocks from row 0 and column 0, so any other origin would put the
  spawns and the map preview out of line with the blocks.

Layout format: 'B' = block, '.' or any other character = empty. `GET /api/maps` sends each map's
layout with `B` and `.`.

A shipped layout is exactly the view's size, and each cell on an edge of it is like the one on the
opposite edge: both `B`, or both not. A test checks both (`TestShippedLayouts_OppositeEdgesMatch`).
Whatever leaves the room at one edge comes back at the other, and a block on an edge is [solid up to
the wrap line](blocks.md#block), so a block on one edge only would block wraps there and leave a
ledge out of sight. A layout larger than the view would put blocks out of sight in the wrap area.

Six maps are shipped, with blocks only. Bots train on all of them: a run's [room
settings](../bot/gym.md#stepped-vector-environment-gymstepped_envpy) spread its rooms over the maps
it names, with sudden death in its stepped rooms. A test checks that a player falling straight down
from each spawn location of every map lands on a block
(`TestCreateMapFromFile_ShippedMaps_FallFromSpawnLandsOnBlock`).

Every map has the same canvas size, 40×30 cells (800×600 px), which a test checks
(`TestGetAllMapsMetadata_ShippedMaps_OneCanvasSize`): a room with [map rotation](matches.md#matches)
plays them all, and its players and arrows wrap to one canvas, that of the map the room was created
with.

The `theme` of the metadata names the art the game client draws the map with, a key of `ROOM_THEMES`
in [RoomThemes.js](../../../frontend/public/RoomThemes.js) (see
[frontend/rendering.md](../frontend/rendering.md#blocks-and-backdrop-blocklayerjs)). It changes
nothing in the game. The client draws a theme it does not know as its default one, so a test on each
side checks that every map names a known theme.

`CreateMapFromFile` merges `B` cells into rectangles with a greedy row-major scan (extend right,
then down) and creates one block per rectangle, in scan order. Rectangles match bot2's `MapEncoder`,
which reads each block as its bounding box.
