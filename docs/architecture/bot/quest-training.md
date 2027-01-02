# Training enemies of the quest

> **Covers**: How a model learns to play enemies of the quest: the adapter, who learns, the party, the
> controls, the observation, the reward and the end of an episode, the config, and what the quest cannot
> use.
>
> **Code**: [`bot2/src/bot/game/quest/`](../../../bot2/src/bot/game/quest/),
> [`bot2/src/bot/gym/quest_env.py`](../../../bot2/src/bot/gym/quest_env.py),
> [`bot2/config/quest.yaml`](../../../bot2/config/quest.yaml)
>
> **Related**: [The quest](../backend/quest.md), [Gym environment and reward](gym.md), [bot2
> overview](overview.md), [Training orchestration](training.md), [Evaluation](evaluation.md),
> [Model registry](registry.md)

The learner is not a player. It is an enemy that the map brings, and the players of the room are the
**party**: the heroes that it fights. One model can learn several kinds of enemies. It is trained with
`bot train start --config config/quest.yaml`, by the [orchestrator](training.md) that would train for any
game. What is the quest's own is its adapter and the opponents of its environment.

| Reference | Description |
|-----------|-------------|
| [adapter.py](../../../bot2/src/bot/game/quest/adapter.py) | `Quest` - The quest's `GameAdapter`, which draws the learner |
| [kinds.py](../../../bot2/src/bot/game/quest/kinds.py) | `ENEMY_KINDS`, `HERO`, `LEARNABLE_KINDS`, `check_enemy_kinds()` - The kinds' numbers, from `kinds.json`, and the sword's, from `items.json` |
| [state.py](../../../bot2/src/bot/game/quest/state.py) | `QuestState`, `ActorState`, `BoltState`, `Walls`, `parse_quest_state()` |
| [controls.py](../../../bot2/src/bot/game/quest/controls.py) | `QuestControls`, `control_events()` |
| [observation.py](../../../bot2/src/bot/game/quest/observation.py) | `QuestObserver` - The observation of an enemy |
| [scoring.py](../../../bot2/src/bot/game/quest/scoring.py) | `QuestRewardConfig`, `QuestMatch`, `QuestScorer` - Reward, end and outcome |
| [party.py](../../../bot2/src/bot/game/quest/party.py) | `ScriptedHero`, `HeroSettings`, `ScriptedHeroOpponent`, `PARTY_SIZE` |
| [quest_env.py](../../../bot2/src/bot/gym/quest_env.py) | `quest_env()`, `make_party()`, `QUEST_OPPONENTS` |

`kinds.json` and `items.json` are copies of the server's
[kinds.json](../../../backend/pkg/quest/kinds.json) and
[items.json](../../../backend/pkg/quest/items.json), because the bot2 package is installed without the
backend. A unit test compares them. `HERO.attack` is that of the [sword](../backend/items.md), the default
weapon in `items.json`, with the numbers of its `primary` if it has one and the mean of its damage, 25 (`_default_attack()`): the heroes of the party pick nothing up. A [boss](../backend/boss.md) has a list `attacks` in place of one `attack`:
`Kind.attacks` has them all, `Kind.attack` the first, and `attack_with()` the one that the state key `atk` names. A hero of the party steps aside from that one.

## Rooms and the learner

Each env is one stepped room on the `arena` map, which has a skeleton, an archer and a brute. Its two heroes are the
room's creator and one player that joins. The room has `disableRespawn`, so the dead stay dead until the
reset.

