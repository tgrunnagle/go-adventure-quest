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
> **Related**: [Zones and passages](zones.md), [NPCs and conversations](npcs.md), [Blocks](blocks.md), [Data models](../bot/data-models.md), [Rendering: sprites, blocks and render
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
- `gates`: walls that a hero can open (see below).
- `hall`: where a boss stays (see below).
- `fires`: the names of the checkpoints (see below).
- `id_prefix`: what goes into the IDs of the items, checkpoints, enemies, gates and NPCs of the map (see below).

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

### Gates

An entry of `gates` has the `id` of the [gate](zones.md#gates) on this map, its `cells`, and either the cell of its `lever` or a `boss`, the ID of the kind whose fall on this
map opens it, such as `warden`. The Crypt has:

```json
{"id": "way-back", "cells": [{"x": 45, "y": 33}, {"x": 46, "y": 33}, {"x": 47, "y": 33}], "lever": {"x": 43, "y": 36}}
```

`Catalog.Load()` refuses a map with a gate without an ID of its own, whose cells are not open or fill no rectangle, or whose
lever is in a block or in the gate, or that has both a lever and a boss or neither (`buildGates()`). That the boss is on the map is checked by `TestShippedMaps`.

### Fires

An entry of `fires` has the `cell` of a checkpoint and its `name`, which players see when they choose where to [travel](zones.md#travel). The Vale has:

```json
{"cell": {"x": 8, "y": 8}, "name": "Lastlight"}
```

`GET /api/maps` lists them in the order of the file, each with the ID of its checkpoint (`MapMetadata.FireID()`). `TestShippedMaps` checks that every
checkpoint has exactly one name, which no other of its map has.

### The hall of a boss

`hall` is a rectangle of cells, in which a [boss](boss.md#the-hall) stays and fights (`Map.GetHall()`). The Crypt has:

```json
{"x": 1, "y": 47, "width": 54, "height": 42}
```

`Catalog.Load()` refuses a map with a hall that is empty or not all on the layout (`buildHall()`).

### IDs that worlds keep

Items, checkpoints and enemies have the ID of their cell, such as `item-16-13`, and on a map with an `id_prefix` that too, such as
`item-moor-61-39`, so that no two zones of a world share one. Saved worlds have these IDs. So on a map that has been
released, **never move or remove a cell of an item or a checkpoint, and never change the `id_prefix`**: worlds that have the item or a hero with that checkpoint could
not be opened any more. New ones may be added, a checkpoint with its [name](#fires), but a world that has the zone already does not get a new item.
The ID of a gate, such as `gate-crypt-way-back`, is saved while it is open, unless it has a boss. A gate may go: worlds that had it open leave it out.
The ID of an [NPC](npcs.md#state) has the `id_prefix` too, but its `id` in the file in place of its cell. It is not saved, so an NPC may move or go. The [facts](npcs.md#facts-and-conditions) that it notes are, so don't rename one.

### The maps of the quest

The [quest](quest.md) ships six maps, drawn with the theme `vale`, but for the Crypt and the Drowned Parish, which have their own. Players come to four of them, which are the zones of a world; the other two are for training and tests.
- `vale`, of 100×75 cells (2000×1500 px) with a screen of 40×30 cells: 15 enemies, five checkpoints, a
  longsword and a bow in the camp at the start, which is called Lastlight, and one more of each farther out. One archer stands alone
  south of the camp. A hero that leaves the camp by its south opening and runs straight east, between two
  skeletons that cannot catch it, comes to a shieldbearer that it can fight alone. The camp also has an opening in the west, with
  the passage to the Moor right behind it, where no enemy sees a hero that comes from the start. Its [people](npcs.md#the-files) stand out of sight of every enemy at
  home, but enemies can follow a hero into it. At the northern edge a pocket of blocks, open to the west, is the dead end with the wooden horse.
- `moor`, of 120×90 cells (2400×1800 px) with a screen of 40×30 cells, in the west of the Vale: 18 enemies (5 skeletons, 4 archers,
  3 brutes and 2 each of shieldbearers, marauders and hunters), three checkpoints, a longsword and a bow. The passage to the Vale is at its east edge, between two walls, where no enemy sees
  who arrives. The passage to the Crypt is at the same edge in the north. A way around the whole edge of the map, past both, is out of sight of every enemy.
  South of the start a pocket of blocks, open to the west, is the dead end with the [broken cart](npcs.md#the-files), and a smaller one at the southern edge, left of the middle, that with the rag doll.
- `crypt`, of 128×103 cells (2560×2060 px) with a screen of 40×30 cells and the theme `crypt`: rooms and halls with ways between them, and
  19 enemies (5 skeletons, 3 archers, 2 each of brutes and shieldbearers, 3 each of marauders and hunters, and the Warden). The first room has the passage to the Moor and a fire. The way
  to the second fire, deep inside, leads through four halls. A [gate](zones.md#gates) with its lever
  on the side of the second fire joins the two rooms, and makes that way less than a third as long. The longsword and the bow lie in two halls off the way, beyond the first hall.
  A shelf of blocks in the north-west corner makes the dead end with the [tin whistle](npcs.md#the-files), the worn inscription is at the western wall of the hall with the longsword, and
  Sir Aldous stands below the second fire.
  Behind the second fire is the hall of the [Warden](boss.md), of 54×42 cells with nothing else in it.
  A gate in its south wall opens as he falls, and behind that is a room with the passage to the Parish.
- `parish`, the Drowned Parish, of 120×90 cells (2400×1800 px) with a screen of 40×30 cells and the theme `parish`: squares with houses, which are blocks, joined by
  causeways three cells wide, on which a hero can hardly step out of the way of a charge. The water is only [drawn](../frontend/rendering.md#ground-blocklayerjs), and slows nobody. It has
  20 enemies (5 shieldbearers, more than any other map, 6 skeletons, 2 each of archers, hunters, marauders and brutes, and Mother Osk). The passage to the Crypt is in the north-west, in sight of the first fire.
  The second fire is in the last square before the hall of [Mother Osk](boss.md), of 50×34 cells in the south-east. Off the way between them are the square in the north-east with the longsword, that in the
  south-west with the bow, and those in the west and in the east, where brutes wait.
- `arena`, of 40×30 cells (800×600 px), so one screen: some cover, a longsword and a bow beside the start,
  and a skeleton, an archer and a brute, all of which see the start.
- `ruins`, of 40×30 cells: a skeleton and two marauders, each in a corner of its own between walls of 200 px
  or more with open ground around both ends, and a hunter at the top, right of the middle, beside a marauder.
  A wall below the two hides each from a hero that comes to the other one. No enemy sees the start, and a hero
  can meet each of them alone. The wall beside the start has a foot, in whose corner a hero is out of sight.
  The map has no items and no checkpoints.

Their order in the list is `vale`, `arena`, `ruins`, `moor`, `crypt`, `parish`. A room keeps the map it was created with. Their layouts
also have `C`, a checkpoint, and the homes of enemies: `E` for a skeleton, `A` for an archer,
`R` for a brute, `M` for a marauder, `H` for a hunter, `S` for a shieldbearer, `K` for the Warden and `O` for Mother Osk, the `cell` of each kind in `kinds.json`.
[Items](items.md) lie at `L`, a longsword, and `W`, a bow, the `cell` of each weapon in `items.json`.
`TestShippedMaps` checks that each map is closed, that everybody in it stands on free ground, and that a hero
can walk to every item, and that the Crypt and the Parish are as above (`checkCrypt()`, `checkParish()`). `TestShippedMaps_Zones` checks each world of several zones: every map is larger than the screen in both
directions, each passage leads back, both ends can be walked to, no enemy sees an arrival, and no ID is there twice.

The `theme` of the metadata names the art the game client draws the map with, a key of `ROOM_THEMES`
in [RoomThemes.js](../../../frontend/public/RoomThemes.js) (see
[frontend/rendering.md](../frontend/rendering.md#ground-blocklayerjs)). It changes
nothing in the game. The client draws a theme it does not know as its default one, so a test on each
side checks that every map names a known theme.

`buildMap` merges `B` cells into rectangles with a greedy row-major scan (extend right,
then down) and creates one block per rectangle, in scan order.
