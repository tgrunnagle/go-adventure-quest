# The quest: the top-down co-op game

> **Covers**: The rules of the quest: heroes and enemies, walking, attacks, death and checkpoints,
> bolts, the scripted and the controlled enemies, what a player gets updates of, state keys and events.
>
> **Code**: [`backend/pkg/quest/`](../../../backend/pkg/quest/)
>
> **Related**: [The seam between the engine and the game](ruleset.md), [Physics](physics.md),
> [Items](items.md), [Maps](maps.md), [WebSocket protocol](websocket.md), [Control of enemies in live games](enemy-control.md), [Game objects of the
> client](../frontend/objects.md), [Training step API](training-step.md)

## Overview

Heroes, seen from above, explore a map and fight its enemies together. A room plays the quest when it is
created on one of its [maps](maps.md#maps): `vale`, larger than the screen, with 7 skeletons, 4 archers
and 4 brutes, or `arena`, one screen with one enemy of each kind. `main.go` adds the game beside the
archery with `server.WithGame()`. The Bot Service adds no bot players to it (`BotPlayers()` is false), but
can [control its enemies](enemy-control.md).
What a hero fights with, and picks up on the map, is in [Items of the quest](items.md).

| File | Has |
|------|-----|
| [quest.go](../../../backend/pkg/quest/quest.go) | The `Game`, its maps, the actions (`ParseAction()`) |
| [kinds.json](../../../backend/pkg/quest/kinds.json) | The numbers of the hero and of each kind of enemy, with the attack of an enemy |
| [kinds.go](../../../backend/pkg/quest/kinds.go) | `Kind`, `Attack`, the attack mechanics; reads and checks the numbers |
| [constants.go](../../../backend/pkg/quest/constants.go) | State keys, events, how far an enemy sees |
| [actor.go](../../../backend/pkg/quest/actor.go) | `Actor`: a hero or an enemy, its inputs and its attack; `Checkpoint` |
| [bolt.go](../../../backend/pkg/quest/bolt.go) | `Bolt`: what a shot sends |
| [weapons.go, item.go, items.json](items.md) | The weapons of heroes, with their attacks, and the items |
| [brain.go](../../../backend/pkg/quest/brain.go) | The script of an enemy, and when it follows inputs instead |
| [rules.go](../../../backend/pkg/quest/rules.go) | The `Ruleset`: the tick, blows, death, reset, the area a player sees |

## The tick

An actor by itself only notes its inputs. `rules.AfterTick()` moves the world on, by the
time on the room's sim clock since the tick before:

1. The dead whose time has come return to life.
2. Every other actor chooses where it goes (a hero by its held keys, an enemy by its script or
   its [inputs](#controlled-enemies)), takes its attack further and walks, or charges. A hero that
   does not attack does what it wants with an [item](items.md#actions) before its next attack begins.
3. The bolts fly.
4. The blows that are due fall, all at once, so two actors can kill each other.
5. Those without health die, and the kills are counted.
6. Each actor and item whose state changed and each bolt goes into the update.

Actors are looked up in a [grid](physics.md) of 100 px cells, so the cost of a tick grows with the
number of enemies and not with its square: about 1 µs per enemy.

## Actors

A `Kind` has the numbers that all actors of a kind share. They are in `kinds.json`, which is embedded in
the binary:

| | Hero | Skeleton | Archer | Brute |
|---|---|---|---|---|
| Faction | `heroes` | `monsters` | `monsters` | `monsters` |
| Cell in a layout | | `E` | `A` | `R` |
| Health | 100 | 150 | 75 | 300 |
| Radius | 14 px | 14 px | 14 px | 22 px |
| Speed | 170 px/s | 95 px/s | 110 px/s | 70 px/s |
| [Mechanic](#attack-mechanics) | by its [weapon](items.md#weapons-and-attack-sets) | sweep | shot | charge |
| Damage | by its weapon | 20 | 15 | 35 |
| Wind-up, recovery | by its weapon | 450 ms, 650 ms | 600 ms, 900 ms | 800 ms, 1200 ms |
| Dead for | 3 s | 45 s | 45 s | 45 s |

`parseKinds()` refuses a kind that lacks a number its mechanic needs or has one of another mechanic, that
attacks from further away than its bolt or charge goes, or that has an unknown mechanic or a cell that
means something else. It refuses an attack for the hero, whose attack is that of its weapon. The error
names the kind. **A new kind of enemy** with one of the
mechanics needs an entry there, its cell in a layout and a [look in the
client](../frontend/objects.md#individual-game-objects), but no rule.

- **Walking.** W, A, S and D go in eight directions at the same speed, also diagonally. Of two
  opposite keys the one pressed last counts. There is no gravity and the map does not wrap.
  `movement.Solids.Slide()` stops an actor at a wall and lets it slide along. Heroes walk through
  everybody; enemies push each other apart.
- **Attack.** Space attacks where the hero looks, a left click where it points. The blow falls after
  the wind-up, in the direction that the actor had when the wind-up began. The actor stands still and
  cannot turn from the wind-up to the end of the recovery, so a blow can be dodged; only a charge moves
  it in between. A press during an attack counts for 250 ms (`attackBuffer`).
- **Death.** Everyone who harmed an enemy since it came to life has killed it, and gets the kill. An
  enemy returns to its home, a hero to its checkpoint, both with full health.
- **Checkpoints.** A hero that comes within 36 px of a checkpoint returns there from then on. Until it
  has touched one it returns to the start of the map. Several heroes at one place stand around it.
- **Spectating.** Who switches from spectating to playing starts dead, so that nobody gets out of a
  fight by switching twice.

## Attack mechanics

The `Mechanic` of an attack is how its blow reaches others. None harms the attacker's own faction.

- **Sweep** (`sweep()`): hits everyone in its arc and reach that no wall hides, at once. The skeleton
  reaches 28 px from its edge, and a hero with a sword 34 px.
- **Shot** (`loose()`): sends a bolt from the middle of the attacker.
- **Charge** (`charge()`, `trample()`): the attacker moves straight on, for the brute at 450 px/s for
  500 ms, so 225 px. It goes through everybody, is not pushed aside, does not slide along walls, and
  hits everyone in its way once. The first wall ends it, and the recovery begins.

**Bolt.** A `Bolt` is an object of the room. The archer's has a radius of 5 px and flies at 320 px/s for
400 px, and that of a [bow](items.md#weapons-and-attack-sets) at 420 px/s for 360 px. It hits the first actor of the other faction that it touches and ends there, at a wall or at its
range (`fly()`). It passes through its own faction and the dead. It keeps the attack that it was shot
with, whether its shooter changes its weapon, dies or leaves, and a shooter that is still in the room gets
the hit and the kill. Its ID is `bolt-<n>`, counted from the last reset.

What a charge or a bolt touches at its start but moves away from is not in its way (`touchesAt()`).

## The scripted enemies

`think()` runs each tick for an enemy that does not follow inputs (see [Controlled
enemies](#controlled-enemies)). In an attack it only notes whether the enemy still sees its target.
Otherwise:

- It picks the nearest living hero within 260 px (`SightPx`) that no wall hides, and that is within
  520 px of its own home (`LeashPx`). One that has no target and is hit turns on who did it,
  and goes to where the blow or the bolt came from, if whoever did it lives and is still in the room.
- It walks to the hero and attacks when that can hit (`canHit()`): a skeleton when the hero is 12 px
  inside its reach, an archer from 220 px and a brute from 200 px (`startPx`). An archer and a brute
  also need a free way to the hero (`isWayFree()`): an archer one that is 4% wider than its bolt
  (`boltRoom`), so that the bolt does not catch on a corner, and a brute one as wide as itself. A brute
  aims at the place nearest the hero where it has room to stand, so that it also reaches a hero beside
  a wall (`aimPoint()`).
- An archer nearer than 140 px (`keepAwayPx`) to a hero that it can hit backs away. With a wall behind
  it, or a corner that would be in the way of its bolt from there, it shoots from where it is
  (`backAway()`).
- If a wall hides the hero, it goes to where it last saw it and gives up there.
- Without a hero it goes home. It does not heal.

It walks in a straight line and slides along walls: there is no path finding, so a wall between it and
its way home can hold it.

## Controlled enemies

An enemy can get the inputs of a hero (`Controls()`): W, A, S and D to walk, a direction to turn, space for
the attack of its kind. In training they come from the `actions` of a [training step](training-step.md). In
a live game they come from the room's [enemy controller](enemy-control.md), which the Bot Service connects,
unless the game was created with `scriptedEnemies`. A player cannot send any: what it sends goes to its own
hero, and the bot action API knows only players.

An input makes an enemy a **controlled enemy** (`takeControl()`). It follows its inputs while it is
**engaged**, which means that it has a target, and its script otherwise (`decide()`). So whoever controls
it only fights, and cannot lead it away from its place. Inputs that come in while it is not engaged count
once it is, but for a press of the attack, which is dropped.

- **Target.** The rules choose it as for the script. A controlled enemy loses it when it dies, leaves,
  is farther than 520 px (`LeashPx`) from the enemy's home, or has been unseen for 3 s (`forgetAfter`);
  one without control gives up where it last saw it.
- **Attack.** It has the full wind-up and recovery, in which the enemy neither walks nor turns, as for a
  hero.
- **End of control.** 500 ms (`controlFor`) of sim time after its last input the enemy lets go of its keys
  and follows its script. An attack that it has begun runs to its end first. A reset ends the control too.

An enemy that gets no input plays the same with and without a controlled one beside it.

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
| `kind` | Enemies only: `skeleton`, `archer` or `brute` |
| `eng` | Enemies only: whether it is [engaged](#controlled-enemies) |
| `ctl` | Enemies only: whether outside inputs move it now, so it is controlled and engaged |
| `sw` | The part of its attack: `windup`, `strike` (only in a charge), `recovery`, or empty |
| `kills` | Heroes only: the enemies it has helped to kill since the reset |
| `cp` | Heroes only: the ID of its checkpoint, empty for the start |
| `wpn`, `eq` | Heroes only: its weapon, and the ID of the item that it is ([items](items.md#items)) |

A `bolt` has `id`, `x`, `y`, `dx`, `dy`, `dir`, `rad` and the `fac` of its shooter. A `checkpoint` has `id`,
`x` and `y`, and an `item` has [its own keys](items.md#items). IDs of checkpoints, enemies and items name
their cell on the map, such as `enemy-30-9`.

| Event | Data |
|-------|------|
| `actor_hit` | `objectID`, `attackerID`, `damage`, `x`, `y` |
| `actor_died` | `objectID`, `killerIDs` (everyone who harmed it in this life, first one first), `x`, `y` |

A bolt comes and goes with the engine's `object_created` and `object_destroyed`.

The room's state is `{"totalKills": n}`, the enemies that have died, and a training room's `maxKills`
counts them. The statistics of a hero or an enemy are `kills` (of the other side, everyone who harmed
the dead one gets it), `deaths` and `damage`. A step result has those of all, and
`/api/rooms/{id}/stats` those of the players.