`enemy_kinds` lists the kinds that learn. By default that is each kind that a model can play: the skeleton,
the archer, the brute and the shieldbearer (`LEARNABLE_KINDS`). At each reset the seed draws one of those that the map has (the arena has no shieldbearer),
and then one enemy of that kind (`Quest.draw_learner()`), so each of these kinds is as likely as the others. The other
enemies follow the server's [script](../backend/enemies.md#the-scripted-enemies). No inputs control a [script-only
enemy](../backend/enemies.md#script-only-enemies), the marauder, the hunter or a boss, so it never learns, but it
fights beside a learner on a map that has it. A list that is empty or names an unknown or a script-only
kind is refused before any room is created. A map without an enemy of these kinds stops the run.

The environment knows such a game by the `DrawsLearner` protocol
([adapter.py](../../../bot2/src/bot/adapter.py)): see
[A learner that the game brings](gym.md#stepped-vector-environment-gymstepped_envpy).

## Controls

`MultiDiscrete([9, 16, 2])`: standing or one of 8 directions to walk, one of 16 directions to look, and
whether to attack.

Every decision sends the state of all four walking keys and the direction, and then a press of the attack
if it is chosen. So a decision does not depend on what the server held before, and it keeps the enemy under
[control](../backend/enemies.md#controlled-enemies): the server gives an enemy back to its script 500 ms after
its last input. For the same reason a decision interval above **400 ms (20 ticks)** is refused, with an error
that names the limit, before any room is created.

The server follows the inputs only while the enemy is **engaged**, which means that it has a target. In the
arena that is most of the time.

## Observation

`Box([-1, 1], shape=(159,))` (`QUEST_FEATURES`), all of it seen from the enemy:

| Part | Values |
|---|---|
| The enemy | Its attack mechanic (one of 8 places, 3 of them used); its numbers (health, radius, speed, damage, wind-up, recovery, and those of its mechanic); its health, whether it is engaged, the part of its attack, where it looks, its velocity |
| The 4 nearest living heroes | Offset, distance, health, velocity, where they look, the part of their attack, and whether no wall is between |
| The 3 nearest living allies | Offset, distance, health, velocity, whether they are engaged, the part of their attack |
| The 4 nearest bolts of enemies | Offset, distance, velocity, radius |
| Walls | The free way in 16 directions, up to 200 px |

- A living hero is observed behind a wall too; only the last value says that a wall is between.
- The name of the kind is not observed. Two kinds with the same mechanic and numbers look the same, so one
  policy can play several kinds, and a new kind with a known mechanic can use a policy that exists, unless it is
  script-only. How near the server's script goes (`startPx`, `keepAwayPx`) is not observed either.
- [Items](../backend/items.md), the weapon, stamina, rolls and guard of a hero, stamina and guard of a shieldbearer or of Mother Osk, whether anybody is staggered, whether an enemy is [slow](../backend/spells.md#slows), and the bolts of heroes are not observed
  (`parse_quest_state()` leaves them out). So a model that was trained when only enemies shot sees the same
  in a room where heroes have bows.
- Of two actors at the same distance the first one comes first: heroes in the order they joined, enemies by
  ID. Heroes have random IDs, which so decide nothing.

`MECHANICS` gives each mechanic its place. Append to it only, since a trained model knows a mechanic by its
place.

## Reward, end and outcome

| `QuestRewardConfig` | Default | For |
|---|---|---|
| `damage_reward` | 1.0 | Damage dealt, per full health of a hero (100) |
| `kill_reward` | 1.0 | Each hero killed that the learner has harmed |
| `death_penalty` | -1.0 | Its own death |

An episode is **won** when every hero is dead, whoever killed them. It is **lost** when the learner dies,
also in the step in which the last hero dies. It is **drawn** at the step limit. All of it comes from the
[statistics](../backend/quest.md) that the server keeps of every actor (`kills`, `deaths`, `damage`).
`termination_reason` is `heroes_dead`, `learner_dead` or `max_timesteps`, and an episode's `infos` entry has
`kills`, `deaths`, `damage`, `outcome` and `kind`.

## The party

The run's `opponent` says who the heroes are: `scripted_hero`, or `stationary` for heroes that stand still. `stationary` is the
default, so a config or `bot model evaluate` has to name the scripted party.

A `ScriptedHero` walks to the nearest living enemy, around a wall if one is in the way, and strikes in reach.
It steps aside from a wind-up that would hit it: out of the reach of a sweep, and to the side of the way of a
bolt or a charge. Each episode draws how well it does that (`HeroSettings`: the share of wind-ups it dodges,
its reaction time, and how near it goes before it strikes), from a generator seeded with the seed, the seat,
the env and the episode. Against three scripted enemies the party wins about four fights of five.
Its heroes pay [stamina](../backend/defence.md#stamina) for their blows as players do, and never roll or guard.
If a blow does not begin for want of stamina, a hero lets go of its walking keys and stands until it does.

The heroes decide every server step, and the learner every `decision_steps` steps.

## Config, models and evaluation

[quest.yaml](../../../bot2/config/quest.yaml) is a full run with the three kinds of the arena. A shieldbearer
can learn too, but nothing that a model observes tells it of a guard or of stamina. `game: quest` and
`enemy_kinds` are fields of `OrchestratorConfig`, and of `ModelMetadata`, so a model remembers its kinds. A
config that names no map plays the arena (`OrchestratorConfig.room_settings`). It can name the larger map
`vale`, whose walls bot2 reads as far as its blocks go. A closed [gate](../backend/zones.md#gates) is a wall too, until it opens.

`bot model evaluate <id> --opponent
scripted_hero` plays a model against the party. An evaluation records wins, losses and draws, and as `play`
the reward, kills, deaths and damage per episode.

**Not for the quest.** Self-play, model opponents (`opponent_model_id`), curricula and the Bot Service's bot
players put models on the seats of players, and the learner of the quest is not a player. Each refuses the
quest with an error that gives this reason, before a room is created
([games with a player as the learner](training.md#games-with-a-player-as-the-learner)). The Bot Service leaves
a model of the quest out of the models for bots, with a warning in its log.

**Live games:** the Bot Service plays [enemies of live rooms](enemy-service.md) with the models that its model
assignment names.
