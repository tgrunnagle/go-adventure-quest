# The enemies of the quest and their scripts

> **Covers**: How the scripted, the script-only and the controlled enemies of the quest choose what they do, and path finding.
>
> **Code**: [`brain.go`](../../../backend/pkg/quest/brain.go),
> [`raid.go`](../../../backend/pkg/quest/raid.go),
> [`stalk.go`](../../../backend/pkg/quest/stalk.go),
> [`paths.go`](../../../backend/pkg/quest/paths.go)
>
> **Related**: [The quest](quest.md), [The boss](boss.md), [Stamina, the dodge roll and the guard](defence.md), [Control of
> enemies in live games](enemy-control.md)

## The scripted enemies

`think()` runs each tick for a skeleton, an archer, a brute or a shieldbearer that does not follow inputs (see [Controlled
enemies](#controlled-enemies)). In an attack or a [stagger](defence.md#the-stagger) it only notes whether the enemy still sees its target.
Otherwise:

- It picks the nearest living hero within 260 px (`SightPx`) that no wall hides, and that is within
  520 px of its own home (`LeashPx`). One that has no target and is hit turns on who did it,
  and goes to where the blow or the bolt came from, if whoever did it lives and is still in the room.
- It walks to the hero and attacks when that can hit (`canHit()`): a skeleton or a shieldbearer when the hero is 12 px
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
- A shieldbearer waits for its [pause](defence.md#the-guard-of-an-enemy) to end before it attacks. Until then it looks at the hero that it could hit, under its
  guard.

It walks in a straight line and slides along walls, without path finding, so a wall between it and
its way home can hold it.

## Script-only enemies

No inputs control an enemy of a kind with `scriptOnly` in `kinds.json`: `Controls()` is false for it, so a
[training step](training-step.md) refuses it as an unknown actor, the [enemy controller](enemy-control.md)
cannot move it and its `ctl` is never true. The mechanic of its attack chooses its script, from `scripts` in
brain.go: `raid()` for a sweep, that of the **marauder**, and `stalk()` for a shot, that of the
[**hunter**](#the-hunter). There is none for a charge. A [boss](boss.md) has a script of its own, `confront()`, and only its ways around walls are as here.

In an attack or a [stagger](defence.md#the-stagger) both only note whether the enemy still sees its target (`watch()`). They share how it chooses and
follows one:

- **Target.** It picks a hero as [`think()`](#the-scripted-enemies) does, and turns on who hits it. For 3 s
  (`forgetAfter`) after it last saw its hero it goes to where the hero is now. It gives up a hero that it has
  not seen for longer, that is more than 520 px (`LeashPx`) from its home, that is dead or that left, and
  goes home (`keepTarget()`, `goHome()`). Both ways lead around walls.
- **No way.** If it sees a hero that no way leads to, it stands still and looks at it (`follow()`).

Death and a reset end all that it does about a hero (`pursue()`).

### The marauder

- **Attack.** From as near as a skeleton, 12 px inside its reach: 44 px from middle to middle.
- **Sides.** The marauders that are after the same hero share out the sides around it, evenly (`shareSides()`,
  anew whenever others are after it). They keep their order around the hero, and one of them the side where it
  is (`spreadOut()`). One that sees the hero goes around it at 90 px (`roundPx`) and attacks once it is within
  30° (`strikeWithinRad`) of its side. It attacks from any side when it has been within 100 px (`nearPx`) for
  3.5 s (`patience`) since its last attack, or when a wall is at its side or on the way there (`wayRound()`).
  One alone comes straight.
- **Step back.** After its attack it walks away from the hero for 700 ms (`stepBackFor`), facing it,
  which takes it out of the reach of a sword. A wall behind it ends that, and so does the end of the ground that its
  searches cover.

### The hunter

- **Aim.** At where the middle of the hero will be when the bolt meets it, if the hero walks on with the keys
  that it holds now, along the walls that it runs into (`lead()`). One that attacks or is staggered stands still, one under its guard walks slowly, and a roll is not foreseen. If a wall is
  in the way of the bolt there, the hunter aims at the hero itself. As with every attack, the wind-up settles
  the direction, so a hero that stops or turns back during it is missed.
- **Range.** If the bolt would meet the hero beyond its 400 px, the hunter does not shoot but follows the hero.
- **Firing place.** Ground from 140 px (`keepAwayPx`) to 240 px (`startPx`) from the hero, at least 60 px
  (`movePx`) from where the hunter last shot, with a free way for its bolt, 4% wider than the bolt as for an
  archer (`isFiringPlace()`). The hunter shoots as soon as it stands on one. Otherwise it goes to the one with
  the shortest way (`findPost()`), of two equally near the one that the search comes to first. It keeps that
  one while it is still a firing place, and then goes on to it until a search has found another one, unless
  the hero is more than 240 px away. Without one it goes to the hero.
- **Hurry.** When it has had a target for 2.5 s (`hurryAfter`) without a shot, counted from the end of its last
  recovery if there was one, it shoots from where it is, as soon as its bolt has a free way. So a hero cannot
  keep it running.

### Path finding

An enemy goes straight to a place when it has room to, and otherwise follows the way of its last search
(`goTo()`). A search (`findWay()`) goes over a lattice of places 10 px apart (`latticePx`), of those within
600 px (`searchPx`) of the enemy's home, or for a [boss](boss.md#the-script) of all its hall, on which it has
room to stand. It finds the shortest way, of steps to all eight neighbours, and keeps its corners. Other
enemies are not in the way: they push each other apart.

An enemy searches at most every 250 ms (`searchEvery`), and a room does at most 4 searches in a tick
(`searchesPerTick`), those of the enemies whose last one is the longest ago first (`searchWays()`). What a
search finds counts from the next tick on. A search for a firing place counts as one. It goes over the lattice
in the order of the way there until it comes to a firing place, and if there is none it has the way to the hero.

`newPaths()` tests once, as the room is made, which places are free for each radius, and only in a room with a
script-only enemy. When a [gate](zones.md#gates) opens or closes, `updatePaths()` tests again those around the gates, and the walls that a search looks at
change with it. `BenchmarkTick` measures the slowest tick with 15 marauders, with 15 hunters, and in the Crypt.

## Controlled enemies

An enemy that is not [script-only](#script-only-enemies) can get the inputs of a hero (`Controls()`): W, A, S and D to walk, a direction to turn, space for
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
  hero, and a shieldbearer its [pause and its guard](defence.md#the-guard-of-an-enemy) too.
- **Taunt.** For 6 s after a hero [taunts](progression.md#challenge) it the enemy follows its script, engaged or not, and presses of the
  attack are dropped.
- **End of control.** 500 ms (`controlFor`) of sim time after its last input the enemy lets go of its keys
  and follows its script. An attack that it has begun runs to its end first. A reset ends the control too.

An enemy that gets no input plays the same with and without a controlled one beside it.
