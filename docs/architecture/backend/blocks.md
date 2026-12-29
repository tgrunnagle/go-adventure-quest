# Blocks

> **Covers**: What a block is, and its state.
>
> **Code**:
> [`backend/pkg/engine/game_objects/block_game_object.go`](../../../backend/pkg/engine/game_objects/block_game_object.go),
> [`backend/pkg/engine/constants/constants.go`](../../../backend/pkg/engine/constants/constants.go)
>
> **Related**: [Maps](maps.md), [Physics](physics.md)

## Block

| Item | Location |
|------|----------|
| `BlockGameObject` | [block_game_object.go](../../../backend/pkg/engine/game_objects/block_game_object.go) |

Static geometry from the map layout: each block is one axis-aligned rectangle merged from adjacent
`B` cells, given as four corner points (top-left, top-right, bottom-right, bottom-left). Grid-based:
20px = 1 meter. Blocks never change. The ID of a block names the cell of its top-left corner
(`block-12-3` is column 12, row 3, `blockID()`), so it is the same each time the map is loaded.

A block is solid where it is drawn, and its state has its corners (`pts`). A map is closed by blocks on
its edges, and nothing goes beyond them: `TestShippedMaps` checks that every map of the quest is.
