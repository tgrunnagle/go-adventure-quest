# Experience, levels, attributes and skills of heroes

> **Covers**: The experience that a kill or a conversation gives, who gets it, how it gives levels, the attributes
> and the skill trees of a hero, its active skills with their cooldowns and slots, Challenge, the actions that move its points and use its skills, the data file,
> what happens to all of it on death, leaving and reset, state keys.
>
> **Code**: [`backend/pkg/quest/progression.go`](../../../backend/pkg/quest/progression.go),
> [`backend/pkg/quest/attributes.go`](../../../backend/pkg/quest/attributes.go),
> [`backend/pkg/quest/skills.go`](../../../backend/pkg/quest/skills.go),
> [`backend/pkg/quest/active.go`](../../../backend/pkg/quest/active.go),
> [`backend/pkg/quest/challenge.go`](../../../backend/pkg/quest/challenge.go),
> [`backend/pkg/quest/hotbar.go`](../../../backend/pkg/quest/hotbar.go),
> [`backend/pkg/quest/rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [Mana and spells](spells.md), [The quest](quest.md), [Items](items.md), [Worlds](worlds.md), [Zones](zones.md), [Game
> objects of the client](../frontend/objects.md), [Effects and sounds](../frontend/effects.md)

A hero gets **experience** for the enemies that die in its zone and as the [reward](npcs.md#rewards) of a conversation, and with
enough of it a new **level**. A hero begins at level 1 without experience. A new level does not heal. It gives points, with which the
player raises the [attributes](#attributes) of its hero and learns [skills](#skills).

| File | Has |
|------|-----|
| [progression.json](../../../backend/pkg/quest/progression.json) | `lastLevel` and `xpFactor`, from which all levels follow, `pointsPerLevel` and the `attributes` with what a point of each gives, and `skillPointsPerLevel`, the `skillTrees` with what a rank of each skill gives and needs, `mana`, and `activePerPoint` |
| [progression.go](../../../backend/pkg/quest/progression.go) | Reads and checks the file (`parseProgression()`), the level of an experience (`level()`), and `gain()` |
| [attributes.go](../../../backend/pkg/quest/attributes.go) | `Attribute`, the points of a hero, and the actions that move them (`moveAttributes()`). What moves of both kinds share: `setPoints()`, `noteMovedPoints()` |
| [skills.go](../../../backend/pkg/quest/skills.go) | `SkillTree`, `Skill`, the ranks of a hero, and the actions that move them (`moveSkills()`) |
| [active.go](../../../backend/pkg/quest/active.go) | `Active`, the numbers of one use of an [active skill](#active-skills) (`Actor.use()`), and the cooldowns |
| [challenge.go](../../../backend/pkg/quest/challenge.go) | The heal and the taunt of [Challenge](#challenge) |
| [mana.go](../../../backend/pkg/quest/mana.go) | The [mana](spells.md#mana) of a hero (`Actor.mana()`, `spendMana()`) |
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
| Intelligence | `int` | 2 full [mana](spells.md#mana), and 1% more damage of each [spell](spells.md#spells) |

| Strength or Dexterity | 10 | 15 | 20 | 30 | 40 | 67 |
|---|---|---|---|---|---|---|
| Sword | 22–28 | 23–29 | 24–31 | 26–34 | 29–36 | 35–44 |
| Longsword | 34–56 | 36–59 | 37–62 | 41–67 | 44–73 | 53–88 |
| Greatsword | 50–90 | 53–95 | 55–99 | 60–108 | 65–117 | 79–141 |
| Mace | 70–100 | 74–105 | 77–110 | 84–120 | 91–130 | 110–157 |
| Bow | 12–18 | 13–19 | 13–20 | 14–22 | 16–23 | 19–28 |

| Constitution | 10 | 20 | 40 | 67 |
|---|---|---|---|---|
| Full health | 100 | 120 | 160 | 214 |
| Full stamina | 100 | 110 | 130 | 157 |

These are the least and the most that an attack can [draw](items.md#weapons-and-attack-sets). What it draws is rounded to the nearest whole number, halves up, once all percentages of attributes and [skills](#skills) are added up. An attribute also makes the [active skills](#active-skills) of its tree better. Nothing else changes: how fast a hero walks, rolls and attacks, and what its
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
They stand in six **skill trees**, each of which has an `attribute`: Strength for Blade, Dexterity for Bow, Constitution for Endurance, and Intelligence for
Fire, Frost and Lightning.
The passive ones are:

| Tree | Skill | ID | A rank gives | Needs |
|---|---|---|---|---|
| Blade | Sharp Edge | `edge` | 8% more damage with weapons of the attack set `melee` | |
| Bow | True Flight | `flight` | 8% more damage with weapons of the attack set `ranged` | |
| Endurance | Vigor | `vigor` | 8% more full health | |
| Endurance | Deep Breath | `breath` | 6% more full stamina | |
| Endurance | Bulwark | `bulwark` | 6% less stamina for a [blocked](defence.md#the-guard) blow | 20 Constitution, and 1 rank of Vigor |
| Fire | Warmth | `warmth` | [Mana](spells.md#mana) comes back 15% faster | |
| Frost | Deep Chill | `chill` | The [slows](spells.md#slows) of spells last 0.4 s longer | |
| Lightning | Storm Mastery | `storm` | The [spells](spells.md#spells) of this tree do 8% more damage | |

| Rank | 0 | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|---|
| Sword | 22–28 | 24–30 | 26–32 | 27–35 | 29–37 | 31–39 |
| Longsword | 34–56 | 37–60 | 39–65 | 42–69 | 45–74 | 48–78 |
| Greatsword | 50–90 | 54–97 | 58–104 | 62–112 | 66–119 | 70–126 |
| Mace | 70–100 | 76–108 | 81–116 | 87–124 | 92–132 | 98–140 |
| Bow | 12–18 | 13–19 | 14–21 | 15–22 | 16–24 | 17–25 |
| Stamina for a blow of 20, with Bulwark | 30 | 28.2 | 26.4 | 24.6 | 22.8 | 21 |

- **Damage**: the percentages of the attribute and the skill add up. With 20 Strength and rank 5 a sword that draws 25 does 25 × (1 + 0.10 + 0.40) = 37.5,
  so 38, and at all it does 33–42.
- **Health and stamina**: the percentage is of what Constitution gives, rounded to the nearest whole number, halves up:

| Constitution | Health at rank 0, 1, 5 of Vigor | Stamina at rank 0, 1, 5 of Deep Breath |
|---|---|---|
| 10 | 100, 108, 140 | 100, 106, 130 |
| 20 | 120, 130, 168 | 110, 117, 143 |
| 67 | 214, 231, 300 | 157, 166, 204 |

- **What a skill needs** (`needs`) counts for all of its ranks, and stays as long as it has one: see below.

## Active skills

An **active skill** is an attack that the player starts, in place of the one of the weapon. Bash, Whirl, Heavy Shot and Volley each work
with the weapons of one attack set, and [Challenge](#challenge) and the [spells](spells.md#spells) with any weapon:

| | Bash | Whirl | Heavy Shot | Volley |
|---|---|---|---|---|
| ID, tree | `bash`, Blade | `whirl`, Blade | `heavy`, Bow | `volley`, Bow |
| Needs | | 20 Strength, and 1 rank of Bash | | 20 Dexterity, and 1 rank of Heavy Shot |
| Works with | `melee` | `melee` | `ranged` | `ranged` |
| [Mechanic](quest.md#attack-mechanics) | Sweep, 34 px from the edge and 1.05 rad to each side | Sweep all round, 40 px from the edge | A bolt of 8 px radius, 520 px/s, for 420 px | 3 bolts 0.2 rad apart, else as those of a bow |
| Wind-up, recovery | 300 ms, 400 ms | 220 ms, 380 ms | 500 ms, 400 ms | 300 ms, 400 ms |
| Damage at rank 1, and for each further rank | 150%, 25% | 110%, 15% | 200%, 30% | 70%, 10% for each bolt |
| **Synergy**: more for each rank of another skill | | 5% for Bash | | 3% for Heavy Shot |
| Stamina | 25 | 35 | 25 | 28 |
| Cooldown | 4 s | 6 s | 4 s | 6 s |
| Besides | [Staggers](defence.md#the-stagger) whom it harms for 600 ms | | | Each bolt can hit another enemy |

- **Damage** is a percentage of what the weapon in hand [draws](items.md#weapons-and-attack-sets), with all that attributes and passive skills give, and rounded once, halves up: at rank 1 with a
  sword that draws 25 and no points Bash does 25 × 1.5 = 37.5, so 38. Its range is 33–42, and that of a bolt of Heavy Shot with a bow 24–36.
- **The weapon in hand** changes Bash, Whirl, Heavy Shot and Volley: the numbers above are those with a sword or a bow, and what the strike of a weapon has
  more than that of [its attack set](items.md#weapons-and-attack-sets) is added (`Attack.follow()`). That is the wind-up, the recovery, the reach or the range, and the half arc, up to half a turn. Neither the
  cost nor the cooldown follows, and Challenge and the spells are the same with any weapon.

| Wind-up, recovery, reach at 10 Strength | Sword | Longsword | Greatsword | Mace |
|---|---|---|---|---|
| Bash | 300 ms, 400 ms, 34 px | 400 ms, 600 ms, 46 px | 510 ms, 790 ms, 60 px, and 1.3 rad to each side | 580 ms, 920 ms, 50 px, and 1.2 rad |
| Whirl | 220 ms, 380 ms, 40 px | 320 ms, 580 ms, 52 px | 430 ms, 770 ms, 66 px | 500 ms, 900 ms, 56 px |

- **Each point on the attribute of the tree** makes the cooldown 0.5% shorter and the use 0.25% cheaper (`activePerPoint`). It
  also gives Whirl 0.5 px of reach, and the bolts of the two skills of the bow 2 px of range (`perPoint`), and to the spells 1% of damage.
- **All of it is settled as the wind-up begins** (`Actor.use()`, `Actor.begin()`): the damage, the reach, the cost and the end of the cooldown. No moved point and
  no new weapon changes it after that. `Actor.use()` has the percentage of the damage, which is drawn only once the use is paid.
- **It is one thing at a time** with attacks, rolls and staggers, and its press [waits](defence.md#one-thing-at-a-time) for 250 ms as theirs do, also for the
  end of its cooldown or for the right weapon (`Actor.canUse()`). It can start with any stamina above 0, but a spell only with its whole mana.

**Cooldowns.** A **cooldown** runs from the start of the wind-up, for each skill by itself, and the skill can start again exactly at its end. It
goes on whatever happens: death, a stagger that ends the attack, points that are taken back and spent anew. It
goes along through a [passage](zones.md#passages). The world keeps those of a hero that leaves (`cooldownsLeft`, as an
[`engine.Keepsake`](ruleset.md)) for its next join, whichever zone that is in, so to leave and to join again does not end one. They are not saved: a world that wakes has none. A reset ends all.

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
hero is within 520 px (`LeashPx`) of the home of the enemy. For a boss the hero must be in its [hall](boss.md#the-hall) instead. Each gives an event [`actor_taunted`](quest.md#state-keys-and-events).

**What it does** (`taunt()`): the hero becomes the target of the enemy, as if the enemy had seen it just now.

- An attack that the enemy has begun goes on as it is. One that waits is dropped.
- For 6 s (`isTaunted()`) the enemy does not follow [inputs](enemy-control.md#a-taunt), only its script, and a boss [fights nobody else](boss.md#the-script).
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

| Skeleton | Archer | Brute | Marauder | Hunter | Shieldbearer | Warden | Mother Osk |
|---|---|---|---|---|---|---|---|
| 50 | 40 | 100 | 40 | 50 | 60 | 500 | 800 |

When an enemy dies, `bury()` gives each hero of its [zone](zones.md) all of this, once, and does not share it out:

- **A living hero** gets it wherever it stands in the zone and whether it fought or not, also one that has a lethal blow waiting
  in its [hold](defence.md#the-hold).
- **A dead hero** gets it only if it harmed the enemy in this life of the enemy. One that dies in the same tick counts as dead.
- **A hero that left**, or that is in another zone, gets none.
- **A [boss](boss.md#what-it-leaves)** gives it only the first time that it dies in a world.

A choice in a [conversation](npcs.md#rewards) can give experience too, only to the hero that makes it, and once. Each
[reward](npcs.md#rewards) has its own amount: for now 20 or 150. 150 is as much as three skeletons give. `gain()` adds both kinds.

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
| `mp`, `mmp` | Heroes only: its [mana](spells.md#mana), a whole number, rounded down, and its full mana |
| `bar` | Heroes only: the skills in its [slots](#slots), by their IDs, such as `bash,,heavy,`. A free slot is empty |

There is no event for a new level: the client notices that `lvl` grows.
