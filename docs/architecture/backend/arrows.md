# Arrows

> **Covers**: The arrow: shooting it, flight, landing, picking up, catching, lifetime, the states it
> goes through, and its state keys.
>
> **Code**: [`backend/pkg/server/game_objects/arrow_game_object.go`](../../../backend/pkg/server/game_objects/arrow_game_object.go),
> [`backend/pkg/server/constants/constants.go`](../../../backend/pkg/server/constants/constants.go)
>
> **Related**: [Game objects: the player](game-objects.md), [Physics](physics.md), [Actions,
> data models and observation](../bot/actions-and-observation.md) (the bots read `own`)

## Arrow

| Item | Location |
|------|----------|
| `ArrowGameObject` | [arrow_game_object.go](../../../backend/pkg/server/game_objects/arrow_game_object.go) |
| Arrow constants | [constants.go](../../../backend/pkg/server/constants/constants.go) |

**States:**
- Flying: Line-segment collision, affected by arrow gravity (20 m/s²). Each tick's move is checked
  against the blocks in steps of at most the arrow's length, so a long tick cannot carry it through
  a wall, and the arrow lands at the first step that touches one. A tick that moves the arrow
  further than its length also hits another player anywhere along that move, even if the arrow has
  landed by the end of it, so a late tick cannot carry it past one
- Grounded (`ag=true`): Circle collision (10px radius), lies still and can be picked up
- Destroyed (`d=true`): used up, too far outside the room (see Wrap below), or lay too long (see Lifetime
  below).
  Removed from the game on its own next tick at the latest

**Wrap:** an arrow wraps at the room's edges like a player, at the wrap line 2 m
(`RoomWrapDistancePx`) beyond the map's canvas. It is destroyed as too far outside the room only
when one tick carries it more than 100 px (`ArrowDestroyDistancePx`) past the 800x800 px bound
(`RoomSizePixelsX`, `RoomSizePixelsY`, `isPastDestroyDistance`) before it wraps. On the left, right
and top of the 800x600 px canvas of every shipped map that is 60 px past the wrap line, and at the
bottom 300 px below the canvas (260 px past the wrap line). Only a long tick does that: at the
40 m/s cap, one of more than 75 ms (325 ms at the bottom).

**One use:** a player that picks up an arrow, catches it or is hit by it marks it destroyed at once,
and a destroyed arrow touches nobody. So one arrow gives one pickup, one catch or one hit, also
while it is still in the room.

**Launch speed:** the speed an arrow has when it is fired. It grows evenly with the charge time,
from 15 m/s (300 px/s, `ArrowMinLaunchSpeedMetersPerSec`) for a shot released at the press time to
40 m/s (800 px/s, `ArrowMaxLaunchSpeedMetersPerSec`) at full charge, 0.8 s after the press. An
arrow's velocity cap equals the fastest launch, so it never turns a shot off its aim; it only limits
how fast an arrow falls. A shot aimed at the shooter's own position has no direction, so its arrow
starts at rest. For the over-charge and the break, see [Player](game-objects.md#player).

**Lifetime:** a landed arrow that nobody takes vanishes 15 s of sim time after it landed
(`ArrowLandedLifetimeSec`), with an `object_destroyed` event.

**Dropped arrow:** a player killed with arrows left drops one where it died. It is grounded and at
rest from the start.

**State keys** (`ArrowGameObject.GetState()`): `id`, `objectType` (`arrow`), `x`, `y` (the tail),
`dx`, `dy`, `llut` (the time of its last position update), `dir` (only while it flies with a
velocity, worked out at the time of the read), `ag` (grounded), `d` (destroyed), `dAtX` and `dAtY`
(where it was used up or went too far outside the room), `own`.
- **`own`**: the player ID of the shooter. A dropped arrow has the player that dropped it. Every
  arrow the server makes has one. Clients and bots tell from it whose arrow it is: the game client
  plays the arrow's sounds as that player's (`soundPlayerId()`), and bot2 reads it as
  `ArrowState.owner_id` and, together with the players' `team`, marks an arrow that can hurt the bot
  as an enemy's (`is_enemy_arrow()`, see [Actions, data models and
  observation](../bot/actions-and-observation.md)). A change to `own` breaks both.
