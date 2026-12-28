# The quest: the top-down co-op game

> **Covers**: The rules of the quest: heroes and enemies, walking, attacks, death and checkpoints,
> the scripted enemy, what a player gets updates of, state keys and events.
>
> **Code**: [`backend/pkg/quest/`](../../../backend/pkg/quest/)
>
> **Related**: [The seam between the engine and the game](ruleset.md), [Physics](physics.md),
> [Maps](maps.md), [WebSocket protocol](websocket.md), [Game objects of the
> client](../frontend/objects.md)

## Overview

Heroes, seen from above, explore a map larger than the screen and fight its enemies together. A room
plays the quest when it is created on one of its maps, of which there is one, `vale`. `main.go` adds
the game beside the archery with `server.WithGame()`. The Bot Service's bots cannot play it
(`BotPlayers()` is false).

| File | Has |
|------|-----|
| [quest.go](../../../backend/pkg/quest/quest.go) | The `Game`, its maps, the actions (`ParseAction()`) |
| [constants.go](../../../backend/pkg/quest/constants.go) | The kinds of actors with their numbers, state keys, events |
| [actor.go](../../../backend/pkg/quest/actor.go) | `Actor`: a hero or an enemy, its inputs and its attack; `Checkpoint` |
| [brain.go](../../../backend/pkg/quest/brain.go) | The script of an enemy |
| [rules.go](../../../backend/pkg/quest/rules.go) | The `Ruleset`: the tick, blows, death, reset, the area a player sees |

## The tick

An actor by itself only notes the inputs of its player. `rules.AfterTick()` moves the world on, by the
time on the room's sim clock since the tick before:

1. The dead whose time has come return to life.
2. Every other actor chooses where it goes (a hero by its held keys, an enemy by its script), takes
   its attack further and walks.
3. The blows that are due fall, all at once, so two actors can kill each other.
4. Those without health die, and the kills are counted.
5. Each actor whose state changed goes into the update.

Actors are looked up in a [grid](physics.md) of 100 px cells, so the cost of a tick grows with the
number of enemies and not with its square: about 1 µs per enemy.

## Actors

A `Kind` has the numbers that all actors of a kind share:

| | Hero | Skeleton (enemy) |
|---|---|---|
| Faction | `heroes` | `monsters` |
| Health | 100 | 150 |
| Speed | 170 px/s | 95 px/s |
| Damage of a blow | 25 | 20 |
| Reach from its edge | 34 px | 28 px |
| Wind-up, recovery | 140 ms, 260 ms | 450 ms, 650 ms |
| Dead for | 3 s | 45 s |

- **Walking.** W, A, S and D go in eight directions at the same speed, also diagonally. Of two
  opposite keys the one pressed last counts. There is no gravity and the map does not wrap.
  `movement.Solids.Slide()` stops an actor at a wall and lets it slide along. Heroes walk through
  everybody; enemies push each other apart.
- **Attack.** Space strikes where the hero looks, a left click where it points. The blow falls after
  the wind-up, on every actor of the other faction in its arc and reach that no wall hides. The actor
  stands still and cannot turn from the wind-up to the end of the recovery, so a blow can be dodged. A
  press during an attack counts for 250 ms (`attackBuffer`).
- **Death.** Everyone who harmed an enemy since it came to life has killed it, and gets the kill. An
  enemy returns to its home, a hero to its checkpoint, both with full health.
- **Checkpoints.** A hero that comes within 36 px of a checkpoint returns there from then on. Until it
  has touched one it returns to the start of the map. Several heroes at one place stand around it.
- **Spectating.** Who switches from spectating to playing starts dead, so that nobody gets out of a
  fight by switching twice.

## The scripted enemy

`think()` runs each tick for an enemy that is not in an attack:

- It picks the nearest living hero within 260 px (`SightPx`) that no wall hides, and that is within
  520 px of its own home (`LeashPx`). One that is struck from out of sight turns on who did it.
- It walks to the hero and strikes when it is near enough. If a wall hides the hero, it goes to where
  it last saw it and gives up there.
- Without a hero it goes home. It does not heal.

It walks in a straight line and slides along walls: there is no path finding, so a wall between it and
its way home can hold it.

## What a player sees

`ViewArea()` gives a player the part of the map that its screen shows, plus 100 px on each side. The
screen has the hero in its middle, except near an edge of the map, as the client's
[camera](../frontend/engine.md#camera-camerajs) places it. The engine sends only the objects in that
area ([WebSocket protocol](websocket.md)). Spectators get the whole map.

## State keys and events

Besides `id`, `name`, `x`, `y`, `dx`, `dy`, `dir`, `rad`, `h` (health) and `dead`, an actor (object
type `hero` or `enemy`) has:

| Key | Meaning |
|-----|---------|
| `mh` | Its full health |
| `fac` | Its faction, `heroes` or `monsters` |
| `sw` | The part of its attack: `windup`, `recovery`, or empty |
| `kills` | Heroes only: the enemies it has helped to kill since the reset |
| `cp` | Heroes only: the ID of its checkpoint, empty for the start |

A `checkpoint` has `id`, `x` and `y`. IDs of checkpoints and enemies name their cell on the map, such
as `enemy-30-9`.

| Event | Data |
|-------|------|
| `actor_hit` | `objectID`, `attackerID`, `damage`, `x`, `y` |
| `actor_died` | `objectID`, `killerIDs` (everyone who harmed it in this life, first one first), `x`, `y` |

The room's state is `{"totalKills": n}`, the enemies that have died, and a training room's `maxKills`
counts them. The statistics of a hero are `kills`, `deaths` and `damage`.
