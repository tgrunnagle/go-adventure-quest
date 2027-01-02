# The bosses of the quest

> **Covers**: The Warden and Mother Osk: their numbers, their hall, their script and the choice between their two attacks, the guard
> of Osk, what they leave behind, their death and return, what a world saves of them, how to add another boss.
>
> **Code**: [`backend/pkg/quest/boss.go`](../../../backend/pkg/quest/boss.go),
> [`kinds.json`](../../../backend/pkg/quest/kinds.json), [`rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [The quest](quest.md), [Items](items.md), [Maps](maps.md#the-hall-of-a-boss), [Worlds](worlds.md#what-is-saved), [Game
> objects of the client](../frontend/objects.md)

A **boss** is an enemy of a kind with more than one attack, which stays in one part of a map, its hall, and leaves a weapon the first
time that it dies. The **Warden** is at the cell `K` in the south-west of the [Crypt](maps.md#the-maps-of-the-quest). **Mother Osk**, at the cell `O` in the south-east of the Drowned Parish, guards while she does not attack. Both are
[script-only](enemies.md#script-only-enemies), so no model and no training step can control them.

## Numbers

They are the kinds `warden` and `osk` in `kinds.json`, whatever the number of heroes:

| | Warden | Mother Osk |
|---|---|---|
| Health | 1000 | 1200 |
| Radius | 26 px | 26 px |
| Speed | 85 px/s | 70 px/s, and 50 px/s under her guard |
| [Pause](defence.md#the-guard-of-an-enemy) between two attacks (`pauseMs`) | 1200 ms | 1800 ms |
| The same at half the health or less (`lowHealthPauseMs`, `Actor.pause()`) | 500 ms | 1000 ms |
| [Guard](defence.md#the-guard-of-an-enemy) | none | 140 stamina, broken for 2 s |
| [Experience](progression.md#who-gets-it) | 500 | 800 |
| Leaves (`leaves`) | a greatsword | a mace |

Of the Warden:

| Attack | Mechanic | Damage | Wind-up, recovery | Reaches | Begins |
|---|---|---|---|---|---|
| Sweep | `sweep` | 30 | 600 ms, 700 ms | 44 px from its edge, 1.2 rad to each side | At a hero 12 px inside its reach, so 72 px or less from middle to middle |
| Charge | `charge` | 40 | 900 ms, 1300 ms | 450 px/s for 600 ms, so 270 px | At a hero from 120 px (`minStartPx`) to 270 px (`startPx`) away, with a way that is free and as wide as itself |

Of Mother Osk, who is slower in all that she does:

| Attack | Mechanic | Damage | Wind-up, recovery | Reaches | Begins |
|---|---|---|---|---|---|
| Sweep | `sweep` | 40 | 800 ms, 1200 ms | 54 px from her edge, 1.6 rad to each side | At a hero 82 px or less away |
| Charge | `charge` | 35 | 800 ms, 1200 ms | 450 px/s for 400 ms, so 180 px | At a hero from 110 px to 180 px away |

A [parry](defence.md#the-parry) staggers a boss for 1.5 s as any other attacker, and [Bash](progression.md#active-skills) for 600 ms as any other enemy that it harms. It can be [slow](spells.md#slows) too, and then walks at half its speed, but charges as fast as ever.

**The guard of Mother Osk** is that of [any enemy with one](defence.md#the-guard-of-an-enemy): up whenever she has a target and is in no attack and no stagger, and down from
the wind-up to the end of the recovery. So a hero strikes her in the long recovery of her attacks, from behind, or while she is staggered. The script of a boss needs nothing for
it: `confront()` gives her a target, and `wantsGuard()` does the rest. The page shows her stamina below her health.

In place of the numbers of one attack its kind has a list of them, `attacks`, with `lowHealthPauseMs` and `leaves`, the weapon that it leaves
(`Kind.Boss`). `parseBoss()` refuses fewer than two attacks, a shot, two attacks
with one mechanic and a kind that is not script-only, and `parseItems()` a weapon to leave that does not exist.

## The hall

The map says where a boss stays (`hall`, [maps](maps.md#the-hall-of-a-boss)). On a map without a hall that is the whole map.

- **It never leaves.** Neither its steps, nor a charge, nor other enemies that push it take any part of it out (`keepInHall()`). The edge
  of the hall ends a charge as a wall does.
- **It fights who is in there.** A hero whose middle is outside is no target, not even one that shot at it from the door. It
  gives up a hero that walks out at once.
- **An empty hall.** When no living hero has been in the hall for 5 s (`hallEmptyFor`), it is at its place with full health and forgets the fight
  (`restore()`). Until then it stands where it is.
- **Who is in there gets all of it.** `ViewArea()` gives a hero in the hall the hall as well as the [area around it](quest.md#what-a-player-sees)
  (`hallAround()`), so its page can always [show the health of the boss](../frontend/objects.md#individual-game-objects).

## The script

`confront()` runs each tick. A boss sees every living hero in its hall, also behind a wall, and is [engaged](enemies.md#controlled-enemies) while there is one.

1. In an attack or a [stagger](defence.md#the-stagger) it does nothing else.
2. It turns to the nearest hero. For 6 s after a [taunt](progression.md#challenge) the hero that taunted it is the only one that counts, here and in the next
   steps, while that one lives and is in the hall. So a taunt never leads it out.
3. `chooseAttack()` looks for an attack that can hit, at the nearest hero first. After the same attack three times in a row
   (`mostInRow`) it takes another one if that is possible, also at a hero farther away.
4. With one, it stands still and begins it as its pause ends. Without one, it walks to the nearest hero, [around walls](enemies.md#path-finding). Its searches for a way
   cover all of the hall (`brain.within`), so no hero in there is out of its reach.

The state key `atk` has the mechanic of the attack that it does, from the wind-up to the end of the recovery, and is empty otherwise. No other enemy has it, and for heroes it is their [active skill](progression.md#active-skills). The page
[draws](../frontend/objects.md#individual-game-objects) each wind-up in its own way.

## What it leaves

The first time in the life of a world that a boss dies, `leaveItem()` puts its [weapon](items.md#weapons-and-attack-sets) where it
died, and `bury()` gives the experience. No map has that weapon, so a world never has a second one. A boss killed again leaves nothing and gives
no experience, but counts as a kill. That first death also ends a chapter of the [main quest](main-quest.md), with the last words of the
boss, and opens the [gates](zones.md#gates) that name it.

It stays dead for as long as the world is [awake](worlds.md). A world that wakes has it again, at its place with full health.

**Saved:** the zone keeps the kinds of the bosses that have left their weapon (`bossesLeft`), in the same document as the weapon itself. A world from
before there was a boss has none there, so it finds it in its hall.

**Training:** in a training room it returns after 45 s as other enemies do. A [reset](items.md#death-leaving-and-reset) takes the weapon away, and the next death leaves it.

## Another boss

It needs a kind in `kinds.json`, with a copy in bot2, a weapon without a cell in `items.json`, with a copy in bot2 and a look and a
sprite in [Weapons.js](../../../frontend/public/Weapons.js), a map with a `hall` and its
cell, a sprite, and a look in `ENEMY_LOOKS`. With a `guard` and a `stamina` in its entry it guards, and needs a shield in its look. A page tells its attacks apart by their mechanics. It can have a [chapter](main-quest.md#another-chapter) of the main quest. A map has one hall, and all bosses on it share it.

## Tests

`TestBosses_Shared` in [boss_test.go](../../../backend/pkg/quest/boss_test.go) has the rules for every boss in `kinds.json`, `TestWarden_*` those with the numbers of the Warden,
`TestOsk_Guard` the guard of Mother Osk, `TestSave_BossAndItsItem` what is saved,
`TestWorld_BossComesBack` and `TestWorld_CryptWithoutBoss` a restart of the server and a world from before, and `boss.spec.js` a
fight of two players.
