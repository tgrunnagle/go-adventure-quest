# Blocks

> **Covers**: Blocks and edge blocks.
>
> **Code**:
> [`backend/pkg/engine/game_objects/block_game_object.go`](../../../backend/pkg/engine/game_objects/block_game_object.go),
> [`backend/pkg/engine/constants/constants.go`](../../../backend/pkg/engine/constants/constants.go)
>
> **Related**: [Maps](maps.md), [Physics](physics.md), [Game objects: the
> player](game-objects.md)

## Block

| Item | Location |
|------|----------|
| `BlockGameObject` | [block_game_object.go](../../../backend/pkg/engine/game_objects/block_game_object.go) |

Static geometry from the map layout: each block is one axis-aligned rectangle merged from adjacent
`B` cells, given as four corner points (top-left, top-right, bottom-right, bottom-left). Grid-based:
20px = 1 meter. Blocks never change. The ID of a block names the cell of its top-left corner
(`block-12-3` is column 12, row 3, `blockID()`), so it is the same each time the map is loaded.

- **Edge block**: a block that touches an edge of the canvas is drawn as its cells (`pts`), but is
  solid past each edge it touches, up to the wrap line 2 m (`RoomWrapDistancePx`) beyond it
  (`NewEdgeBlockGameObject`, built by `solidCorners`). Players and arrows can be up to there, out of
  sight, before they wrap, so a wall that ended at the edge could be got around: a player could get
  under a floor at the bottom or onto a roof at the top, and from there past a full-height side
  wall, where it would fall and wrap for ever beside it. Collisions use the solid shape
  (`GetBoundingShape`); clients and bots get `pts` only, so they draw and see the same map as
  before. A block that already reaches the wrap line, or starts past it, keeps its own shape.
