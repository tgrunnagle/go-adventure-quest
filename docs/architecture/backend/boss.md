# The boss of the quest: the Warden

> **Covers**: The Warden in the Crypt: its numbers, its hall, its script and the choice between its two attacks, what it
> leaves behind, its death and return, what a world saves of it, how to add another boss.
>
> **Code**: [`backend/pkg/quest/boss.go`](../../../backend/pkg/quest/boss.go),
> [`kinds.json`](../../../backend/pkg/quest/kinds.json), [`rules.go`](../../../backend/pkg/quest/rules.go)
>
> **Related**: [The quest](quest.md), [Items](items.md), [Maps](maps.md#the-hall-of-a-boss), [Worlds](worlds.md#what-is-saved), [Game
> objects of the client](../frontend/objects.md)

A **boss** is an enemy of a kind with more than one attack, which stays in one part of a map, its hall, and leaves a weapon the first
time that it dies. The only one is the **Warden**, at the cell `K` in the south-west of the [Crypt](maps.md#the-maps-of-the-quest). It is
[script-only](enemies.md#script-only-enemies), so no model and no training step can control it.

## Numbers

They are the kind `warden` in `kinds.json`: 1000 health, whatever the number of heroes, a radius of 26 px, 85 px/s, and 500
[experience](progression.md#who-gets-it).

| Attack | Mechanic | Damage | Wind-up, recovery | Reaches | Begins |
|---|---|---|---|---|---|
| Sweep | `sweep` | 30 | 600 ms, 700 ms | 44 px from its edge, 1.2 rad to each side | At a hero 12 px inside its reach, so 72 px or less from middle to middle |
| Charge | `charge` | 40 | 900 ms, 1300 ms | 450 px/s for 600 ms, so 270 px | At a hero from 120 px (`minStartPx`) to 270 px (`startPx`) away, with a way that is free and as wide as itself |

Its [pause](defence.md#the-guard-of-an-enemy) between two attacks is 1200 ms, and 500 ms (`lowHealthPauseMs`) once its health is at half or less
(`Actor.pause()`). It has no guard. A [parry](defence.md#the-parry) staggers it for 1.5 s as any other attacker, and [Bash](progression.md#active-skills) for 600 ms as any other enemy that it harms. It can be [slow](spells.md#slows) too, and then walks at half its speed, but charges as fast as ever.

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

`confront()` runs each tick. The Warden sees every living hero in its hall, also behind a wall, and is [engaged](enemies.md#controlled-enemies) while there is one.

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

The first time in the life of a world that the Warden dies, `leaveItem()` puts a [greatsword](items.md#weapons-and-attack-sets) where it
died, and `bury()` gives the experience. No map has a greatsword, so a world never has a second one. A Warden killed again leaves nothing and gives
no experience, but counts as a kill. That first death also ends a chapter of the [main quest](main-quest.md), with the last words of the
Warden, and opens the [gates](zones.md#gates) that name it.

It stays dead for as long as the world is [awake](worlds.md). A world that wakes has it again, at its place with full health.

**Saved:** the zone keeps the kinds of the bosses that have left their weapon (`bossesLeft`), in the same document as the weapon itself. A world from
before there was a Warden has none there, so it finds one in its Crypt.

**Training:** in a training room it returns after 45 s as other enemies do. A [reset](items.md#death-leaving-and-reset) takes the greatsword away, and the next Warden to die leaves it.

## Another boss

It needs a kind in `kinds.json`, with a copy in bot2, a weapon without a cell in `items.json`, with a copy in bot2 and, as a hero can hold it, a look and
[pictures](../frontend/figures.md#add-a-weapon), a map with a `hall` and its
cell, a sprite, and a look in `ENEMY_LOOKS`. A page tells its attacks apart by their mechanics. It can have a [chapter](main-quest.md#another-chapter) of the main quest. A map has one hall, and all bosses on it share it.

## Tests

`TestWarden_*` in [boss_test.go](../../../backend/pkg/quest/boss_test.go) have the rules, `TestSave_BossAndItsItem` what is saved,
`TestWorld_BossComesBack` and `TestWorld_CryptWithoutBoss` a restart of the server and a world from before, and `boss.spec.js` a
fight of two players.
