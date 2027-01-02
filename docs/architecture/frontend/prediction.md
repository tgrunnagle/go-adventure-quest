# Prediction of the own hero

> **Covers**: How the page shows what its player's hero does before the server has answered: what it predicts, the
> numbers of the inputs, the replay from each state, and the correction.
>
> **Code**: [`frontend/public/Prediction.js`](../../../frontend/public/Prediction.js),
> [`frontend/public/Movement.js`](../../../frontend/public/Movement.js),
> [`backend/pkg/quest/moves.go`](../../../backend/pkg/quest/moves.go)
>
> **Related**: [Game engine and state](engine.md), [Game objects](objects.md), [API client and WebSocket
> communication](protocol.md), [The quest](../backend/quest.md), [Stamina, the dodge roll and the
> guard](../backend/defence.md)

## What is predicted

Only the hero of this page's player, and of it only the place and the pose:

| Predicted | Shown as the server says |
|---|---|
| Walking, slower with the guard up | Blows, health, stamina and mana |
| The roll and the standing after it | Staggers, guard breaks and deaths |
| Standing still in an attack or an [active skill](../backend/progression.md#active-skills) | Bolts, items, and everybody else |
| The poses of these (`sw`, `atk`, `act`, the direction in an attack or a roll) | The sounds of these |

The camera, the aim and the place where the hero is drawn all come from `HeroGameObject.interpPosition()`, which asks
`Prediction.at()`. `shown` is the state that it is drawn with; `serverState` stays what the server sent.

Nothing is predicted in a training room, whose sim clock may go faster and which alone has spectators, and when the numbers in the state
are not those of this page, as if the player has the game open twice. The hero is then drawn like [the others](objects.md#gameobject-classes-game_objects).

## The numbers

**Inputs.** The messages for what moves a hero (`Key`, `Click`, `dodge`, `skill` and `guard`) go out through `sendMove()` in
GameModule.js with a number `n`, from 1 after each rejoin, and `Prediction.note()` remembers each with its time. When the hero goes
into [another zone](protocol.md#into-another-zone) the numbers go on instead: an input that was on its way arrives there with its old one. An
aim or an action with an item has none.

**Answers.** The state of a hero says how far the server is. These keys change with inputs and moves, not with every tick, and the two of the end are of every actor:

| Key | Meaning |
|---|---|
| `ack` | The number of the newest input that has arrived, 0 before the first |
| `ackMs` | The sim time of the tick that applied it |
| `endMs` | The sim time at which the part of an attack or a roll, or the stagger, that the hero is in ends, or 0 |
| `partMs` | How long that part takes in all, or 0 ([when](../backend/defence.md#state-keys-and-event)) |
| `wait` | The number of the press that waits for that end, for stamina or mana, or for a cooldown, or 0. It is 0 too for one that will be forgotten before |

An input without `n` counts as any other. One whose `n` is not a whole number from 1, or not higher than the last, counts too, but is
not acknowledged. A rejoin and a reset set `ack`, `ackMs` and `wait` to 0 (`Actor.forgetNumbers()`).

**Rules.** The page has one number of its own for how a hero moves: the tick, `TICK_MS` in Prediction.js, a copy of `DefaultTickInterval`
in [game_room.go](../../../backend/pkg/engine/server/game_room.go) that has to change with it. The others come from the server. `RejoinGameResponse` brings them as `moves`
(`Moves` in moves.go): the speeds of the walk and under the guard, the speed and the times of the roll, how long a press
waits, and how far back it can count. (It also has the times of each attack set and active skill, which this page does not read.) What a page does with them is a copy of the rules in
`PredictedHero`, so a change of `rules.move()`, `rules.roll()`, `startPressed()`, `advanceSwing()`, `advanceAct()` or `updateGuard()` needs the
same change there.

**The times of an attack** depend on the weapon, and come with the state of the hero as [`times`](../backend/items.md#weapons-and-attack-sets) (`parseTimes()` in
Progression.js). The page looks up the weapon, or `<weapon>+<skill>`, when a press begins (`timesOf()`), and begins nothing without an entry. So it needs to know neither the weapon nor the skill by its ID.
`at()` gives the [clip](objects.md#clips-animationjs) of the own hero the `endMs`, in the time of the page, and the `partMs` of what it predicts.
An attack keeps the times that it began with, also when `times` changes in it or loses its entry (`Prediction.attack`).

**A change of weapon** is not in the state before the server has answered. So `wantWeapon()` notes each weapon that the player asks for, with Q or in the inventory, and an
attack that begins after that has its times (`weaponAt()`), until a state shows the weapon. The server does not say when it refuses, so after `WEAPON_WANTED_MS`
(1.2 s) the weapon in hand counts again. To drop the weapon in hand asks for the sword. To pick up or to drop something else ends the wait too, as on the server a newer action replaces the one that waits.

## The replay

With each new state of the hero, `Prediction.setState()` starts from the place that it says and plays the inputs that the server did not
have yet, each at the time at which its player pressed. Between two states `at()` goes on from there.

- **Which time a state has.** The input `ack` tells: the page knows when it was pressed, and the server when it was applied.
  A tick moves a hero for the time before it, so the state of a sim time `t` is that of the page's time
  *press + `t` - `ackMs` + a tick of 20 ms*. So the page is ahead of the state by a round trip, however long that is.
- **What the server knows already.** `acknowledge()` keeps the keys that are held, the button of the guard and the last
  presses up to `ack`. A blow that breaks the guard lets go of
  its button, but not of a press in the stagger after it. The state itself says whether the guard is up, what the hero is in and until when, and `wait` which press still counts.
- **A press that waits** counts from its [seen time](../backend/defence.md#seen-time), as on the server. So with a round trip of
  150 ms an attack that is pressed more than 100 ms before the end of the one before is forgotten, on both sides.
- **What cannot begin** does not: an attack, a skill or a roll of a dead hero, of one without stamina, or of one in another move. A spell needs its whole mana instead (`hasManaFor()`), less what the
  spells cost that the page has begun since the state. What comes back meanwhile is not predicted. Nor does a skill
  without a rank (`skills`), with the wrong weapon, which `times` has no entry for, or in its cooldown (`cd`, or for one that the page has begun what `times` says). The stamina that a move costs is
  not predicted. If the server refuses one after all, the correction takes it back.
- **Walls.** `Solids.slide()` in Movement.js is the counterpart of `Solids.Slide()` on the
  [server](../backend/physics.md#movement-seen-from-above), over the blocks and the closed [gates](../backend/zones.md#gates) that the page holds.

## The correction

When a new state gives another place than the page would draw, the hero does not jump there. The page draws it off by the difference, which fades
to nothing within 150 ms (`CORRECTION_MS`). Each difference fades by itself, so one that comes later does not delay it.

The hero is at its place at once if that is more than 60 px off (`MAX_CORRECTION_PX`), at its return to life, after a reset, and
when it is there again after an update without it. A reset shows as an `ack` that goes back, or as one that is 0 while the server's place has changed since the
state before, which was not in a roll.

- **Order.** Only a state newer than the ones before gets here ([order of updates](protocol.md#order-of-updates)). One that is
  missing changes nothing, as each stands for itself.
- **Without news.** A hero that walks goes on for a second at most after the last state or the first unanswered input
  (`MAX_AHEAD_MS`).
- **A lost connection.** `stop()` puts the hero where the newest state says. After the rejoin `start()` begins the numbers anew.
- **Another zone.** `leave()` drops the hero and all inputs, and the prediction begins with its first state there.

## Tests

- [slide_cases.json](../../../backend/pkg/engine/movement/testdata/slide_cases.json) has moves among walls that `TestSlide_SharedCases` and
  [movement.test.mjs](../../../frontend/tests/movement.test.mjs) both check. `UPDATE_SLIDE_CASES=1` writes the results of the server into it.
- [recorded_moves.json](../../../backend/pkg/quest/testdata/recorded_moves.json) has heroes that moved by the rules, with their inputs, which
  [prediction.test.mjs](../../../frontend/tests/prediction.test.mjs) replays. `TestMoves_Recorded` fails when the rules do something else
  than the file says, and `UPDATE_RECORDED_MOVES=1` writes it anew.
- [latency.spec.js](../../../test/e2e/latency.spec.js) plays with a round trip of 150 ms: the hero walks and rolls within 50 ms of the press,
  it never jumps on a walk of 10 s, and a roll in the last moment on the page is in time, so the clocks of the page and the server agree. The rules
  for other late defences are in [hold_test.go](../../../backend/pkg/quest/hold_test.go).
