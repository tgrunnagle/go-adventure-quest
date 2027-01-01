# Experience, levels, attributes and skills of heroes

> **Covers**: The experience that a kill gives, who gets it, how it gives levels, the attributes
> and the skill trees of a hero, its active skills with their cooldowns and slots, its mana and its spells, Challenge, the actions that move its points and use its skills, the data file,
> what happens to all of it on death, leaving and reset, state keys.
>
> **Code**: [`backend/pkg/quest/progression.go`](../../../backend/pkg/quest/progression.go),
> [`backend/pkg/quest/attributes.go`](../../../backend/pkg/quest/attributes.go),
> [`backend/pkg/quest/skills.go`](../../../backend/pkg/quest/skills.go),
> [`backend/pkg/quest/active.go`](../../../backend/pkg/quest/active.go),
> [`backend/pkg/quest/challenge.go`](../../../backend/pkg/quest/challenge.go),
> [`backend/pkg/quest/mana.go`](../../../backend/pkg/quest/mana.go),
> [`backend/pkg/quest/hotbar.go`](../../../backend/pkg/quest/hotbar.go),
> [`backend/pkg/quest/rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [The quest](quest.md), [Items](items.md), [Worlds](worlds.md), [Zones](zones.md), [Game
> objects of the client](../frontend/objects.md), [Effects and sounds](../frontend/effects.md)

A hero gets **experience** for the enemies that die in its zone, and with enough of it a new **level**. A hero begins at level 1
without experience. A new level does not heal. It gives points, with which the player raises the [attributes](#attributes) of its hero and learns [skills](#skills).

| File | Has |
|------|-----|
| [progression.json](../../../backend/pkg/quest/progression.json) | `lastLevel` and `xpFactor`, from which all levels follow, `pointsPerLevel` and the `attributes` with what a point of each gives, and `skillPointsPerLevel`, the `skillTrees` with what a rank of each skill gives and needs, `mana`, and `activePerPoint` |
| [progression.go](../../../backend/pkg/quest/progression.go) | Reads and checks the file (`parseProgression()`), the level of an experience (`level()`), and `gain()` |
| [attributes.go](../../../backend/pkg/quest/attributes.go) | `Attribute`, the points of a hero, and the actions that move them (`moveAttributes()`). What moves of both kinds share: `setPoints()`, `noteMovedPoints()` |
| [skills.go](../../../backend/pkg/quest/skills.go) | `SkillTree`, `Skill`, the ranks of a hero, and the actions that move them (`moveSkills()`) |
| [active.go](../../../backend/pkg/quest/active.go) | `Active`, the numbers of one use of an [active skill](#active-skills) (`Actor.use()`), and the cooldowns |
| [challenge.go](../../../backend/pkg/quest/challenge.go) | The heal and the taunt of [Challenge](#challenge) |
| [mana.go](../../../backend/pkg/quest/mana.go) | The [mana](#mana) of a hero (`Actor.mana()`, `spendMana()`) |
| [hotbar.go](../../../backend/pkg/quest/hotbar.go) | `hotbar`, the [slots](#slots) of a hero (`fillSlots()`, `assign()`) |
| [actor.go](../../../backend/pkg/quest/actor.go) | `Actor.numbers()`: the full health, stamina and mana and the damage of an actor, how fast its mana comes back, and what it pays for a blocked blow |
| [kinds.json](../../../backend/pkg/quest/kinds.json) | `xp`: the experience that each kind of enemy gives |

## Levels

From level L to the next takes 20 × L × (L + 1) experience (`xpFactor`). The last level is 20 (`lastLevel`).

| Level | 2 | 3 | 4 | 6 | 10 | 20 |
|---|---|---|---|---|---|---|
| Begins at | 40 | 160 | 400 | 1400 | 6600 | 53200 |

A hero at the last level gets no more, so 53200 is the most that a hero can have. Only the experience is kept, and the level
follows from it. So other numbers in the file change the levels of the heroes that there are.

`parseProgression()` refuses a last level below 2, a factor or points per level that are missing or not more than 0, an attribute
that makes no sense, such as one that gives nothing or is there twice, and an entry it does not know. So it does a skill that makes no sense, or that needs an attribute value which no hero
reaches or a skill that does not come before it in the file, and an active skill whose attack or numbers make no sense (`checkActive()`). The
error names the entry. The client has a copy of all of the file in
[Progression.js](../../../frontend/public/Progression.js), which a unit test compares.

## Attributes

Each level after the first gives 3 **attribute points** (`pointsPerLevel`), so a hero has 57 at level 20. Every attribute
starts at 10 (`start`), and each point raises one by 1:

| Attribute | ID | A point gives |
|---|---|---|
| Strength | `str` | 1% more damage with weapons of the attack set `melee` |
| Dexterity | `dex` | 1% more damage with weapons of the attack set `ranged` |
| Constitution | `con` | 2 full health and 1 full stamina |
| Intelligence | `int` | 2 full [mana](#mana), and 1% more damage of each [spell](#spells) |

| Strength or Dexterity | 10 | 15 | 20 | 30 | 40 | 67 |
|---|---|---|---|---|---|---|
| Sword | 25 | 26 | 28 | 30 | 33 | 39 |
| Longsword | 35 | 37 | 39 | 42 | 46 | 55 |
| Greatsword | 50 | 53 | 55 | 60 | 65 | 79 |
| Bow | 15 | 16 | 17 | 18 | 20 | 24 |

| Constitution | 10 | 20 | 40 | 67 |
|---|---|---|---|---|
| Full health | 100 | 120 | 160 | 214 |
| Full stamina | 100 | 110 | 130 | 157 |

Damage is rounded to the nearest whole number, halves up, once all percentages of attributes and [skills](#skills) are added up. An attribute also makes the [active skills](#active-skills) of its tree better. Nothing else changes: how fast a hero walks, rolls and attacks, and what its
other moves cost.

**One function works these numbers out**: `Actor.numbers()`. The rules read them nowhere else, so whatever else makes a hero
stronger one day belongs there. `progression.improve()` adds what attributes and passive skills give. `Actor.use()` does the same for a use of an active skill.

- **A blow** does the damage from when its wind-up began (`Actor.begin()`), and a bolt that of its shot, whatever happens to the points of either kind
  meanwhile. A blow in its [hold](defence.md#the-hold) meets the health and stamina that the hero has as it is settled.
- **No free health** (`setPoints()`). More Constitution, or a rank of a skill, gives none of the health and stamina at once, nor Intelligence of the mana: 60 of 100 become 60 of 106. Less of it cuts what is
  over the new full number, also under a guard. The stamina and the mana that have come back until then count, the mana at the rate
  from before the change, also of a rank of Warmth, and what is left of the pause of stamina stays. So points moved to and fro give nothing.
- A hero that comes to life has the full numbers of its attributes and skills.

## Skills

Each level after the first also gives a **skill point** (`skillPointsPerLevel`), so a hero has 19 at level 20. Each point in a **skill** is a
**rank**, from 0 to its `lastRank`, 5. A skill is passive, so that it always counts, or [active](#active-skills), so that the player uses it.
They stand in four **skill trees**, each of which has an `attribute`: Strength for Blade, Dexterity for Bow, Constitution for Endurance and Intelligence for Fire.
The passive ones are:

| Tree | Skill | ID | A rank gives | Needs |
|---|---|---|---|---|
| Blade | Sharp Edge | `edge` | 8% more damage with weapons of the attack set `melee` | |
| Bow | True Flight | `flight` | 8% more damage with weapons of the attack set `ranged` | |
| Endurance | Vigor | `vigor` | 8% more full health | |
| Endurance | Deep Breath | `breath` | 6% more full stamina | |
| Endurance | Bulwark | `bulwark` | 6% less stamina for a [blocked](defence.md#the-guard) blow | 20 Constitution, and 1 rank of Vigor |
| Fire | Warmth | `warmth` | [Mana](#mana) comes back 15% faster | |

| Rank | 0 | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|---|
| Sword | 25 | 27 | 29 | 31 | 33 | 35 |
| Longsword | 35 | 38 | 41 | 43 | 46 | 49 |
| Greatsword | 50 | 54 | 58 | 62 | 66 | 70 |
| Bow | 15 | 16 | 17 | 19 | 20 | 21 |
| Stamina for a blow of 20, with Bulwark | 30 | 28.2 | 26.4 | 24.6 | 22.8 | 21 |

- **Damage**: the percentages of the attribute and the skill add up. With 20 Strength and rank 5 a sword does 25 × (1 + 0.10 + 0.40) = 37.5,
  so 38.
- **Health and stamina**: the percentage is of what Constitution gives, rounded to the nearest whole number, halves up:

| Constitution | Health at rank 0, 1, 5 of Vigor | Stamina at rank 0, 1, 5 of Deep Breath |
|---|---|---|
| 10 | 100, 108, 140 | 100, 106, 130 |
| 20 | 120, 130, 168 | 110, 117, 143 |
| 67 | 214, 231, 300 | 157, 166, 204 |

- **What a skill needs** (`needs`) counts for all of its ranks, and stays as long as it has one: see below.

## Active skills

An **active skill** is an attack that the player starts, in place of the one of the weapon. Bash, Whirl, Heavy Shot and Volley each work
with the weapons of one attack set, and [Challenge](#challenge) and the [spells](#spells) with any weapon:

| | Bash | Whirl | Heavy Shot | Volley |
|---|---|---|---|---|
| ID, tree | `bash`, Blade | `whirl`, Blade | `heavy`, Bow | `volley`, Bow |
| Needs | | 20 Strength, and 1 rank of Bash | | 20 Dexterity, and 1 rank of Heavy Shot |
| Works with | `melee` | `melee` | `ranged` | `ranged` |
| [Mechanic](quest.md#attack-mechanics) | Sweep, as wide and far as that of a sword | Sweep all round, 40 px from the edge | A bolt of 8 px radius, 520 px/s, for 420 px | 3 bolts 0.2 rad apart, else as those of a bow |
| Wind-up, recovery | 300 ms, 400 ms | 220 ms, 380 ms | 500 ms, 400 ms | 300 ms, 400 ms |
| Damage at rank 1, and for each further rank | 150%, 25% | 110%, 15% | 200%, 30% | 70%, 10% for each bolt |
| **Synergy**: more for each rank of another skill | | 5% for Bash | | 3% for Heavy Shot |
| Stamina | 25 | 35 | 25 | 28 |
| Cooldown | 4 s | 6 s | 4 s | 6 s |
| Besides | [Staggers](defence.md#the-stagger) whom it harms for 600 ms | | | Each bolt can hit another enemy |

- **Damage** is a percentage of that of the weapon in hand with all that attributes and passive skills give, and rounded once, halves up: at rank 1 with a
  sword and no points Bash does 25 × 1.5 = 37.5, so 38, and a bolt of Heavy Shot with a bow 30.
- **Each point on the attribute of the tree** makes the cooldown 0.5% shorter and the use 0.25% cheaper (`activePerPoint`). It
  also gives Whirl 0.5 px of reach, and the bolts of the two skills of the bow 2 px of range (`perPoint`), and to the spells 1% of damage.
- **All of it is settled as the wind-up begins** (`Actor.use()`, `Actor.begin()`): the damage, the reach, the cost and the end of the cooldown. No moved point and
  no new weapon changes it after that.
- **It is one thing at a time** with attacks, rolls and staggers, and its press [waits](defence.md#one-thing-at-a-time) for 250 ms as theirs do, also for the
  end of its cooldown or for the right weapon (`Actor.canUse()`). It can start with any stamina above 0, but a spell only with its whole mana.

**Cooldowns.** A **cooldown** runs from the start of the wind-up, for each skill by itself, and the skill can start again exactly at its end. It
goes on whatever happens: death, a stagger that ends the attack, points that are taken back and spent anew. It
goes along through a [passage](zones.md#passages). The world keeps those of a hero that leaves (`cooldownsLeft`, as an
[`engine.Keepsake`](ruleset.md)) for its next join, whichever zone that is in, so to leave and to join again does not end one. They are not saved: a world that wakes has none. A reset ends all.

### Mana

Every hero has **mana** for its [spells](#spells), and nothing else costs any. Full is 100 (`mana.max`), and 2 more for each point on Intelligence.
3% of what is full comes back each second (`percentPerSec`), all the time: in any move, under the guard, and right after a spell. Each rank of Warmth makes that 15% faster
than without it, so with 5 ranks it is 5.25%.

- As for stamina, the hero keeps what it had when that last changed, and `mana()` works out what it has now.
- A hero has all of it when it joins, comes to life, or is reset, and takes what it has along through a [passage](zones.md#passages). It is not [saved](worlds.md#what-is-saved).
- Clients get it as `mp`, rounded down, so that a hero can pay whatever costs no more than that.

### Spells

A **spell** is an active skill with `mana` in place of `stamina` (`isSpell()`). It works with any weapon, and its damage is a number of its own, which the weapon and
what makes it stronger do not change. Both are [shots](quest.md#attack-mechanics), in the tree of Fire:

| | Firebolt | Fireball |
|---|---|---|
| ID | `firebolt` | `fireball` |
| Needs | | 20 Intelligence, and 1 rank of Firebolt |
| Bolt: radius, speed, range | 6 px, 380 px/s, 380 px | 9 px, 320 px/s, 380 px |
| Wind-up, recovery | 300 ms, 300 ms | 450 ms, 400 ms |
| Damage at rank 1, and for each further rank | 30, 8 | 35, 9 |
| Synergy | | 3 for each rank of Firebolt |
| Mana | 12 | 25 |
| Cooldown | 1.5 s | 4 s |
| Besides | | Explodes, 60 px wide to each side |

- **Each point on Intelligence** gives 1% of the damage that the ranks and the synergy add up to, rounded once, halves up: Firebolt at rank 1 with 13 Intelligence
  does 30 × 1.03 = 30.9, so 31. It also makes cooldown and cost less, as for every active skill.
- **It starts only with its whole cost** (`spendMana()`), and needs no stamina. A press [waits](defence.md#one-thing-at-a-time) for mana that comes back within its 250 ms.
- **Fireball explodes** where its bolt touches an enemy, at a wall, or at the end of its range: see [Explosion](quest.md#attack-mechanics).

### Challenge

Challenge (`challenge`, Endurance) needs no other skill and no attribute. Its [mechanic](quest.md#attack-mechanics) is a taunt: it has no damage, but heals
its hero and makes enemies turn on it. Wind-up and recovery are 300 ms each. It costs 30 stamina and its cooldown is 30 s, and points on
Constitution lower these two as for the other skills (`activePerPoint`).

| | At rank 1 | More |
|---|---|---|
| Heal | 20 | 5 for each further rank (`healPerRank`), and 1 for every 2 points on Constitution |
| Reach of the taunt, from middle to middle | 260 px | 2 px for each point on Constitution |
| How long the taunt holds (`tauntMs`) | 6 s | |

It happens once, at the end of the wind-up and after all blows of that tick (`rules.challenge()`). A hero that has died or
staggers by then is not healed and taunts nobody, and the stamina and the cooldown are spent. The heal goes up to full health at most.

**Who is taunted** (`isTauntedBy()`): each living enemy in reach, without a wall between, that would not lose the hero at once: the
hero is within 520 px (`LeashPx`) of the home of the enemy. For the Warden the hero must be in its [hall](boss.md#the-hall) instead. Each gives an event [`actor_taunted`](quest.md#state-keys-and-events).

**What it does** (`taunt()`): the hero becomes the target of the enemy, as if the enemy had seen it just now.

- An attack that the enemy has begun goes on as it is. One that waits is dropped.
- For 6 s (`isTaunted()`) the enemy does not follow [inputs](enemy-control.md#a-taunt), only its script, and the Warden [fights nobody else](boss.md#the-script).
- It loses the hero for the same reasons as any other target, and then does what it does without one. A script changes its target as always, such
  as when another hero hits an enemy that has lost its own. The taunt of another hero replaces the one before.

### Slots

A hero has 4 **slots** for its active skills, its **hotbar** (`hotbar`), which the page uses with the keys 1 to 4. They matter only to players: the action
`skill` names the skill, and works without a slot.

- **A newly learned skill** goes into the first free slot (`fillSlots()`), or into none if all are taken.
- **A skill whose last rank is taken back** leaves its slot empty, but is remembered there, and is back in it when it is learned anew. Such a slot
  counts as free (`isFree()`), so another skill that is learned before takes it.
- **`{"type": "assign", "target": <ID of an active skill>, "slot": 1 to 4}`** puts a skill into a slot (`assign()`). If it was in another slot, the two slots
  change places, so no skill is ever in two. An empty `target` empties the slot. It does nothing for a skill without a rank. It works for a dead
  hero and in any move. `ParseAction()` refuses it for an enemy, for an unknown or a passive skill, and for another slot.
- **They are [saved](worlds.md#what-is-saved)** with the next tick, as [moved points](#when-moved-points-count) are, and go along through a passage. A reset empties them.

### The action `skill`

`{"type": "skill", "target": <ID of an active skill>}` uses it where the hero looks, whatever slot it is in. It does nothing for a dead hero, or without a rank in the skill.
`ParseAction()` refuses it for an enemy, and an unknown or a passive skill. The error does not repeat what was sent. It can have a [`height`](websocket.md#websocket-protocol), at which the bolts of a shot are drawn.

## Actions with attributes

| Action | Does |
|---|---|
| `{type: "raise", target: <attribute ID>}` | Spends a free point on the attribute. Without a free point it does nothing |
| `{type: "lower", target: <attribute ID>}` | Takes one point back from it. At 10, or if a learned skill needs the point, it does nothing |
| `{type: "resetAttributes"}` | Takes all points back at once, but those that a learned skill needs |

## Actions with skills

| Action | Does |
|---|---|
| `{type: "learn", target: <skill ID>}` | Spends a free skill point on a rank. Without one, at the last rank, or without what the skill needs it does nothing |
| `{type: "unlearn", target: <skill ID>}` | Takes one rank back. At rank 0, or if a learned skill needs that rank, it does nothing |
| `{type: "resetSkills"}` | Takes all ranks back at once |

## When moved points count

This holds for the actions with attributes and for those with skills.

They cost nothing, and work anywhere, in a fight, in any move and for a dead hero.

- **They count as they arrive** (`Actor.Handle()`), and none waits or replaces another one: five of them between two ticks move five
  points. Clients see it with the next tick.
- **They are saved with the next tick.** A move only marks the hero (`Actor.hasMovedPoints`), and `AfterTick()` makes one change to save of any
  number of them (`NoteChanges()`). A hero that leaves before that is saved as it leaves (`keepUnsaved()`), and the room calls
  `NoteChanges()` as it closes.
- `ParseAction()` refuses an unknown attribute or skill, and all six actions for an enemy. The error does not repeat what was sent.

## Who gets it

| Skeleton | Archer | Brute | Marauder | Hunter | Shieldbearer | Warden |
|---|---|---|---|---|---|---|
| 50 | 40 | 100 | 40 | 50 | 60 | 500 |

When an enemy dies, `bury()` gives each hero of its [zone](zones.md) all of this, once, and does not share it out:

- **A living hero** gets it wherever it stands in the zone and whether it fought or not, also one that has a lethal blow waiting
  in its [hold](defence.md#the-hold).
- **A dead hero** gets it only if it harmed the enemy in this life of the enemy. One that dies in the same tick counts as dead.
- **A hero that left**, or that is in another zone, gets none.
- **A [boss](boss.md#what-it-leaves)** gives it only the first time that it dies in a world.

The kill itself still counts only for those who [harmed the enemy](quest.md#actors). All enemies of the Vale give 930 together.
`parseKinds()` refuses an enemy without `xp`, or with none to give, and a hero with it.

**Training:** in a training room kills count as elsewhere, but nobody gets experience, so every hero stays at level 1.

## Death, leaving and reset

- Death takes no experience.
- A hero that leaves, or walks into another [zone](zones.md), has it again when it comes back, by its
  [account or username](worlds.md#whose-hero-it-is). With a database it is [saved](worlds.md#what-is-saved) with the world.
- All of this holds for its attributes and its skills too. A dead hero keeps them.
- A saved hero with more than the last level needs, such as after a change of the numbers, gets exactly what the last level needs. One with
  less than 0 is refused, and its world [stays asleep](worlds.md#waking).
- **Saved points that do not fit** are free again, all of the hero, and its world opens: those of an attribute that is gone, a number
  that is not a whole one from 1 to the points of the level, or more points together than the level gives (`savedPoints.fitAttributes()`).
- **Saved ranks that do not fit** are free again too, all of the hero: those of a skill that is gone, a rank that is not a whole number from 1 to
  the last, a need that is not met, or more ranks together than the level gives (`savedPoints.fitSkills()`). The attributes come
  first, so if they are free again, the ranks that needed them do not fit.
- A reset takes all experience, all points of both kinds, all [slots](#slots) and all [cooldowns](#active-skills), also of the heroes that are away.

## State keys

| Key | Meaning |
|-----|---------|
| `lvl` | Heroes only: its level, from 1 |
| `xp` | Heroes only: its experience in all, not only since the last level |
| `attrs` | Heroes only: the points that it has spent, as one text in the order of the file, such as `str:2,con:1`. An attribute without a point is not in it |
| `skills` | Heroes only: the ranks that it has learned, in the same way, such as `edge:1,vigor:2` |
| `atk` | Heroes only: the ID of the active skill whose attack it is in, or empty. `sw` has the part of that attack |
| `cd` | Heroes only: when the cooldowns of its skills end, in ms of the sim clock, such as `bash:1234,heavy:5678`. One that is over stays in it until the hero uses a skill again, so that no update goes out for its end |
| `mp`, `mmp` | Heroes only: its [mana](#mana), a whole number, rounded down, and its full mana |
| `bar` | Heroes only: the skills in its [slots](#slots), by their IDs, such as `bash,,heavy,`. A free slot is empty |

There is no event for a new level: the client notices that `lvl` grows.
