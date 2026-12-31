# Physics

> **Covers**: Units, shapes and collision detection, how actors move among walls, and the sim clock.
>
> **Code**:
> [`backend/pkg/engine/constants/constants.go`](../../../backend/pkg/engine/constants/constants.go),
> [`backend/pkg/engine/geo/shape.go`](../../../backend/pkg/engine/geo/shape.go),
> [`backend/pkg/engine/movement/slide.go`](../../../backend/pkg/engine/movement/slide.go),
> [`backend/pkg/engine/grid/grid.go`](../../../backend/pkg/engine/grid/grid.go),
> [`backend/pkg/engine/game_objects/clock.go`](../../../backend/pkg/engine/game_objects/clock.go),
> [`backend/pkg/engine/simclock/simclock.go`](../../../backend/pkg/engine/simclock/simclock.go)
>
> **Related**: [The quest](quest.md), [Blocks](blocks.md), [Maps](maps.md), [Training step API
> and training mode](training-step.md)

## Physics System

The world is seen from above. Nothing falls, and nothing leaves the map: every map is closed by blocks
at its edges.

### Constants

| Constant | Location |
|----------|----------|
| `PxPerMeter` (20), `BlockSizeUnitPixels` (20, the size of a map cell) | [engine/constants](../../../backend/pkg/engine/constants/constants.go) |
| The state keys any object may have (`State...`), such as `StateID` | [engine/constants](../../../backend/pkg/engine/constants/constants.go) |
| Speeds, radii, reaches and times of each kind of actor | [quest/kinds.json](../../../backend/pkg/quest/kinds.json) (see [Actors](quest.md#actors)) |
| Weapons of heroes | [quest/items.json](../../../backend/pkg/quest/items.json) (see [Items](items.md#weapons-and-attack-sets)) |
| State keys and distances of the quest, such as how far an enemy sees | [quest/constants.go](../../../backend/pkg/quest/constants.go) |

The size of a room is that of its map (see [Maps](maps.md#maps)). Positions are in pixels, speeds in
pixels per second.

### Collision Detection

Shapes are in [geo/shape.go](../../../backend/pkg/engine/geo/shape.go): circle, line and polygon. Each
can be checked against each other (`CollidesWith()`). An actor is a circle and a block a polygon.

### Movement seen from above

The quest moves its actors with `Solids`
([movement/slide.go](../../../backend/pkg/engine/movement/slide.go)). `Slide()` moves a circle in
steps of at most half its radius and pushes it out of what it runs into, away from the nearest point
of the solid, so what is left of the move goes along the wall. `Blocks()` tells whether a solid is
between two points. `Add()` and `Remove()` change the solids, as a [gate](zones.md#gates) that opens or closes does.
The solids are found through a uniform grid, `Grid`
([grid/grid.go](../../../backend/pkg/engine/grid/grid.go)): it files each item under the square cells
its box covers, and `Near()` looks at the cells around a place only, so a large map costs no more than
a small one. It returns items in the order they were added, which keeps seeded rooms repeatable.

`slide()` in [Movement.js](../../../frontend/public/Movement.js) is the client's copy of `Slide()`, for its [prediction](../frontend/prediction.md). Change both
together: they share a file of test cases.

A tick of any length moves an actor through no wall, since `Slide()` goes in short steps.

### Sim clock

What moves does so by its speed times the time since the tick before. That time comes from the room's
**sim clock**, never from `time.Now` directly:

- **Sim clock**: the per-room source of "now" for the simulation
  ([`Clock`](../../../backend/pkg/engine/game_objects/clock.go), `Now() time.Time`). The game reads it
  through `Room.Clock()`, for movement, the parts of an attack, the time of a return to life, how long an
  enemy remembers a hero, and the duration of a training episode. Room bookkeeping that is not
  simulation (activity tracking, spectator throttling, room age, response timestamps) uses real time.
- **Wall-clock room**: a room whose sim clock follows real time
  ([`simclock.WallClock`](../../../backend/pkg/engine/simclock/simclock.go)): every room but the
  [stepped rooms](training-step.md#stepped-rooms). The clock reads the server's wall clock once,
  when the room is made, and then adds the monotonic time that has passed. So setting the server's
  wall clock back or forward, as a time sync does, changes no attack or movement, and
  leaves the sim clock apart from the wall clock by that much for the rest of the room's life.
  Compare sim times only with each other.
- **Manual clock**: a sim clock that only moves when it is told to advance by a duration
  ([`simclock.ManualClock`](../../../backend/pkg/engine/simclock/simclock.go), `Advance(d)`). It
  starts at the Unix epoch, so its `UnixMilli()` is milliseconds of sim time since the room was built.
