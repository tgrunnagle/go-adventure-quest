# Items of the quest: weapons and attack sets

> **Covers**: The weapons of heroes and their attack sets, the data file, items on the ground and in a
> hero's hands, the actions with items, what happens to items on death, leaving and reset, state keys.
>
> **Code**: [`backend/pkg/quest/`](../../../backend/pkg/quest/)
>
> **Related**: [The quest](quest.md), [Maps](maps.md), [WebSocket protocol](websocket.md), [Training step
> API](training-step.md), [Game objects of the client](../frontend/objects.md), [React
> application](../frontend/react-app.md#inventory-window)

A hero fights with a **weapon**. Without an item that is the sword, so nobody is ever unarmed. Other
weapons are **items**: they lie on the map, and heroes pick them up, equip them and drop them. All that a
hero holds is its **inventory**, which has no limit.

| File | Has |
|------|-----|
| [items.json](../../../backend/pkg/quest/items.json) | The attack sets and the weapons |
| [weapons.go](../../../backend/pkg/quest/weapons.go) | `Weapon`; reads and checks the file (`parseItems()`) |
| [item.go](../../../backend/pkg/quest/item.go) | `Item`, and what the rules do with the actions (`applyItemAction()`) |

## Weapons and attack sets

An **attack set** is a named set of attacks by their slots. There is one slot, `primary`, which the press of
an attack starts. It also decides which [active skills](progression.md#active-skills) work with a weapon: those attacks are in `progression.json`. An attack there has the numbers of its [mechanic](quest.md#attack-mechanics), as in
`kinds.json`, but neither a damage nor the distances of the script (`startPx`, `keepAwayPx`). A weapon names
its attack set and has the range of its damage, and the [stamina](defence.md#stamina) that each attack costs. The [attributes](progression.md#attributes)
and the [skills](progression.md#skills) of a hero add to the damage.

**The damage** is a range, `{"min": 22, "max": 28}`. Each attack draws one whole number from it as its wind-up begins, each as likely as the others, from the random source of the
[room](rooms.md) (`Actor.drawDamage()`, `Room.Intn()`). All whom a sweep hits, and all bolts of a Volley, get that one number, and nothing changes it after that. The percentages of the attributes and
skills, also of an active skill, count for the drawn number, and the product is rounded once. A press that cannot begin draws nothing, nor does a roll, Challenge or a spell. Enemies have one fixed damage.

| Weapon | ID | Cell | Attack set | Damage | Stamina | Wind-up, recovery | Reaches |
|---|---|---|---|---|---|---|---|
| Sword | `sword` | none | `melee`: a sweep | 22–28 | 15 | 140 ms, 260 ms | 34 px from the hero's edge, 1.05 rad to each side |
| Longsword | `longsword` | `L` | `melee` | 34–56 | 26 | 240 ms, 460 ms | 46 px, 1.05 rad |
| Greatsword | `greatsword` | none | `melee` | 50–90 | 38 | 350 ms, 650 ms | 60 px, 1.3 rad |
| Bow | `bow` | `W` | `ranged`: a shot | 12–18 | 12 | 250 ms, 350 ms | a bolt of 5 px radius, 420 px/s, for 360 px |

**Numbers of its own.** A weapon can have a `primary` with the numbers that it has in place of those of the attack of its set, as the
longsword and the greatsword do. What it leaves out is that of the set. `parseItems()` refuses one with another mechanic than the set, with a number that the
mechanic does not use, or with a damage. So `Weapon.Primary` is the attack of the weapon, and `Weapon.SetPrimary` that of the set. An [active skill](progression.md#active-skills) that
works with one attack set adds the difference of the two to its own numbers, so Bash with a greatsword is slow and reaches far too.

**The times of its attacks** are in the state of a hero as `times`, which the page needs to [predict](../frontend/prediction.md#the-numbers) them: for the sword and for each other kind of weapon that it holds, in the order of
the file, `<weapon>:<wind-up>:<recovery>` in ms, and after each of these `<weapon>+<skill>:<wind-up>:<recovery>:<cooldown>` for each active skill that it has learned and that works
with the weapon, such as `sword:140:260,sword+bash:300:400:4000` (`Actor.timesText()`). They change with the items, the skills and the points of the hero, in the tick of the change.

`defaultWeapon` names the weapon of a hero without an item. It is no item: it has no cell, and nobody can
drop it. The greatsword has no cell either, as only a [boss](boss.md#what-it-leaves) leaves one. The file is embedded in the binary. `parseItems()` refuses a weapon without a known attack set, an
attack set without `primary`, a least damage under 1 or a most under the least, a number that is missing or that its mechanic does not use, and a cell that
means something else, and a weapon without one that no boss leaves. The error names the entry.

**A new weapon** with a known attack set needs an entry, with a `primary` if it is faster, slower, longer or wider, its cell in a layout, a look in
[Weapons.js](../../../frontend/public/Weapons.js) and pictures [in the hands of a hero and on the ground](../frontend/figures.md#add-a-weapon), but no rule. Those in the hands have to be
drawn anew when its reach or arc changes. bot2 has a [copy of the
file](../bot/quest-training.md), which has to change with it.

## Items

The map brings the items (`placeItems()`), one for each cell of a weapon, and a [boss](boss.md#what-it-leaves) leaves one
the first time that it dies. A [reward](npcs.md#rewards) of a conversation can make one more for each hero, which has it in its
hands from the start. Each stays the same for as long as the world does. So none is ever lost, and each has at most one
owner. A hero takes what it holds along to another [zone](zones.md), and what it drops there stays there. It is an object of the
room, except while its owner is away (see [Death, leaving and reset](#death-leaving-and-reset)).

| Key | Meaning |
|-----|---------|
| `id` | `item-<column>-<row>`, the cell where the map has it, on a map with an [`id_prefix`](maps.md#ids-that-worlds-keep) `item-<prefix>-<column>-<row>`. That of what a boss leaves is `item-of-<ID of the boss>`, and that of a reward `item-<fact>-<ID of the hero>` |
| `kind` | The ID of its weapon |
| `x`, `y` | Where it lies or, while a hero holds it, where it last lay |
| `own` | The ID of the hero that holds it, `""` on the ground |

The shape of a held item is where its hero is, so whoever [sees](quest.md#what-a-player-sees) the hero gets
the item too. Its state does not change with the hero's steps, so it goes out only when somebody picks it up
or drops it.

A hero has the state keys `wpn`, the ID of its weapon, and `eq`, the ID of the equipped item or `""` for the
sword. It can hold two bows, which only the ID tells apart.

## Actions

| Action | Does |
|---|---|
| `{type: "pickup"}` | Takes the nearest item on the ground within 40 px (`PickupPx`) that no wall hides, and of several at one distance the one with the smallest ID. It does not equip it |
| `{type: "equip", target: <item ID or "">}` | Equips a held weapon, or with `""` the sword |
| `{type: "drop", target: <item ID>}` | Puts a held item on the ground where the hero stands. One that was equipped leaves the hero with the sword |

Clients send them as the [WebSocket message `Action`](websocket.md), and a [training
step](training-step.md) in its `actions`.

- They take effect in the next tick, in the order in which the heroes joined. Of two heroes that reach for
  one item in the same tick, the one that joined first gets it.
- A hero has at most one action waiting (`Actor.itemAction`), and a newer one replaces it.
- During an attack, also that of a [skill](progression.md#active-skills), a [roll or a stagger](defence.md#one-thing-at-a-time) the action waits for its end. The attack goes on with the weapon that it began with. The
  action goes before the next attack or roll, also one that is already pressed.
- An action that cannot be done changes nothing and gets no answer: nothing in reach, an item that the hero
  does not hold, a dead hero, an enemy.

## Death, leaving and reset

- A dead hero keeps its items and its weapon, and comes back with them. Death discards an action that waits.
- When a player leaves, its items, the equipped one, its checkpoint, its [fires](zones.md#travel), its [experience, its attributes
  and its skills](progression.md), and its [facts](npcs.md#facts-and-conditions) go out of the room with it (`putAway()`). The world
  has them saved for its account or, without login, its [username](rooms.md#usernames) (`savedHero`), so nobody sees or
  gets them meanwhile. That [player](worlds.md#whose-hero-it-is) gets everything back at its next join (`giveBack()`) and
  stands at the checkpoint, in the zone where that is, with full health.
- In a training room nothing is kept: the items of a player that leaves lie where its hero last was
  (`dropAll()`).
- A player that only lost its connection stays in the room with everything for 60 s, and then
  [leaves](rooms.md#without-a-connection).
- A reset takes away what bosses have left and what conversations gave (every item that the map does not have,
  `takeNotOfMap()`), puts every item of the map back to its cell, also those of players that are away, and gives every hero the
  sword and no experience, attribute points, skill points or [facts](npcs.md#facts-and-conditions). Nothing is kept for anybody
  after it. A [world](worlds.md) that is saved or has several zones cannot be reset.
- With a database [all of this](worlds.md#what-is-saved) outlasts the rooms and the server: the place of
  every item on the ground, and the items, the equipped one, the checkpoint, the fires, the experience, the attributes, the skills
  and the facts of every hero.
