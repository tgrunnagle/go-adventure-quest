# Stamina, the dodge roll and the guard

> **Covers**: The stamina of heroes and what costs some, the roll, its i-frames, the guard of heroes and of
> shieldbearers and of Mother Osk, its break and the parry, the stagger, when and in which order attacks settle whether they hurt a hero, seen time and the hold, one thing at a time,
> the actions `dodge` and `guard`, the state keys `st`, `mst` and `act`, the event `actor_defended`.
>
> **Code**: [`stamina.go`](../../../backend/pkg/quest/stamina.go), [`roll.go`](../../../backend/pkg/quest/roll.go),
> [`guard.go`](../../../backend/pkg/quest/guard.go), [`hold.go`](../../../backend/pkg/quest/hold.go), [`rules.go`](../../../backend/pkg/quest/rules.go) and
> [`actor.go`](../../../backend/pkg/quest/actor.go) in `backend/pkg/quest/`
>
> **Related**: [The quest](quest.md), [Items](items.md), [WebSocket protocol](websocket.md),
> [Game engine of the client](../frontend/engine.md), [Game objects of the client](../frontend/objects.md)

Heroes have stamina, a roll and a guard, and of the enemies the [shieldbearer and Mother Osk](#the-guard-of-an-enemy) have stamina
and a guard. No enemy pays for its attacks, and the script of an enemy does not
look at the guard of a hero, only a hunter aims for how slowly the hero walks. `parseKinds()` refuses a hero without one of the three, a
`roll` in the entry of an enemy, and only one of `stamina` and `guard` there.
The engine knows nothing of them.

## Stamina

These are the numbers of a hero:

| Number | Value | In |
|---|---|---|
| Full stamina | 100, and 1 more for each point of [Constitution](progression.md#attributes), and then 6% more for each rank of [Deep Breath](progression.md#skills) | `stamina` of the hero in `kinds.json` |
| Comes back | 40 per second, from 800 ms after some was last spent | the same |
| An attack | 15 with a sword, 26 with a longsword, 38 with a greatsword, 46 with a mace, 12 with a bow | `stamina` of the weapon in `items.json` |
| An [active skill](progression.md#active-skills), but a [spell](spells.md#spells), which costs mana | 25 to 35, and 0.25% less for each point on its attribute | `skillTrees` and `activePerPoint` in `progression.json` |
| A roll | 25 | `roll` of the hero in `kinds.json` |
| A blocked blow | 1.5 for each point of its damage, and 6% less for each rank of [Bulwark](progression.md#skills) | `guard` of the hero in `kinds.json` |

- **The last bit buys one more move.** An attack, a roll or a skill other than a [spell](spells.md#spells) can start with any stamina above 0. One that costs
  more than is left takes what there is, and is as good as any other (`spend()`).
- It is paid as the wind-up or the roll begins, or the blow is blocked. Only that starts the pause of 800 ms again;
  walking does not.
- **Under the guard** none comes back, unless the kind has `underGuard` in its `stamina`, as the shieldbearer and Mother Osk. The time still counts for the pause, so once the guard is down stamina comes
  back at once, or after what is left of the pause (`lowerGuard()`).
- The actor keeps what it had left when it last spent some or raised its guard, and `stamina()` works out what it has now. So
  nothing adds up over the ticks, and uneven ticks give the same.
- Coming to life and a reset give all of it back (`live()`).

So a hero without [Deep Breath](progression.md#skills) and with every [attribute](progression.md#attributes) at 10 that strikes on and on with a sword is out of stamina after 7 blows, with a longsword after 4 and
with a bow after 9. An attack with a greatsword or a mace takes longer than the pause, so some is back before the next one, and it never has to stop. A skeleton takes 6 or 7 blows of a sword. A hero without stamina can still roll about every
820 ms and cast [spells](spells.md#spells), but does nothing else then.

## The roll

| From the start | The hero | Hurt by attacks |
|---|---|---|
| 0 to 300 ms (`iframesMs`) | moves at 270 px/s | no: the **i-frames**, which run from the [seen time](#seen-time) of the press |
| 300 to 400 ms (`movingMs`) | moves at 270 px/s | yes |
| 400 to 650 ms (`recoveryMs`) | stands | yes |

That is 108 px. Walking takes a hero 110 px in the same 650 ms, so rolling is no faster way to travel.

- **Direction.** The one of the action, in radians, from when it was pressed. The client works it out
  ([Input of the client](../frontend/input.md)): that of the held keys, or without any backwards, away from
  the aim. The rules do not look at the held keys.
- **Way.** The roll slides along walls and goes through everybody, as walking does (`roll()`).
- **Death** ends it, and nothing of it is left when the hero comes back.

## The guard

The guard of a hero is **up** while its button is held and the hero does nothing else (`updateGuard()`). It goes
down for an attack, a roll or a stagger, and up again after an attack or a roll if the button is still held. To raise it takes some stamina,
but it stays up without any. Under it the hero walks at 85 px/s (`speedPxPerSec`) and can turn.

It covers 1.2 rad to each side of where the hero looks (`halfArcRad`, `covers()`). For a blow that counts from
where the attacker stands, for a charge from where that was before the tick, for a bolt from where it was shot, for an [explosion](spells.md#explosions) from its centre,
and for a strike of a [chain](spells.md#the-chain) from the enemy struck before, or for the first from the hero.
`settleContact()` settles a blow that has reached an actor, by the guard as it was when the blow fell
([when an attack settles](#when-an-attack-settles)):

| The guard | The blow | Costs |
|---|---|---|
| is down, or does not cover it | does its harm | health |
| was raised in time to [parry](#the-parry) | is parried | nothing |
| holds | is **blocked**: no harm | 1.5 stamina per damage, and 6% less for each rank of [Bulwark](progression.md#skills) |
| costs more than is left | **breaks the guard** | all stamina, and health for what is missing: that divided by what a point of damage costs, 1.5 without Bulwark, rounded up |

`block()` takes the cost from `Actor.numbers()`, so a blow that has waited in its [hold](#the-hold) is paid by the rank that the hero has as it is settled.

For a hero with 100 stamina, which has its [Constitution](progression.md#attributes) at 10 and no skills:

| Blow | Costs | A full guard holds | The next one finds | and takes |
|---|---|---|---|---|
| Skeleton, 20 | 30 | 3 | 10 | 14 health |
| Archer, 15 | 22.5 | 4 | 10 | 9 health |
| Brute, 35 | 52.5 | 1 | 47.5 | 4 health |

A guard break staggers the hero for 800 ms (`breakMs`). Its stamina comes back at once, without the pause, and its
guard stays down until the button is pressed anew. A roll pressed in the last 250 ms of the stagger gets it
away from the next blow of a skeleton.

A blocked or parried bolt ends. A blocked charge goes on past the hero, which it does not touch again.

## The guard of an enemy

A **shieldbearer** and the boss **[Mother Osk](boss.md)** guard with the code of a hero's guard: the same arc of 1.2 rad to each side and 1.5 stamina per damage, the
same break and events. Their numbers are their `guard` and `stamina` in `kinds.json`:

| Number | Shieldbearer | Mother Osk |
|---|---|---|
| Speed under the guard | 80 px/s, its full speed | 50 px/s, of 70 |
| Full stamina | 100 | 140 |
| Comes back | 25 per second, from 800 ms after it last blocked, also under the guard | the same |
| Stagger at a guard break | 1500 ms, in which its stamina comes back at once | 2000 ms |

- **When it is up.** From the tick in which it became [engaged](enemies.md#controlled-enemies) on, or the next one if a blow did that, whenever it is not in an
  attack or a stagger (`wantsGuard()`). So it is down from the wind-up to the end of the recovery, on its way home and when
  it is dead. No input raises or lowers it.
- **The pause.** The guard has its time between two attacks: `pauseMs` of the kind, for a shieldbearer 1500 ms from the end of an attack,
  however it ended, or from when the enemy became engaged, to the next wind-up (`Actor.pause()`, `noteEngaged()`). It holds for a controlled
  enemy too, and a press of the attack in it waits as [any other](#one-thing-at-a-time). Of the other kinds only the [bosses](boss.md#numbers) have a pause, with a guard or without one.
- It never parries: `parseKinds()` refuses the numbers of a parry in its entry.

For blows of a hero with every [attribute](progression.md#attributes) at 10 and no skills, each of which [draws](items.md#weapons-and-attack-sets) the middle of its range, on a shieldbearer:

| Blow from the front | Costs | A full guard holds | The next one finds | and takes |
|---|---|---|---|---|
| Sword, 25 | 37.5 | 2 | 25 | 9 health |
| Bow, 15 | 22.5 | 4 | 10 | 9 health |

A sword draws 22–28, so a full guard holds 2 blows, and a third one only if all three draw 22. A bow draws 12–18, so it holds 3 to 5.

Three blows of a sword take 940 ms, so they fit in one pause, and cost the hero 45 stamina. A blow in its back, or in the
1300 ms of its attack, does full damage. A [parry](#the-parry) of its blow staggers it.

The guard of Mother Osk holds 3 blows of a sword in the middle of its range, 6 of a bow and 1 of a [greatsword or a mace](items.md#weapons-and-attack-sets), and the next one breaks it.

## The parry

A blow that a guard meets within 160 ms (`parryMs`) of the press of its button is parried. It costs nothing, and staggers
the attacker for 1.5 s (`parryStaggerMs`), which ends its attack: a charge stops where it is by then. Who shot a parried bolt is
not staggered. The attack still hurts others that it reaches.

- The time runs from the [seen time](#seen-time) of the press, also if the guard has to wait for the end of an attack, a roll or a stagger. The
  guard has to be up as the blow falls.
- **No mashing.** A press parries only if the one before it was at least 500 ms (`parryEveryMs`) earlier, whether that
  one parried or not (`holdGuard()`). Both count by their seen times.
- A guard that comes up again after an attack or a roll does not parry, nor does one that a client
  [presses again](#the-action-guard) after a lost connection.

## The stagger

`stagger()` ends all that an actor does. It stands, does not turn, and can neither attack, roll nor guard until
the time is over. A new stagger lasts for its own time from then on, but never ends the one before earlier. Blows hurt it. `Actor.doing` is `stagger`, so [presses
wait](#one-thing-at-a-time) as in an attack. An enemy, whether scripted or
[controlled](enemies.md#controlled-enemies), keeps its target and then goes on.

A parry, a guard break and the skill [Bash](progression.md#active-skills) stagger. Bash does so for 600 ms, and only whom it harms: not
who blocks it.

## One thing at a time

An actor does one thing at a time, an attack, of its weapon or of a skill, a roll or a stagger: `Actor.doing` is the part of it that runs, and
`doingUntil` its one end. `swing()` and `act()` are read from it, so `sw` and `act` are never both set. While
it runs the actor does not turn. An attack and a roll do not cancel each other, but a stagger ends both.

- **A press** of an attack, a [skill](progression.md#the-action-skill) or a roll that cannot begin, because something runs, there is no stamina or too little [mana](spells.md#mana), an
  enemy is in its [pause](#the-guard-of-an-enemy), or a skill is in its cooldown or has the wrong weapon, waits for 250 ms (`pressBuffer`) from its [seen time](#seen-time) and is then forgotten. Of all these the one pressed last counts
  (`Actor.pressed`, `startPressed()`).
- **An action with an [item](items.md#actions)** waits for the end of an attack, a roll or a stagger however long that
  takes, and then goes before the press. A roll or a guard does not take its place, and under a guard it is done at
  once.
- **The guard** does not wait as a press does: it comes up as soon as the hero is free, if its button is still
  held.

## When an attack settles

Each attack reaches each hero at most once, as it first touches it:

- A **sweep** has one tick.
- A **charge** notes whom it has touched (`Actor.trampled`). It does not hurt later in the same charge a hero that
  was in its i-frames as it reached it, that blocked it, or that [stepped out of its lane](#a-step-out-of-the-way).
- A **bolt** flies on through a hero in its i-frames, or one that has [stepped aside](#a-step-out-of-the-way) (`Bolt.passed`), and can hit another one behind it.

`touch()` settles a blow on an enemy at once. A blow on a hero waits for the [hold](#the-hold) of that hero.

**Several blows in one tick** fall in the order in which their attackers came to the room, bolts among them
(`fall()`). So a guard meets the second one with what the first has left. Nobody dies before all of the tick have
settled.

## Seen time

A page shows a blow later than it falls, and what its player does about it reaches the server later still. So every
input can say its **seen time**, `seenMs`: the sim time that the page showed as the player pressed
([WebSocket](websocket.md#websocket-protocol)). `Actor.seenTime()` takes it as the time of the press, but never as later
than now nor as more than 200 ms ago (`maxDelay`). So nobody gains by a wrong one more than those 200 ms.

| Counts from the seen time | Counts from the arrival |
|---|---|
| The i-frames of a roll | The roll itself, which is played in full: its way, its 650 ms and its stamina |
| The guard, and the 160 ms of a parry | Letting go of the guard |
| The 500 ms between two presses that can parry | Attacks and skills, walking (but for [a step out of the way](#a-step-out-of-the-way)), turning and items |
| The 250 ms for which a press waits | A press with `isRepeat` |

Neither i-frames nor a guard begin before the hero was free for them (`sinceFree()`): not in an attack, a roll or a
stagger, nor without stamina. The time of a parry does not wait for that. A roll or a guard with a seen time begins as it arrives and not with the next tick,
so that a press counts whose release comes right behind it.

An input without `seenMs` counts from its arrival, and says nothing about the hold. So do all inputs in a training
room, which every stepped room is: `ParseAction()` drops the field there, and training runs as if it did not exist.
For an enemy `Actor.seenTime()` ignores it.

## The hold

The **hold** of a hero is how long a blow that touches it waits before it is settled, so that a defence that was in time
on the page has arrived (`Actor.hold()`). It is the longest delay, arrival less seen time, of its last ten inputs and of all
those of the last 5 s, plus a tick of 20 ms, and at most 200 ms. Before the first input with a seen time it is 0, and a blow is settled as
it falls. Beside the server it is about 20 to 60 ms. Each hero has its own, so a sweep on two heroes can
hurt them at different times.

- **By what counts.** `contact` keeps when the blow fell and where it came from, and `defences` what the hero has done
  since: i-frames, times with the guard up, times of a parry, stamina spent. The blow is settled by what the hero did as it fell. Only
  the direction of the guard and a [step out of the way](#a-step-out-of-the-way) are those of the settlement, since they arrive late too.
- **Order.** The time to settle is fixed as the blow falls, but never before that of an earlier one on the same hero. So blows settle
  in the order in which they fell, also when the hold gets shorter.
- **Once.** The blow is settled also if its attacker has died or is staggered meanwhile. It is dropped if the hero dies or
  leaves, also into another [zone](zones.md#passages), and by a reset (`dropUnsettled()`).
- **The attacker** goes on until then. A parry staggers it from the settlement on. So `parseKinds()` refuses an enemy
  whose recovery is shorter than 250 ms (`minRecovery`), which could begin the next attack before.
- **A bolt** waits where it touched the hero, with a `dx` and `dy` of 0, and touches nobody else. Then it ends, or flies on past
  a hero in its i-frames, one that has stepped aside or one that is gone.
- **A guard break or a death** ends what the hero has begun since the blow fell. The stagger of a break runs from the
  fall, so 150 ms later it lasts 650 ms more. The stamina for what it ends is lost and comes back from the settlement on, and a blow that the
  hero has struck meanwhile stays. Stamina that the hero has spent on a move since the fall does not break the guard (`spentSince()`).

A delay of more than 200 ms is not made up for: with 300 ms a defence has to be 100 ms earlier on the page.

## A step out of the way

A blow hurts a hero only if it reached the hero as it fell, and would also reach it where it is when the blow is settled
(`hasLeft()`). So a player who walks out of the way in time on the page is not hurt, though the step arrives after the
blow. A step into a blow never adds one. Both go by the attacker as it was when the blow fell.

| Attack | The hero has left it |
|---|---|
| Sweep | With its whole [footprint](../README.md#glossary) out of the [sector](quest.md#attack-mechanics) that the sweep covers, or with a wall between |
| Bolt | More than 19 px to the side of its way: 5 of the bolt and 14 of the hero |
| Charge | More than 36 px to the side of its way: 22 of the brute and 14 of the hero |

Who flees straight ahead of a bolt or a charge stays in its way, however far that is. A bolt flies on past a hero that has left.

`settleContact()` looks at the defences in this order: a roll, a parry, a step, a block. So a step back under the guard takes
nothing from a parry, and one out of the way saves the stamina of a block. Without a hold, as in every training room, there is
no time for a step.

## The action `dodge`

`{"type": "dodge", "direction": <radians>}`, in the message `Action` of the [WebSocket](websocket.md) and in the
actions of the HTTP APIs. It does nothing for a hero that is dead. `ParseAction()` refuses it for an enemy as an
invalid action, so it does not make the enemy a [controlled](enemies.md#controlled-enemies) one. The key `SPACE` of
the API is the attack, whatever the client does with the space bar.

## The action `guard`

`{"type": "guard", "isDown": true}` presses the button of the guard, and `false` lets go of it. Pressing it does
nothing for a hero that is dead, but a guard that was held before the death is up again after it. As with `dodge`,
an enemy cannot do it.

The server lets go of the button when the connection of the player is lost (`EventInputReleased`). A client whose player
still holds it after a rejoin sends the press with `"isRepeat": true`: that raises the guard without a parry, and does
not count as a press for the next one. After a guard break it does nothing (`Actor.guardBroken`) until the player has
let go of the button or pressed it.

## State keys and event

| Key | Meaning |
|-----|---------|
| `st` | Heroes, shieldbearers and Mother Osk: its stamina, a whole number, rounded up: 0 means that neither an attack nor a roll of a hero can start |
| `mst` | Heroes, shieldbearers and Mother Osk: its full stamina |
| `act` | What an actor does besides attacks: `roll` or `recover` (the parts of a roll), `guard` while its guard is up, `stagger`, or empty. An enemy has only `stagger` or empty, and a shieldbearer and Mother Osk also `guard` |
| `endMs` | The sim time in ms at which the part of an attack or a roll, or the stagger, that an actor is in ends. 0 without one, and in the `strike` of a charge, which ends at a wall |
| `partMs` | How long that part takes in all, in ms. 0 whenever `endMs` is, and also in a stagger, which can be cut or made longer |

Every actor has the last two (`Actor.endMs()`, `Actor.partMs()` in [moves.go](../../../backend/pkg/quest/moves.go)). They change only with the part, or when a stagger gets another end. So
whoever comes into view of an attack knows how much of it is over. An attack keeps both when its hero gains a level, moves a point or gets an item meanwhile.
For a hero, `wait` is the press that waits for `endMs` ([the numbers](../frontend/prediction.md#the-numbers)).
[bot2](../bot/quest-training.md#observation) leaves all of these keys out of what an enemy observes.

`actor_defended` says how a guard met a blow, once for each blow and whoever guards: `objectID` and place `x`, `y` of
that one, `attackerID`, and `how`, one of `block`, `parry` and `break`. After a break an `actor_hit` with the health lost
follows.
