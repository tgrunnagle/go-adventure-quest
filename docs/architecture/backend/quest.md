# The quest: the co-op game

> **Covers**: The rules of the quest: heroes and enemies, walking, attacks, death and checkpoints,
> bolts, the scripted, the controlled and the script-only enemies, path finding, what a player gets updates of, state keys and events.
>
> **Code**: [`backend/pkg/quest/`](../../../backend/pkg/quest/)
>
> **Related**: [The seam between the engine and the game](ruleset.md), [Physics](physics.md),
> [Items](items.md), [Experience, levels, attributes and skills](progression.md), [Stamina, the dodge roll and the guard](defence.md), [Maps](maps.md), [Zones and passages](zones.md), [WebSocket protocol](websocket.md), [Control of enemies in live games](enemy-control.md), [Game objects of the
> client](../frontend/objects.md), [Training step API](training-step.md)

## Overview

Heroes explore the maps of a world and fight their enemies together. They start in the `vale`, and walk
from there to the `moor` and on to the `crypt`, through [passages](zones.md#passages). All three are larger than the screen. Training and tests also use the one-screen
`arena` and `ruins`. [Maps](maps.md#the-maps-of-the-quest) says what is on them. The quest is the
game that `main.go` gives to `server.NewServer()`. It has no [bot players](bot-api.md#bot-players), but the Bot Service
can [control its enemies](enemy-control.md).

| File | Has |
|------|-----|
| [quest.go](../../../backend/pkg/quest/quest.go) | The `Game`, its maps, the actions (`ParseAction()`) |
| [kinds.json](../../../backend/pkg/quest/kinds.json) | The numbers of the hero and of each kind of enemy, with the attack of an enemy |
| [kinds.go](../../../backend/pkg/quest/kinds.go) | `Kind`, `Attack`, the attack mechanics; reads and checks the numbers |
| [constants.go](../../../backend/pkg/quest/constants.go) | State keys, events, how far an enemy sees |
| [actor.go](../../../backend/pkg/quest/actor.go) | `Actor`: a hero or an enemy, its inputs and its attack; `Checkpoint` |
| [bolt.go](../../../backend/pkg/quest/bolt.go) | `Bolt`: what a shot sends |
| [stamina.go, roll.go, guard.go, hold.go](defence.md) | Stamina, the dodge roll of heroes, the guard of heroes and shieldbearers, the stagger, and when a blow on a hero is settled |
| [moves.go](../../../backend/pkg/quest/moves.go) | What a client needs to [predict](../frontend/prediction.md) its hero: `Moves`, and the numbers of its inputs |
| [weapons.go, item.go, items.json](items.md) | The weapons of heroes, with their attacks, and the items |
| [progression.go, attributes.go, skills.go, active.go, progression.json](progression.md) | The levels, attributes and skills of heroes, and what they give |
| [brain.go](../../../backend/pkg/quest/brain.go) | The script of an enemy that is not script-only, and when it follows inputs instead |
| [raid.go](../../../backend/pkg/quest/raid.go) | The script of a [script-only enemy](#script-only-enemies) with a sweep |
| [stalk.go](#the-hunter) | The script of one with a shot, and its firing places |
| [boss.go](boss.md) | The script of the Warden, a boss, its hall, and what it leaves |
| [paths.go](../../../backend/pkg/quest/paths.go) | [Path finding](#path-finding) for script-only enemies |
| [passage.go](zones.md#passages), [gate.go](zones.md#gates) | The passages to other zones, and what a hero takes along; the gates |
| [story.go, story.json](main-quest.md) | The main quest |
| [npcs.go, npcs/](npcs.md) | The NPCs and their conversations |
| [rules.go](../../../backend/pkg/quest/rules.go) | The `Ruleset`: the tick, blows, death, reset, the area a player sees |

## The tick

An actor by itself only notes its inputs. `rules.AfterTick()` moves the world on, by the
time on the room's sim clock since the tick before:

1. The dead whose time has come return to life.
2. Every other actor chooses where it goes (a hero by its held keys, an enemy by its script or
   its [inputs](#controlled-enemies)), takes its attack or [roll](defence.md#the-roll) further and walks, or charges. A
   hero that does neither, and is not staggered, does what it wants with an [item](items.md#actions) before its next attack or roll
   begins. After its walk its [conversation](npcs.md#the-actions) begins or ends.
   Then the [gates](zones.md#gates) open to whose levers a hero has come, and the [searches](#path-finding) of this tick are done.
3. The bolts fly and the blows that are due fall, in the [order](defence.md#when-an-attack-settles) of their
   attackers. Nobody dies before all have, so two actors can kill each other. Before them settle the blows on heroes
   whose [hold](defence.md#the-hold) has passed, and after them the [heals and taunts](progression.md#challenge) that are due.
4. Those without health die, the kills are counted, and the heroes get their [experience](progression.md#who-gets-it).
5. Each actor, item and gate whose state changed and each bolt goes into the update.
6. The heroes that touch a [passage](zones.md#passages), and the dead whose time has come and whose checkpoint is in another zone, leave.

Actors are looked up in a [grid](physics.md) of 100 px cells, so the cost of a tick grows with the
number of enemies and not with its square: about 1 µs for an enemy without path finding. With 15
marauders or 15 hunters that all search for a way the slowest tick takes about 1 to 2 ms.

## Actors

A `Kind` has the numbers that all actors of a kind share. They are in `kinds.json`:

| | Hero | Skeleton | Archer | Brute | Marauder | Hunter | Shieldbearer |
|---|---|---|---|---|---|---|---|
| Faction | `heroes` | `monsters` | `monsters` | `monsters` | `monsters` | `monsters` | `monsters` |
| Cell in a layout | | `E` | `A` | `R` | `M` | `H` | `S` |
| Health | 100, and more with [Constitution](progression.md#attributes) and [Vigor](progression.md#skills) | 150 | 75 | 300 | 100 | 75 | 100 |
| Radius | 14 px | 14 px | 14 px | 22 px | 14 px | 14 px | 14 px |
| Speed | 170 px/s | 95 px/s | 110 px/s | 70 px/s | 125 px/s | 120 px/s | 80 px/s |
| [Mechanic](#attack-mechanics) | by its [weapon](items.md#weapons-and-attack-sets) | sweep | shot | charge | sweep | shot | sweep |
| Damage | by its weapon, its [attributes](progression.md#attributes) and its [skills](progression.md#skills) | 20 | 15 | 35 | 15 | 15 | 20 |
| Wind-up, recovery | by its weapon | 450 ms, 650 ms | 600 ms, 900 ms | 800 ms, 1200 ms | 400 ms, 500 ms | 600 ms, 700 ms | 500 ms, 800 ms |
| Pause between attacks | | 0 | 0 | 0 | 0 | 0 | 1500 ms |
| [Stamina, roll and guard](defence.md) | yes | no | no | no | no | no | [stamina and guard](defence.md#the-guard-of-an-enemy) |
| [Experience](progression.md#who-gets-it) | | 50 | 40 | 100 | 40 | 50 | 60 |
| Dead for | 3 s | 45 s | 45 s | 45 s | 45 s | 45 s | 45 s |
| Can be [controlled](#controlled-enemies) | | yes | yes | yes | no | no | yes |

`parseKinds()` refuses a kind that lacks a number its mechanic needs or has one of another mechanic, that
attacks from further away than its bolt or charge goes, or that has an unknown mechanic or a cell that
means something else, and an enemy with a recovery under [250 ms](defence.md#the-hold). It refuses an attack for the hero, whose attack is that of its weapon, `pauseMs` and `scriptOnly` for the hero, and `scriptOnly` for a
kind whose mechanic has no script in `scripts`. An enemy needs its `xp`, and the hero has none. The error
names the kind. The seventh kind, `warden`, is a [boss](boss.md) with two attacks, and has its numbers there. `scriptOnly` makes the enemies of a kind [script-only](#script-only-enemies). **A new kind of enemy** with one of the
mechanics needs an entry there, its cell in a layout and a [look in the
client](../frontend/objects.md#individual-game-objects), but no rule.

- **Walking.** W, A, S and D go in eight directions at the same speed, also diagonally. Of two
  opposite keys the one pressed last counts. The blocks at the edges of a map stop everybody.
  `movement.Solids.Slide()` stops an actor at a wall and lets it slide along. Heroes walk through
  everybody; enemies push each other apart.
- **Attack.** The key `SPACE` attacks where the hero looks, a left click where it points. For a hero an attack
  costs [stamina](defence.md#stamina). The blow falls after
  the wind-up, in the direction that the actor had when the wind-up began. The actor stands still and
  cannot turn from the wind-up to the end of the recovery, so a blow can be dodged; only a charge moves
  it in between. A press that cannot begin at once counts for 250 ms (`pressBuffer`).
- **Skill.** A hero has more attacks: the [active skills](progression.md#active-skills) that it has learned.
  [Challenge](progression.md#challenge) heals it and taunts enemies, and [spells](progression.md#spells) cost mana, not stamina.
- **Roll.** A hero can [roll](defence.md#the-roll) out of an attack, or through it.
- **Guard.** A hero, and a [shieldbearer](defence.md#the-guard-of-an-enemy), can [block](defence.md#the-guard) a blow for stamina, and a hero can [parry](defence.md#the-parry) it, which
  staggers the attacker.
- **Death.** Everyone who harmed an enemy since it came to life has killed it, and gets the kill. An
  enemy but a [boss](boss.md#what-it-leaves) returns to its home, a hero to its checkpoint, both with full health, stamina and mana, which for a hero follow from its [attributes](progression.md#attributes) and [skills](progression.md#skills).
- **Checkpoints.** A hero that comes within 36 px of a checkpoint returns there from then on. Until it
  has touched one it returns to the start of the map, in a world of several [zones](zones.md) to that of the first. Several heroes at one place stand around it.
- **Leaving.** A player that leaves keeps its checkpoint, its items, its [experience, its attributes and its skills](progression.md) for its account or username
  ([items](items.md#death-leaving-and-reset)). Its statistics go.

## Attack mechanics

The `Mechanic` of an attack is how its blow reaches others. None harms the attacker's own faction.

- **Sweep** (`sweep()`): hits everyone that it touches and no wall hides, at once. It covers a sector, from the middle of the
  attacker to the end of its reach, and touches whose footprint, the circle of its radius, has a point in it (`strikesFrom()`). So
  it also hits who is so near that its footprint covers the middle of the attacker, even from behind. The skeleton,
  the marauder and the shieldbearer reach 28 px from their edge, and a hero with a sword 34 px. Half an arc of at least π is all round.
- **Shot** (`loose()`): sends a bolt from the middle of the attacker, or several (`Attack.Bolts`), evenly to both sides of where it looks. Each
  settles by itself.
- **Charge** (`charge()`, `trample()`): the attacker moves straight on, for the brute at 450 px/s for
  500 ms, so 225 px. It goes through everybody, is not pushed aside, does not slide along walls, and
  hits everyone in its way once. The first wall ends it, and the recovery begins.

**Taunt** is the mechanic of [Challenge](progression.md#challenge) only, and hurts nobody.

An attack with `Attack.Stagger` [staggers](defence.md#the-stagger) whom it harms. Only a [skill](progression.md#active-skills) has it.

**Bolt.** A `Bolt` is an object of the room. That of the archer and the hunter has a radius of 5 px and flies
at 320 px/s for 400 px, and that of a [bow](items.md#weapons-and-attack-sets) at 420 px/s for 360 px. A [skill](progression.md#active-skills) has its own numbers. It hits
the first actor of the other faction that it touches and ends there, at a wall or at its range (`fly()`). At a hero it waits for the [hold](defence.md#the-hold) first. It
passes through its own faction and the dead. It keeps the attack that it was shot with, whether its shooter
changes its weapon, dies or leaves, and a shooter that is still in the room gets the hit and the kill. Its ID
is `bolt-<n>`, counted from the last reset.

**Explosion** (`explode()`). The bolt of [Fireball](progression.md#spells) (`ExplosionRadiusPx`) explodes where it ends. Each enemy whose edge is in the
radius and no wall hides gets the blow once. A [guard](defence.md#the-guard-of-an-enemy) counts towards the centre, and one without a target goes to where the shot began.

A hero in the [i-frames](defence.md#when-an-attack-settles) of its roll takes no harm from any of the three, and its [guard](defence.md#the-guard) can stop each of them.
Nor does one that has [stepped out of the way](defence.md#a-step-out-of-the-way) by the time the blow is settled, and a bolt then flies on.

What a charge or a bolt touches at its start but moves away from is not in its way (`touchesAt()`).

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

## What a player sees

`ViewArea()` gives a player the square around its hero that reaches `viewReachPx`, about 707 px, to each side, also past an
edge of the map. The page shows the map from an angle, with the hero always in the middle of at most 800×450 px of the
screen ([the camera](../frontend/engine.md#camera-camerajs)). A corner of that is up to 607 px away from the hero along x or
y, and the other 100 px (`viewMarginPx`) are a margin, so that what comes in is there before it is seen. The constants in
[constants.go](../../../backend/pkg/quest/constants.go) repeat the projection of the page. The engine sends only the objects in
that area ([WebSocket protocol](websocket.md)). A hero in the [hall of a boss](boss.md#the-hall) gets all of the hall too. Spectators of a training room get the whole map.

## State keys and events

Besides `id`, `name`, `x`, `y`, `dx`, `dy`, `dir`, `rad`, `h` (health) and `dead`, an actor (object
type `hero` or `enemy`) has:

| Key | Meaning |
|-----|---------|
| `mh` | Its full health |
| `fac` | Its faction, `heroes` or `monsters` |
| `kind` | Enemies only: `skeleton`, `archer`, `brute`, `marauder`, `hunter`, `shieldbearer` or `warden` |
| `atk` | A [boss](boss.md#the-script) only: the mechanic of the attack that it does, `sweep` or `charge`, or empty |
| `eng` | Enemies only: whether it is [engaged](#controlled-enemies) |
| `ctl` | Enemies only: whether outside inputs move it now, so it is controlled, engaged and not just [taunted](progression.md#challenge) |
| `sw` | The part of its attack: `windup`, `strike` (only in a charge), `recovery`, or empty |
| `act` | What it does besides attacks: a part of its roll, `guard`, `stagger`, or empty ([keys](defence.md#state-keys-and-event)) |
| `st`, `mst` | Heroes and shieldbearers: its stamina and its full stamina |
| `ack`, `ackMs`, `endMs`, `wait` | Heroes only: which inputs have arrived, and what the hero is in until when ([the numbers](../frontend/prediction.md#the-numbers)) |
| `kills` | Heroes only: the enemies it helped to kill since the reset |
| `lvl`, `xp`, `attrs`, `skills` | Heroes only: its level, its experience, its spent attribute points and its learned skills ([keys](progression.md#state-keys)) |
| `atk`, `cd`, `bar`, `mp`, `mmp` | Heroes only: the active skill that it uses now, when its cooldowns end, its slots and its mana now and at most ([keys](progression.md#state-keys)) |
| `talk`, `goal` | Heroes only: its [conversation](npcs.md#state) and its [goal](main-quest.md#the-goal) |
| `cp` | Heroes only: the ID of its checkpoint, empty for the start |
| `wpn`, `eq` | Heroes only: its weapon, and the ID of the item that it is ([items](items.md#items)) |

A `bolt` has `id`, `x`, `y`, `dx`, `dy`, `dir`, `rad`, the `fac` of its shooter, `atk`, its skill or empty, and `z`, only how high it is drawn. A `checkpoint` has `id`,
`x` and `y`, an `item` has [its own keys](items.md#items), an `npc` [too](npcs.md#state), a `passage` has `id`, `x`, `y` and `name`, that of the map it leads to, and a `gate` has `id`, `x`, `y`, `pts`, `lever` (`X` and `Y`, if any) and `open`. IDs of checkpoints, enemies and items name
their cell on the map, such as `enemy-30-9`, and on the Moor and in the Crypt the map too, such as `enemy-moor-96-45` ([why](maps.md#ids-that-worlds-keep)).

| Event | Data |
|-------|------|
| `actor_hit` | `objectID`, `attackerID`, `damage`, `x`, `y` |
| `actor_defended` | `objectID`, `attackerID`, `how`, `x`, `y` ([guard](defence.md#state-keys-and-event)) |
| `actor_taunted` | `objectID`, `attackerID`, `x`, `y`: an enemy by a hero ([Challenge](progression.md#challenge)) |
| `exploded` | `x`, `y`, `radius`, `attackerID`: a bolt |
| `actor_died` | `objectID`, `killerIDs` (everyone who harmed it in this life, first one first), `x`, `y` |
| `actor_spoke` | `objectID`, `text`: the [last words](main-quest.md#the-last-words) of a boss |

A bolt comes and goes with the engine's `object_created` and `object_destroyed`.

The room's state is `{"totalKills": n}`, the enemies that have died, and a training room's `maxKills`
counts them. The statistics of a hero or an enemy are `kills` (of the other side, everyone who harmed
the dead one gets it), `deaths` and `damage`. A step result has those of all, and
`/api/rooms/{id}/stats` those of the players.
