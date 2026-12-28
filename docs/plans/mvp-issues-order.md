# Order of the MVP issues

Which issues lead to a first version to play with friends, what each one needs, and which can be
built at the same time. The issues hold the scope and the acceptance criteria, and
[the port plan](port-from-go-towerfall.md) the reasons behind them. Written on 2026-12-28, when #21
had landed and #22 was in progress. GitHub has the current state.

The parents #20, #25, #30, #36 and #40 group the issues below and need no PR of their own.

## Suggested order

Two lanes, with one PR in each at a time. A round is a step in the order, not an amount of time.

| Round | Lane A | Lane B |
| --- | --- | --- |
| 1 | #22 Train enemies | #26 Weapons and inventory |
| 2 | #23 Live control of enemies | #26, if it needs longer |
| 3 | #27 Remove the archery from bot2 | |
| 4 | #28 Remove the archery from the server and the client | nothing beside it |
| 5 | #37 A username keeps its hero | #31 Stamina and dodge roll |
| 6 | #38 Worlds in Postgres | #32 Block and parry |
| 7 | #39 Worlds in the lobby | #33 Shieldbearer |
| 8 | #41 Login | #34 Late defences count |
| 9 | #42 Heroes belong to accounts | #35 Prediction of the own movement |

Lane A is the longest chain, so a third lane would not end sooner. From round 5 on the lanes do not
wait for each other: the rounds only show what is likely to be built side by side.

## Dependencies

A solid arrow is a real need: the issue builds on what the other adds. A dashed one is only the
order that avoids conflicts.

```mermaid
flowchart LR
    22 --> 23 --> 27 --> 28
    22 --> 26 --> 28
    26 -.-> 27
    28 -.-> 37
    26 --> 37 --> 38 --> 39 --> 41 --> 42
    28 --> 31 --> 32 --> 34 --> 35
    26 --> 31
    32 --> 33 -.-> 34
```

| Issue | Needs | Why |
| --- | --- | --- |
| [#22](https://github.com/tgrunnagle/go-adventure-quest/issues/22) | #21 (landed) | The kinds of enemies, their attacks and the arena |
| [#23](https://github.com/tgrunnagle/go-adventure-quest/issues/23) | #22 | Enemies that can be controlled, and a model to ship |
| [#26](https://github.com/tgrunnagle/go-adventure-quest/issues/26) | #22 | It changes the bot2 code that #22 adds. It does not need #23 |
| [#27](https://github.com/tgrunnagle/go-adventure-quest/issues/27) | #23, and #26 for the order | It takes the archery out of the Bot Service that #23 extends |
| [#28](https://github.com/tgrunnagle/go-adventure-quest/issues/28) | #26, #27 | Heroes have a ranged attack, and bot2 no longer plays the archery |
| [#37](https://github.com/tgrunnagle/go-adventure-quest/issues/37) | #26, and #28 for the order | Items to keep. #28 rewrites many of the server's tests that #37 touches |
| [#38](https://github.com/tgrunnagle/go-adventure-quest/issues/38) | #37 | What is saved belongs to a username |
| [#39](https://github.com/tgrunnagle/go-adventure-quest/issues/39) | #38 | It lists saved worlds and goes back into them |
| [#41](https://github.com/tgrunnagle/go-adventure-quest/issues/41) | #39 | Login has to cover the list of worlds and the way back |
| [#42](https://github.com/tgrunnagle/go-adventure-quest/issues/42) | #41 | Accounts, and the saved worlds of #38 |
| [#31](https://github.com/tgrunnagle/go-adventure-quest/issues/31) | #26, #28 | Costs for each weapon, the message `Action`, and the keys that the archery used |
| [#32](https://github.com/tgrunnagle/go-adventure-quest/issues/32) | #31 | A guard costs stamina |
| [#33](https://github.com/tgrunnagle/go-adventure-quest/issues/33) | #32 | The enemy uses the guard of heroes |
| [#34](https://github.com/tgrunnagle/go-adventure-quest/issues/34) | #32, and #33 for the order | It settles rolls, blocks and parries later. It does not need the shieldbearer |
| [#35](https://github.com/tgrunnagle/go-adventure-quest/issues/35) | #34 | A step out of the way counts by the hold that #34 adds |

## Working on both lanes

- **#26 beside #22 and #23**: #26 can start now and lands after #22. #23 and #26 land in either
  order. The one that lands second does the checks that need both, as its issue says.
- **#28 alone**: it rewrites about 30 test files of the server and much of the client. Starting #31
  before it would mean two meanings of Space on the page, one for each game.
- **#33 and #34 one after the other**: both change how a blow is settled. #33 can move to any place
  after #32, also to the end.
- **Combat beside worlds and login**: they meet in `backend/pkg/quest/rules.go`,
  `frontend/public/GameModule.js` and the code for rejoining. Merge `main` into the other lane's
  branch after each PR that lands.
- **After #41** the usual browser tests need a deployment without login: `task compose LOGIN=false`.
- **On one machine**: do not run the full training of #22 or the time measurement of #23 (its AC2.6)
  during the other lane's `task verify`.

## Not covered yet

Friends can play from their own computers only once the game runs at a public address with HTTPS, and
Keycloak outside its development mode. No issue covers this. It can be built after #41, and needs a
decision on where the game runs.
