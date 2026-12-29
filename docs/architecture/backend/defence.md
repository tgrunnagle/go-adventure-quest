# Stamina and the dodge roll

> **Covers**: The stamina of heroes and what costs some, the roll, its i-frames, when an attack settles
> whether it hurts a hero, one thing at a time, the action `dodge`, the state keys `st`, `mst` and `act`.
>
> **Code**: [`stamina.go`](../../../backend/pkg/quest/stamina.go), [`roll.go`](../../../backend/pkg/quest/roll.go) and
> [`actor.go`](../../../backend/pkg/quest/actor.go) in `backend/pkg/quest/`
>
> **Related**: [The quest](quest.md), [Items](items.md), [WebSocket protocol](websocket.md),
> [Game engine of the client](../frontend/engine.md), [Game objects of the client](../frontend/objects.md)

Only heroes have stamina and roll. An enemy pays nothing for its attacks, and its script takes no notice of
either. `parseKinds()` refuses `stamina` and `roll` in the entry of an enemy, and a hero without them. The engine
knows nothing of them.

## Stamina

| Number | Value | In |
|---|---|---|
| Full stamina | 100 | `stamina` of the hero in `kinds.json` |
| Comes back | 40 per second, from 800 ms after some was last spent | the same |
| An attack | 15 with a sword, 20 with a longsword, 12 with a bow | `stamina` of the weapon in `items.json` |
| A roll | 25 | `roll` of the hero in `kinds.json` |

- **The last bit buys one more move.** An attack or a roll can start with any stamina above 0. One that costs
  more than is left takes what there is, and is as good as any other (`spend()`).
- It is paid as the wind-up or the roll begins. Only that starts the pause of 800 ms again; walking does not.
- The actor keeps what it had left when it last spent some, and `stamina()` works out what it has now. So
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

## One thing at a time

An actor does one thing at a time, an attack or a roll: `Actor.doing` is the part of it that runs, and
`doingUntil` its one end. `swing()` and `act()` are read from it, so `sw` and `act` are never both set. While
it runs the actor does not turn, and neither cancels the other.

- **A press** of an attack or a roll that cannot begin, because something runs or there is no stamina, waits
  for 250 ms (`pressBuffer`) and is then forgotten. Of an attack and a roll the one pressed last counts
  (`Actor.pressed`, `startPressed()`).
- **An action with an [item](items.md#actions)** waits for the end of an attack or a roll however long that
  takes, and then goes before the press. A roll does not take its place.

## When an attack settles

`evades()` says whether a hero is in its i-frames. Each attack settles once for each hero whether it hurts it,
as it first touches it:

- A **sweep** has one tick.
- A **charge** notes whom it has touched (`Actor.trampled`). It does not hurt later in the same charge a hero that
  was in its i-frames as it reached it.
- A **bolt** flies on through a hero in its i-frames (`Bolt.passed`) and can hit another one behind it.

## The action `dodge`

`{"type": "dodge", "direction": <radians>}`, in the message `Action` of the [WebSocket](websocket.md) and in the
actions of the HTTP APIs. It does nothing for a hero that is dead. `ParseAction()` refuses it for an enemy as an
invalid action, so it does not make the enemy a [controlled](quest.md#controlled-enemies) one. The key `SPACE` of
the API is the attack, whatever the client does with the space bar.

## State keys

Heroes only:

| Key | Meaning |
|-----|---------|
| `st` | Its stamina, a whole number, rounded up: 0 means that neither an attack nor a roll can start |
| `mst` | Its full stamina |
| `act` | The part of its roll: `roll`, `recover`, or empty |

[bot2](../bot/quest-training.md#observation) leaves them out of what an enemy observes.
