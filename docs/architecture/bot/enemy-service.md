# Enemies of live games

> **Covers**: How the Bot Service plays the enemies of live rooms of the quest with trained models: the model
> assignment, the controller of a room, when it decides, and the limits.
>
> **Code**: [`bot2/src/bot/service/enemy_assignment.py`](../../../bot2/src/bot/service/enemy_assignment.py),
> [`bot2/src/bot/service/enemy_controller.py`](../../../bot2/src/bot/service/enemy_controller.py)
>
> **Related**: [Control of enemies in live games](../backend/enemy-control.md), the server's side and the
> messages; [Training enemies of the quest](quest-training.md), [Model Registry](registry.md),
> [Game client, bots and Bot Service](bots-and-service.md)

## Overview

The game server asks for a controller with `POST /enemies/control`. The Bot Service answers at once, and then
connects to the room and plays its engaged enemies until it loses the room. No bot player is involved, and an
enemy that gets no inputs follows its script.

| Reference | Description |
|-----------|-------------|
| `load_enemy_assignment()` | Reads the model assignment and loads its models |
| `EnemyManager` | The controllers of the service, at most one per room, and the limit |
| `EnemyController` | Plays the enemies of one room over a connection of its own |
| `RoomObjects` | The object states of a room, from its updates |

## The model assignment

The models of enemies have a [registry](registry.md) of their own, the directory `enemies/` in that of
`MODEL_REGISTRY_PATH`. So `/bots/models` does not list them, and no bot can play one. The file
`assignment.yaml` in it maps kinds of enemies to model IDs:

```yaml
skeleton: ppo_gen_000
brute: ppo_gen_000
```

The shipped one, [`bot2/models/enemies/assignment.yaml`](../../../bot2/models/enemies/assignment.yaml), names
one model for the skeleton, the archer and the brute. It was trained with
[`quest.yaml`](../../../bot2/config/quest.yaml), and is there to work, not to be a strong opponent. It changes
only through a reviewed PR ([how to ship a model](../../../bot2/README.md#shipping-a-model-of-an-enemy)).

Kinds may share a model, which is loaded once. A kind without an entry, as the shieldbearer, follows its script. With no file, or
an empty one, no kind has a model, and the service answers every request for control with 409.

The file and its models are read once, when the service starts. The service does not start when an entry is
wrong, with an error that names the file and the kind (`EnemyAssignmentError`):

- the kind is unknown, or a [script-only](../backend/enemies.md#script-only-enemies) one such as the marauder, the
  hunter or the Warden, which no model can play;
- the model is not in the registry, or does not load;
- the model is not of the quest, or does not fit its observation and controls;
- the model never played the attack mechanic of the kind. One that was trained on another kind with the same
  mechanic is fine, as a model sees what an enemy can do and not the name of its kind;
- the model decides less often than every 400 ms (`MAX_DECISION_TICKS`). The server gives an enemy back to its
  script 500 ms after its last input.

## The controller of a room

`EnemyController.run()` connects to `/ws?roomId=<roomId>`, sends the control token with `ControlEnemies`, and
then does three things at once:

- **Reads the updates.** They can arrive out of order. `RoomObjects` drops what an update says of an object
  when it has applied a newer one about that object, by `seq`, as the browser client does. Nothing is decided
  before the first full update.
- **Decides**, for each model at that model's [decision interval](quest-training.md). It takes all engaged,
  living enemies of the model's kinds, builds their observations from the newest state, and asks the model for
  all of them at once. The actions are drawn from the policy, as in the evaluation that the model's metadata
  records. They go out in one `ActorActions` message. Without a new update it sends the last ones again, so the
  enemies stay under control through a gap.
- **Keeps the control.** When it has sent nothing for 5 s (`KEEPALIVE_SEC`), as with no engaged enemy, it sends
  an empty `ActorActions`. The server gives up a controller that is silent for 15 s.

It leaves the room when its connection closes, when no update came for 30 s (`UPDATE_TIMEOUT_SEC`), or when
one of the three fails. The server then asks again.

## Limits

One service controls at most 10 rooms (`MAX_CONTROLLED_ROOMS`) and answers 503 above that. The process has one
torch thread, so all rooms share one CPU, with the bots. The limit is set so that at least 95% of the decisions
are made within the decision interval with 15 engaged enemies in every room. Measure that again before raising
the limit, or before shipping a larger model or one that decides more often. A room that its people have left keeps its
place until the server removes it. That is 1 to 2 minutes after nobody is in any room of its world
([cleanup](../backend/rooms.md#server)), so a world can take a place for each of its [zones](../backend/zones.md) for as
long as somebody is in one of them.

A second request for a room that has a controller replaces it: the server asks only when it has none, so the
old one has already lost the room.

**Log:** the service logs when it takes control of a room and when it does not get it or loses it, with the
reason, and not each request: the server repeats a request every 10 s. The control token is never logged, and
uvicorn's access log leaves the requests to `/enemies/control` out.
