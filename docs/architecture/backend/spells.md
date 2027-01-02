# Mana and spells

> **Covers**: The mana of heroes, the spells of the trees of Fire, Frost and Lightning, slows, bolts that go through enemies, the chain,
> explosions.
>
> **Code**: [`backend/pkg/quest/mana.go`](../../../backend/pkg/quest/mana.go),
> [`backend/pkg/quest/active.go`](../../../backend/pkg/quest/active.go),
> [`backend/pkg/quest/slow.go`](../../../backend/pkg/quest/slow.go),
> [`backend/pkg/quest/chain.go`](../../../backend/pkg/quest/chain.go),
> [`backend/pkg/quest/bolt.go`](../../../backend/pkg/quest/bolt.go),
> [`backend/pkg/quest/progression.json`](../../../backend/pkg/quest/progression.json)
>
> **Related**: [Experience, levels, attributes and skills](progression.md), [The quest](quest.md), [Stamina, the dodge roll and the
> guard](defence.md), [Game objects of the client](../frontend/objects.md), [Effects and sounds](../frontend/effects.md)

## Mana

Every hero has **mana** for its [spells](#spells), and nothing else costs any. Full is 100 (`mana.max`), and 2 more for each point on Intelligence.
3% of what is full comes back each second (`percentPerSec`), all the time: in any move, under the guard, and right after a spell. Each rank of Warmth makes that 15% faster
than without it, so with 5 ranks it is 5.25%.

- As for stamina, the hero keeps what it had when that last changed, and `mana()` works out what it has now.
- A hero has all of it when it joins, comes to life, or is reset, and takes what it has along through a [passage](zones.md#passages). It is not [saved](worlds.md#what-is-saved).
- Clients get it as `mp`, rounded down, so that a hero can pay whatever costs no more than that.

## Spells

A **spell** is an [active skill](progression.md#active-skills) with `mana` in place of `stamina` (`isSpell()`). It works with any weapon, and its damage is a number of
its own, which the weapon and what makes it stronger do not change. There are two in each of the three trees of Intelligence:

| | Firebolt | Fireball | Ice Bolt | Frost Nova | Lightning | Chain Lightning |
|---|---|---|---|---|---|---|
| ID | `firebolt` | `fireball` | `icebolt` | `nova` | `lightning` | `chain` |
| Tree | Fire | Fire | Frost | Frost | Lightning | Lightning |
| Needs 20 Intelligence, and 1 rank of | | Firebolt | | Ice Bolt | | Lightning |
| [Mechanic](quest.md#attack-mechanics) | Shot | Shot | Shot | Sweep all round, 100 px from the edge | Shot | [Chain](#the-chain) |
| Bolt: radius, speed, range | 6 px, 380 px/s, 380 px | 9 px, 320 px/s, 380 px | 6 px, 360 px/s, 380 px | | 5 px, 900 px/s, 400 px | |
| Wind-up, recovery | 300 ms, 300 ms | 450 ms, 400 ms | 300 ms, 300 ms | 350 ms, 400 ms | 350 ms, 300 ms | 400 ms, 400 ms |
| Damage at rank 1, and for each further rank | 30, 8 | 35, 9 | 20, 6 | 15, 5 | 22, 6 | 28, 7 |
| Synergy, for each rank of the skill that it needs | | 3 | | 2 | | 3 |
| Mana | 12 | 25 | 12 | 25 | 14 | 28 |
| Cooldown | 1.5 s | 4 s | 2 s | 6 s | 2.5 s | 6 s |
| Besides | | [Explodes](#explosions), 60 px wide to each side | [Slows](#slows) for 2 s | Slows for 2 s | [Goes through](#bolts-that-go-through) enemies | Strikes up to 3 |

- **Each point on Intelligence** gives 1% of the damage that the ranks and the synergy add up to, and each rank of Storm Mastery 8% of that to the spells of its own
  tree (`spellPercent`). These percentages add up, and the result is rounded once, halves up: Firebolt at rank 1 with 13 Intelligence
  does 30 × 1.03 = 30.9, so 31. A point also makes cooldown and cost less, as for every active skill.
- **It starts only with its whole cost** (`spendMana()`), and needs no stamina. A press [waits](defence.md#one-thing-at-a-time) for mana that comes back within its 250 ms.

## Slows

An enemy that an attack with `Attack.Slow` harms, and that lives on, is **slow** for that time (`Actor.slow()`): it walks at half its speed (`slowSpeed`), by its
script as under [control](enemies.md#controlled-enemies). Ice Bolt and Frost Nova slow for 2 s (`slowMs`), and each rank of Deep Chill adds 0.4 s.

- **Who:** every kind of enemy, the [Warden](boss.md) and Mother Osk too. Heroes are never slowed, as the page [predicts](../frontend/prediction.md) how they walk, so an attack of an
  enemy has no `slowMs`.
- **What stays as fast:** its attacks, the charge included, turning, and its bolts.
- **No harm, no slow:** a [guard](defence.md#the-guard-of-an-enemy) that stops the blow stops the slow.
- **Of two slows** the one that ends later counts. They do not add up.
- Death ends it, and a [reset](ruleset.md) too. It is not [saved](worlds.md#what-is-saved).
- Clients get `slow`: the sim time in ms at which it ends, or 0 (`slowMs()`).

## Bolts that go through

A bolt with `Attack.GoesThrough`, that of Lightning, flies on through each enemy that it harms, and harms none twice. It ends at a wall, at its range, or at a guard
that stops it. One that it breaks does not. Of several enemies that it touches in one tick the nearest comes first (`advanceBolt()`).

## The chain

**Chain** (`rules.chain()`) is the mechanic of Chain Lightning only. At the end of the wind-up it strikes up to 3 enemies (`chainStrikes`), all in one tick:

1. The nearest living enemy within 240 px of the hero (`chainFirstPx`) that is at most 0.5 rad to either side of where it looks (`halfArcRad`).
2. Then twice the nearest within 120 px (`chainNextPx`) of the one before that it has not struck yet, on any side.

- **Distances** are from middle to middle, and no wall may be between the two.
- **A guard** counts towards the enemy struck before, or for the first towards the hero. One that stops a strike ends the chain, and one that breaks does not.
- **An enemy without a target** goes looking where the hero stood.
- **With nobody ahead** nothing is struck, and mana and cooldown are spent.
- Each use gives one event [`chained`](quest.md#state-keys-and-events), before those of its hits. Its `points` are the places of the hero and of each enemy struck, in
  order, as `[x, y]`, so with nobody struck only that of the hero.

## Explosions

The bolt of Fireball (`ExplosionRadiusPx`) explodes where it ends: where it touches an enemy, at a wall, or at the end of its range (`explode()`). Each enemy whose edge is in the
radius and no wall hides gets the blow once. A [guard](defence.md#the-guard-of-an-enemy) counts towards the centre, and one without a target goes to where the shot began.
