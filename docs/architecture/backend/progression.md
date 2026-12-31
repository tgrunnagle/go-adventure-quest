# Experience and levels of heroes

> **Covers**: The experience that a kill gives, who gets it, how it gives levels, the data file, what
> happens to it on death, leaving and reset, state keys.
>
> **Code**: [`backend/pkg/quest/progression.go`](../../../backend/pkg/quest/progression.go),
> [`backend/pkg/quest/rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [The quest](quest.md), [Items](items.md), [Worlds](worlds.md), [Zones](zones.md), [Game
> objects of the client](../frontend/objects.md), [Effects and sounds](../frontend/effects.md)

A hero gets **experience** for the enemies that die in its zone, and with enough of it a new **level**. A hero begins at level 1
without experience. A level is only a number: it makes no hero stronger, and does not heal.

| File | Has |
|------|-----|
| [progression.json](../../../backend/pkg/quest/progression.json) | `lastLevel` and `xpFactor`, from which all levels follow |
| [progression.go](../../../backend/pkg/quest/progression.go) | Reads and checks the file (`parseProgression()`), the level of an experience (`level()`), and `gain()` |
| [kinds.json](../../../backend/pkg/quest/kinds.json) | `xp`: the experience that each kind of enemy gives |

## Levels

From level L to the next takes 20 × L × (L + 1) experience (`xpFactor`). The last level is 20 (`lastLevel`).

| Level | 2 | 3 | 4 | 6 | 10 | 20 |
|---|---|---|---|---|---|---|
| Begins at | 40 | 160 | 400 | 1400 | 6600 | 53200 |

A hero at the last level gets no more, so 53200 is the most that a hero can have. Only the experience is kept, and the level
follows from it. So other numbers in the file change the levels of the heroes that there are.

`parseProgression()` refuses a last level below 2, a factor that is missing or not more than 0, and an entry it does not know. The
error names the entry. The client has a copy of both numbers in
[Progression.js](../../../frontend/public/Progression.js), which a unit test compares.

## Who gets it

| Skeleton | Archer | Brute | Marauder | Hunter | Shieldbearer |
|---|---|---|---|---|---|
| 50 | 40 | 100 | 40 | 50 | 60 |

When an enemy dies, `bury()` gives each hero of its [zone](zones.md) all of this, once, and does not share it out:

- **A living hero** gets it wherever it stands in the zone and whether it fought or not, also one that has a lethal blow waiting
  in its [hold](defence.md#the-hold).
- **A dead hero** gets it only if it harmed the enemy in this life of the enemy. One that dies in the same tick counts as dead.
- **A hero that left**, or that is in another zone, gets none.

The kill itself still counts only for those who [harmed the enemy](quest.md#actors). All enemies of the Vale give 930 together.
`parseKinds()` refuses an enemy without `xp`, or with none to give, and a hero with it.

**Training:** in a training room kills count as elsewhere, but nobody gets experience, so every hero stays at level 1.

## Death, leaving and reset

- Death takes no experience.
- A hero that leaves, or walks into another [zone](zones.md), has it again when it comes back, by its
  [account or username](worlds.md#whose-hero-it-is). With a database it is [saved](worlds.md#what-is-saved) with the world.
- A saved hero with more than the last level needs, such as after a change of the numbers, gets exactly what the last level needs. One with
  less than 0 is refused, and its world [stays asleep](worlds.md#waking).
- A reset takes all experience, also of the heroes that are away.

## State keys

| Key | Meaning |
|-----|---------|
| `lvl` | Heroes only: its level, from 1 |
| `xp` | Heroes only: its experience in all, not only since the last level |

There is no event for a new level: the client notices that `lvl` grows.
