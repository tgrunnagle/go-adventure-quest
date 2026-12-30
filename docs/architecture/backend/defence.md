# Stamina, the dodge roll and the guard

> **Covers**: The stamina of heroes and what costs some, the roll, its i-frames, the guard of heroes and of
> shieldbearers, its break and the parry, the stagger, when and in which order attacks settle whether they hurt a hero, one thing at a time,
> the actions `dodge` and `guard`, the state keys `st`, `mst` and `act`, the event `actor_defended`.
>
> **Code**: [`stamina.go`](../../../backend/pkg/quest/stamina.go), [`roll.go`](../../../backend/pkg/quest/roll.go),
> [`guard.go`](../../../backend/pkg/quest/guard.go), [`rules.go`](../../../backend/pkg/quest/rules.go) and
> [`actor.go`](../../../backend/pkg/quest/actor.go) in `backend/pkg/quest/`
>
> **Related**: [The quest](quest.md), [Items](items.md), [WebSocket protocol](websocket.md),
> [Game engine of the client](../frontend/engine.md), [Game objects of the client](../frontend/objects.md)

Heroes have stamina, a roll and a guard, and of the enemies the [shieldbearer](#the-guard-of-an-enemy) has stamina
and a guard. No enemy pays for its attacks, and the script of an enemy does not
look at the guard of a hero, only a hunter aims for how slowly the hero walks. `parseKinds()` refuses a hero without one of the three, a
`roll` in the entry of an enemy, and only one of `stamina` and `guard` there.
The engine knows nothing of them.

## Stamina

These are the numbers of a hero:

| Number | Value | In |
|---|---|---|
| Full stamina | 100 | `stamina` of the hero in `kinds.json` |
| Comes back | 40 per second, from 800 ms after some was last spent | the same |
| An attack | 15 with a sword, 20 with a longsword, 12 with a bow | `stamina` of the weapon in `items.json` |
| A roll | 25 | `roll` of the hero in `kinds.json` |
| A blocked blow | 1.5 for each point of its damage | `guard` of the hero in `kinds.json` |

- **The last bit buys one more move.** An attack or a roll can start with any stamina above 0. One that costs
  more than is left takes what there is, and is as good as any other (`spend()`).
- It is paid as the wind-up or the roll begins, or the blow is blocked. Only that starts the pause of 800 ms again;
  walking does not.
- **Under the guard** none comes back, unless the kind has `underGuard` in its `stamina`, as the shieldbearer. The time still counts for the pause, so once the guard is down stamina comes
  back at once, or after what is left of the pause (`lowerGuard()`).
- The actor keeps what it had left when it last spent some or raised its guard, and `stamina()` works out what it has now. So
  nothing adds up over the ticks, and uneven ticks give the same.
- Coming to life and a reset give all of it back (`live()`).

So a hero that strikes on and on with a sword is out of stamina after 7 blows, with a longsword after 5 and
with a bow after 9. A skeleton takes 6 blows of a sword. A hero without stamina can still roll about every
820 ms, but does nothing else then.

## The roll

| From the start | The hero | Hurt by attacks |
|---|---|---|
| 0 to 300 ms (`iframesMs`) | moves at 270 px/s | no: the **i-frames** |
| 300 to 400 ms (`movingMs`) | moves at 270 px/s | yes |
| 400 to 650 ms (`recoveryMs`) | stands | yes |

That is 108 px. Walking takes a hero 110 px in the same 650 ms, so rolling is no faster way to travel.

- **Direction.** The one of the action, in radians, from when it was pressed. The client works it out
  ([Game engine](../frontend/engine.md)): that of the held keys, or without any backwards, away from
  the aim. The rules do not look at the held keys.
- **Way.** The roll slides along walls and goes through everybody, as walking does (`roll()`).
- **Death** ends it, and nothing of it is left when the hero comes back.

## The guard

The guard of a hero is **up** while its button is held and the hero does nothing else (`updateGuard()`). It goes
down for an attack, a roll or a stagger, and up again after an attack or a roll if the button is still held. To raise it takes some stamina,
but it stays up without any. Under it the hero walks at 85 px/s (`speedPxPerSec`) and can turn.

It covers 1.2 rad to each side of where the hero looks (`halfArcRad`, `guards()`). For a blow that counts from
where the attacker stands, for a charge from where that was before the tick, and for a bolt from where it was shot.
`land()` settles a blow that reaches an actor:

| The guard | The blow | Costs |
|---|---|---|
| is down, or does not cover it | does its harm | health |
| was raised in time to [parry](#the-parry) | is parried | nothing |
| holds | is **blocked**: no harm | 1.5 stamina per damage |
| costs more than is left | **breaks the guard** | all stamina, and health for what is missing: that divided by 1.5, rounded up |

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

A **shieldbearer** guards with the code of a hero's guard: the same arc of 1.2 rad to each side and 1.5 stamina per damage, the
same break and events. Its numbers are its `guard` and `stamina` in `kinds.json`:

| Number | Value |
|---|---|
| Speed under the guard | 80 px/s, its full speed |
| Full stamina | 100 |
| Comes back | 25 per second, from 800 ms after it last blocked, also under the guard |
| Stagger at a guard break | 1500 ms, in which its stamina comes back at once |

- **When it is up.** From the tick in which it became [engaged](quest.md#controlled-enemies) on, or the next one if a blow did that, whenever it is not in an
  attack or a stagger (`wantsGuard()`). So it is down from the wind-up to the end of the recovery, on its way home and when
  it is dead. No input raises or lowers it.
- **The pause.** The guard has its time between two attacks: `pauseMs` of the kind, 1500 ms from the end of an attack,
  however it ended, or from when the enemy became engaged, to the next wind-up (`Actor.pause()`, `noteEngaged()`). It holds for a controlled
  enemy too, and a press of the attack in it waits as [any other](#one-thing-at-a-time). Other kinds have a pause of 0.
- It never parries: `parseKinds()` refuses the numbers of a parry in its entry.

| Blow from the front | Costs | A full guard holds | The next one finds | and takes |
|---|---|---|---|---|
| Sword, 25 | 37.5 | 2 | 25 | 9 health |
| Bow, 15 | 22.5 | 4 | 10 | 9 health |

Three blows of a sword take 940 ms, so they fit in one pause, and cost the hero 45 stamina. A blow in its back, or in the
1300 ms of its attack, does full damage. A [parry](#the-parry) of its blow staggers it.

## The parry

A blow that a guard meets within 160 ms (`parryMs`) of the press of its button is parried. It costs nothing, and staggers
the attacker for 1.5 s (`parryStaggerMs`), which ends its attack: a charge stops where it is. Who shot a parried bolt is
not staggered. The attack still hurts others that it reaches.

- The time runs from the press, also if the guard has to wait for the end of an attack, a roll or a stagger. The
  guard has to be up as the blow falls.
- **No mashing.** A press parries only if the one before it was at least 500 ms (`parryEveryMs`) earlier, whether that
  one parried or not (`holdGuard()`).
- A guard that comes up again after an attack or a roll does not parry, nor does one that a client
  [presses again](#the-action-guard) after a lost connection.

## The stagger

`stagger()` ends all that an actor does. It stands, does not turn, and can neither attack, roll nor guard until
the time is over; a new stagger begins its time anew. Blows hurt it. `Actor.doing` is `stagger`, so [presses
wait](#one-thing-at-a-time) as in an attack. An enemy, whether scripted or
[controlled](quest.md#controlled-enemies), keeps its target and then goes on.

## One thing at a time

An actor does one thing at a time, an attack, a roll or a stagger: `Actor.doing` is the part of it that runs, and
`doingUntil` its one end. `swing()` and `act()` are read from it, so `sw` and `act` are never both set. While
it runs the actor does not turn. An attack and a roll do not cancel each other, but a stagger ends both.

- **A press** of an attack or a roll that cannot begin, because something runs, there is no stamina or an
  enemy is in its [pause](#the-guard-of-an-enemy), waits for 250 ms (`pressBuffer`) and is then forgotten. Of an attack and a roll the one pressed last counts
  (`Actor.pressed`, `startPressed()`).
- **An action with an [item](items.md#actions)** waits for the end of an attack, a roll or a stagger however long that
  takes, and then goes before the press. A roll or a guard does not take its place, and under a guard it is done at
  once.
- **The guard** does not wait as a press does: it comes up as soon as the hero is free, if its button is still
  held.

## When an attack settles

`evades()` says whether a hero is in its i-frames. Each attack settles once for each hero whether it hurts it,
as it first touches it:

- A **sweep** has one tick.
- A **charge** notes whom it has touched (`Actor.trampled`). It does not hurt later in the same charge a hero that
  was in its i-frames as it reached it, or that blocked it.
- A **bolt** flies on through a hero in its i-frames (`Bolt.passed`) and can hit another one behind it.

**Several blows in one tick** settle in the order in which their attackers came to the room, bolts among them
(`settle()`). So a guard meets the second one with what the first has left. Nobody dies before all have settled.

## The action `dodge`

`{"type": "dodge", "direction": <radians>}`, in the message `Action` of the [WebSocket](websocket.md) and in the
actions of the HTTP APIs. It does nothing for a hero that is dead. `ParseAction()` refuses it for an enemy as an
invalid action, so it does not make the enemy a [controlled](quest.md#controlled-enemies) one. The key `SPACE` of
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
| `st` | Heroes and shieldbearers: its stamina, a whole number, rounded up: 0 means that neither an attack nor a roll of a hero can start |
| `mst` | Heroes and shieldbearers: its full stamina |
| `act` | What an actor does besides attacks: `roll` or `recover` (the parts of a roll), `guard` while its guard is up, `stagger`, or empty. An enemy has only `stagger` or empty, and a shieldbearer also `guard` |

[bot2](../bot/quest-training.md#observation) leaves them out of what an enemy observes.

`actor_defended` says how a guard met a blow, once for each blow and whoever guards: `objectID` and place `x`, `y` of
that one, `attackerID`, and `how`, one of `block`, `parry` and `break`. After a break an `actor_hit` with the health lost
follows.
