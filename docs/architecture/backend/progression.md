# Experience, levels, attributes and skills of heroes

> **Covers**: The experience that a kill gives, who gets it, how it gives levels, the attributes
> and the skill trees of a hero and the actions that move its points, the data file, what happens to all of it on death, leaving
> and reset, state keys.
>
> **Code**: [`backend/pkg/quest/progression.go`](../../../backend/pkg/quest/progression.go),
> [`backend/pkg/quest/attributes.go`](../../../backend/pkg/quest/attributes.go),
> [`backend/pkg/quest/skills.go`](../../../backend/pkg/quest/skills.go),
> [`backend/pkg/quest/rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [The quest](quest.md), [Items](items.md), [Worlds](worlds.md), [Zones](zones.md), [Game
> objects of the client](../frontend/objects.md), [Effects and sounds](../frontend/effects.md)

A hero gets **experience** for the enemies that die in its zone, and with enough of it a new **level**. A hero begins at level 1
without experience. A new level does not heal. It gives points, with which the player raises the [attributes](#attributes) of its hero and learns [skills](#skills).

| File | Has |
|------|-----|
| [progression.json](../../../backend/pkg/quest/progression.json) | `lastLevel` and `xpFactor`, from which all levels follow, `pointsPerLevel` and the `attributes` with what a point of each gives, and `skillPointsPerLevel` and the `skillTrees` with what a rank of each skill gives and needs |
| [progression.go](../../../backend/pkg/quest/progression.go) | Reads and checks the file (`parseProgression()`), the level of an experience (`level()`), and `gain()` |
| [attributes.go](../../../backend/pkg/quest/attributes.go) | `Attribute`, the points of a hero, and the actions that move them (`moveAttributes()`). What moves of both kinds share: `setPoints()`, `noteMovedPoints()` |
| [skills.go](../../../backend/pkg/quest/skills.go) | `SkillTree`, `Skill`, the ranks of a hero, and the actions that move them (`moveSkills()`) |
| [actor.go](../../../backend/pkg/quest/actor.go) | `Actor.numbers()`: the full health, the full stamina and the damage of an actor, and what it pays for a blocked blow |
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
reaches or a skill that does not come before it in the file. The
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

Damage is rounded to the nearest whole number, halves up, once all percentages of attributes and [skills](#skills) are added up. Nothing else changes: how fast a hero walks, rolls and attacks, and what its
moves cost.

**One function works these numbers out**: `Actor.numbers()`. The rules read them nowhere else, so whatever else makes a hero
stronger one day belongs there. `progression.improve()` adds what attributes and skills give.

- **A blow** does the damage from when its wind-up began (`Actor.begin()`), and a bolt that of its shot, whatever happens to the points of either kind
  meanwhile. A blow in its [hold](defence.md#the-hold) meets the health and stamina that the hero has as it is settled.
- **No free health** (`setPoints()`). More Constitution, or a rank of a skill, gives none of the health and stamina at once: 60 of 100 become 60 of 106. Less of it cuts what is
  over the new full number, also under a guard. The stamina that has come back until then counts, and what is left of its
  pause stays. So points moved to and fro give nothing.
- A hero that comes to life has the full numbers of its attributes and skills.

## Skills

Each level after the first also gives a **skill point** (`skillPointsPerLevel`), so a hero has 19 at level 20. Each point in a **skill** is a
**rank**, from 0 to its `lastRank`, 5. The skills are passive, and stand in three **skill trees**:

| Tree | Skill | ID | A rank gives | Needs |
|---|---|---|---|---|
| Blade | Sharp Edge | `edge` | 8% more damage with weapons of the attack set `melee` | |
| Bow | True Flight | `flight` | 8% more damage with weapons of the attack set `ranged` | |
| Endurance | Vigor | `vigor` | 8% more full health | |
| Endurance | Deep Breath | `breath` | 6% more full stamina | |
| Endurance | Bulwark | `bulwark` | 6% less stamina for a [blocked](defence.md#the-guard) blow | 20 Constitution, and 1 rank of Vigor |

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
- `ParseAction()` refuses an unknown attribute or skill, and all six for an enemy. The error does not repeat what was sent.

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
- A reset takes all experience and all points of both kinds, also of the heroes that are away.

## State keys

| Key | Meaning |
|-----|---------|
| `lvl` | Heroes only: its level, from 1 |
| `xp` | Heroes only: its experience in all, not only since the last level |
| `attrs` | Heroes only: the points that it has spent, as one text in the order of the file, such as `str:2,con:1`. An attribute without a point is not in it |
| `skills` | Heroes only: the ranks that it has learned, in the same way, such as `edge:1,vigor:2` |

There is no event for a new level: the client notices that `lvl` grows.
