# Maps

> **Covers**: How maps are defined and loaded, and who reads them.
>
> **Code**: [`backend/pkg/engine/game_maps/map.go`](../../../backend/pkg/engine/game_maps/map.go),
> [`backend/pkg/engine/game_maps/catalog.go`](../../../backend/pkg/engine/game_maps/catalog.go),
> [`backend/pkg/engine/game_maps/map_maker.go`](../../../backend/pkg/engine/game_maps/map_maker.go),
> [`backend/pkg/engine/game_maps/map_metadata.go`](../../../backend/pkg/engine/game_maps/map_metadata.go),
> [`backend/pkg/quest/maps/`](../../../backend/pkg/quest/maps/),
> [`frontend/public/RoomThemes.js`](../../../frontend/public/RoomThemes.js)
>
> **Related**: [Zones and passages](zones.md), [Blocks](blocks.md), [Data models](../bot/data-models.md), [Rendering: sprites, blocks and render
> order](../frontend/rendering.md)

## Maps

| Item | Location |
|------|----------|
| `Map` interface | [game_maps/map.go](../../../backend/pkg/engine/game_maps/map.go) |
| `Catalog`: loads and lists the maps of a game | [game_maps/catalog.go](../../../backend/pkg/engine/game_maps/catalog.go) |
| Layout parser, block merging | [game_maps/map_maker.go](../../../backend/pkg/engine/game_maps/map_maker.go) |
| Map metadata parsing | [game_maps/map_metadata.go](../../../backend/pkg/engine/game_maps/map_metadata.go) |
| The game's maps (`Game.Maps()`) | [quest/quest.go](../../../backend/pkg/quest/quest.go) |
| Map definition files | [quest/maps/](../../../backend/pkg/quest/maps/) |

Maps are defined as JSON metadata + ASCII layout files, which are embedded in the binary. A map's
type is the name of its JSON file without the extension. The metadata (`MapMetadata` in
[map_metadata.go](../../../backend/pkg/engine/game_maps/map_metadata.go)) has:
- `map_name`: the name players see.
- `order`: the place of the map in the list of `GET /api/maps`: a smaller one comes
  first, and maps with the same one go by their type. A world for which no map was chosen begins on the first (`Catalog.First()`).
- `theme`: the art the client draws the map with (see below).
- `layout_file`: the layout file, next to the JSON file.
- `view_size`: the size of the map in cells of 20 px, `x` by `y` (`Map.GetSize()`).
- `screen_size`: for a map larger than one screen, how much a client may show at once, in cells (`Map.GetCanvasSize()`, sent
  as the canvas size). Without it that is the size of the map. A client mostly shows less ([the
  view](../frontend/engine.md#camera-camerajs)), and it does not decide what a player is sent ([what a player sees](quest.md#what-a-player-sees)).
- `spawn_indices`: the spawn locations, as cells of the layout.
- `origin_index`: the cell of the layout at the canvas's top left corner. It must be (0, 0), as in
  every shipped map: `buildMap` subtracts it from the spawn locations and `ViewLayout()`
  starts at it, but places the blocks from row 0 and column 0, so any other origin would put the
  spawns and the layout of `GET /api/maps` out of line with the blocks.
- `passages`: the ways to other maps (see below).
- `id_prefix`: what goes into the IDs of the items, checkpoints and enemies of the map (see below).

Layout format: 'B' = block, '.' or any other character = empty. A game can give other characters a
meaning and read their cells with `Map.GetMarks()`. `GET /api/maps` sends each map's
layout with `B` and `.`.

### Passages

An entry of `passages` has the `id` of the [passage](zones.md#passages) on this map, the `cell` of its middle, where it leads
(`to`, with the `map` and the `passage` there), and `arrival`, the cell where who comes from there stands. The Vale has:

```json
{"id": "moor", "cell": {"x": 2, "y": 13}, "to": {"map": "moor", "passage": "vale"}, "arrival": {"x": 5, "y": 13}}
```

`Catalog.Load()` refuses a map with a passage to a map or passage that does not exist.

### IDs that worlds keep

Items, checkpoints and enemies have the ID of their cell, such as `item-16-13`, and on a map with an `id_prefix` that too, such as
`item-moor-61-39`, so that no two zones of a world share one. Saved worlds have these IDs. So on a map that has been
released, **never move or remove a cell of an item or a checkpoint, and never change the `id_prefix`**: worlds that have the item or a hero with that checkpoint could
not be opened any more. New ones may be added, but a world that has the zone already does not get a new item.

### The maps of the quest

The [quest](quest.md) ships four maps, all drawn with the theme `vale`. Players come to two of them, which are the zones of a world; the other two are for training and tests.
- `vale`, of 100×75 cells (2000×1500 px) with a screen of 40×30 cells: 15 enemies, five checkpoints, a
  longsword and a bow in the camp at the start, and one more of each farther out. One archer stands alone
  south of the camp. A hero that leaves the camp by its south gate and runs straight east, between two
  skeletons that cannot catch it, comes to a shieldbearer that it can fight alone. The camp also has a gate in the west, with
  the passage to the Moor right behind it, where no enemy sees a hero that comes from the start.
- `moor`, of 120×90 cells (2400×1800 px) with a screen of 40×30 cells, in the west of the Vale: 18 enemies (5 skeletons, 4 archers,
  3 brutes and 2 each of shieldbearers, marauders and hunters), three checkpoints, a longsword and a bow. The passage to the Vale is at its east edge, between two walls, where no enemy sees
  who arrives. A way around the whole edge of the map is out of sight of every enemy.
- `arena`, of 40×30 cells (800×600 px), so one screen: some cover, a longsword and a bow beside the start,
  and a skeleton, an archer and a brute, all of which see the start.
- `ruins`, of 40×30 cells: a skeleton and two marauders, each in a corner of its own between walls of 200 px
  or more with open ground around both ends, and a hunter at the top, right of the middle, beside a marauder.
  A wall below the two hides each from a hero that comes to the other one. No enemy sees the start, and a hero
  can meet each of them alone. The wall beside the start has a foot, in whose corner a hero is out of sight.
  The map has no items and no checkpoints.

Their order in the list is `vale`, `arena`, `ruins`, `moor`. A room keeps the map it was created with. Their layouts
also have `C`, a checkpoint, and the homes of enemies: `E` for a skeleton, `A` for an archer,
`R` for a brute, `M` for a marauder, `H` for a hunter and `S` for a shieldbearer, the `cell` of each kind in `kinds.json`.
[Items](items.md) lie at `L`, a longsword, and `W`, a bow, the `cell` of each weapon in `items.json`.
`TestShippedMaps` checks that each map is closed, that everybody in it stands on free ground, and that a hero
can walk to every item. `TestShippedMaps_Zones` checks each world of several zones: every map is larger than the screen in both
directions, each passage leads back, both ends can be walked to, no enemy sees an arrival, and no ID is there twice.

The `theme` of the metadata names the art the game client draws the map with, a key of `ROOM_THEMES`
in [RoomThemes.js](../../../frontend/public/RoomThemes.js) (see
[frontend/rendering.md](../frontend/rendering.md#blocks-and-backdrop-blocklayerjs)). It changes
nothing in the game. The client draws a theme it does not know as its default one, so a test on each
side checks that every map names a known theme.

`buildMap` merges `B` cells into rectangles with a greedy row-major scan (extend right,
then down) and creates one block per rectangle, in scan order.
