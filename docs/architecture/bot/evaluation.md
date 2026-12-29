# Evaluation

> **Covers**: How a model is evaluated: the `bot model evaluate` command, the opponents, and what an
> evaluation counts.
>
> **Code**: [`bot2/src/bot/training/policy_rollout.py`](../../../bot2/src/bot/training/policy_rollout.py),
> [`bot2/src/bot/cli/commands/model.py`](../../../bot2/src/bot/cli/commands/model.py)
>
> **Related**: [Training orchestration, self-play and opponents](training.md), [Training enemies of the
> quest](quest-training.md), [Model registry and metrics](registry.md)

## Evaluation (`training/policy_rollout.py`)

| Reference | Description |
|-----------|-------------|
| `run_policy_episodes()` | Plays whole episodes with a policy, sampling its actions |
| `PolicyEvaluation` | The result: outcomes, win rate, decisive win rate, play counts, and each episode's scenario |
| `wilson_interval()` | The 95% Wilson interval of a rate |

The orchestrator evaluates a run with it ([evaluation of a run](training.md#main-orchestrator-trainingorchestratorpy)),
and so does `bot model evaluate`.

- **Outcome**: how an episode ended for the learner, `win`, `loss` or `draw`. The rules of the game decide
  it. For the quest see [Reward, end and outcome](quest-training.md#reward-end-and-outcome).
- **Win rate**: wins divided by completed episodes, draws counted as not won.
- **Decisive win rate**: wins divided by wins plus losses, draws left out.
- **Play counts** (`PlayCounts`): the reward, kills, deaths and damage per episode. The damage is 0 in a game
  that has none.

## The command

`bot model evaluate <id>` takes a model of the registry, or the path of an SB3 checkpoint such as
`checkpoint_2000000.zip`, so that a run can be evaluated at a chosen step count. It plays `--episodes`
(default 100) on `--num-envs` (default 4) stepped rooms and prints the wins, losses and draws, both win rates
with their 95% Wilson intervals, and the play counts. It records nothing in the registry.

- **Opponent.** `--opponent` is a stage (`stationary` by default) or a registry model. A model of the quest
  plays an enemy, so there `--opponent` names its party, `scripted_hero` or `stationary`. A registry model as
  the opponent, a comma-separated list with one opponent per seat, and `--num-opponents` (1 to 3) need a
  [game whose learner is a player](training.md#games-with-a-player-as-the-learner), and are refused for the
  quest before a room is created.
- **Rooms.** They are on the `arena`, unless `--config <training config>` names other maps. The config must be
  of the model's game.
- **Kinds of enemies.** A registry model plays the kinds that its metadata names, a checkpoint those of
  `--config`, else every kind that can learn.
- **Decision interval.** A registry model plays at the `decision_ticks` of its metadata, in steps of
  `--ticks-per-step` (default 4), which must divide it. A checkpoint, whose interval nothing records, decides
  every `--decision-steps` server steps (default 1; refused for a registry model). The command prints the
  interval that it played at. A model as the opponent plays at its own, which `--ticks-per-step` must divide too.
- **Other options.** `--seed` seeds the rooms, the opponents and the sampled actions. `--max-steps` (default
  750) is the step limit, whatever `--config` sets. `--registry` and `--server` name the registry and the game
  server.

A registered model's metadata holds the final evaluation of its run, against the party or the stage that it
trained on. A self-play snapshot has two evaluations, against `stationary` and, when the pool has one, against
the model before it ([Self-Play](training.md#self-play-trainingself_playpy)).
