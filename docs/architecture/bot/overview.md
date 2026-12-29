# bot2 overview, directory tree and data flow

> **Covers**: What `bot2/` does, its source tree, the learner, the data flow of training, key
> defaults, patterns, dependencies and extension points.
>
> **Code**: [`bot2/`](../../../bot2/)
>
> **Related**: [Training enemies of the quest](quest-training.md), [Gym environment](gym.md),
> [Training orchestration, self-play and opponents](training.md), [Architecture index](../README.md)

Python-based reinforcement learning framework for training bots using PPO (Proximal Policy
Optimization).

## Project Summary

This module provides infrastructure for training neural network agents to play the game via the
game server API. It trains Stable-Baselines3's PPO on a stepped vector environment, in which the
server's training rooms advance only when stepped, and includes metrics logging and model
versioning. The one game that it trains for is the [quest](quest-training.md), whose enemies learn.

**Key capabilities:**
- PPO training with Stable-Baselines3, configured from `PPOConfig`
- A stepped vector environment: one HTTP request steps every room of the environment
- Self-play, model opponents and curricula, for a game whose learner is a player
  ([no shipped game for now](training.md#games-with-a-player-as-the-learner))
- Model registry with versioning and metadata tracking
- TensorBoard integration and dashboard visualization

## Directory Structure

```
bot2/src/bot/
├── atomic_file.py          # Whole-file replace and read, for files processes share
├── adapter.py              # GameAdapter: what the training framework needs from a game
├── bots/                   # NeuralNetBot: a trained model as a live player
├── cli/                    # Typer CLI
│   ├── commands/           # The commands: train, curriculum, model, config
│   └── utils/              # Output and progress helpers of the commands
├── client/                 # Game server communication (HTTP/WebSocket)
├── config/                 # Configuration models (Pydantic/YAML)
├── dashboard/              # Training metrics visualization
├── game/                   # The games: GAMES, game_named(), the refusal of a removed game
│   └── quest/              # The quest: Quest, its GameAdapter, the party, observation and reward of an enemy
├── gym/                    # Stepped vector environment, opponents
│   ├── model_opponent.py   # ModelOpponent: a registry model as the opponent
│   └── quest_env.py        # quest_env: the rooms of a learning enemy and its party
├── models/                 # Pydantic models of the server's messages, and constants
│   ├── room_settings.py    # RoomSettings: the maps a run's rooms are created with
│   └── scenarios.py        # MAP_TYPES, ScenarioSpec, ScenarioDeck: the scenarios rooms draw
├── service/                # The Bot Service: live bots and the enemies of live rooms, over an HTTP API
└── training/               # Orchestration, metrics, model registry
    ├── orchestrator.py     # TrainingOrchestrator: one learner against one opponent
    ├── orchestrator_config.py # OrchestratorConfig and TrainingGameConfig: a run's settings and its rooms' settings
    ├── self_play.py        # SelfPlayTrainer: training against the learner's own snapshots
    ├── opponent_pool.py    # OpponentPool: the snapshots self-play draws from
    ├── policy_rollout.py   # run_policy_episodes: evaluation episodes, win rates
    ├── metrics/            # Logging infrastructure
    └── registry/           # Model persistence and versioning

bot2/models/                # The registry of the models of bot players (none ship) and the difficulty map
└── enemies/                # The shipped models of the quest's enemies and the model assignment
bot2/scripts/
└── coverage_table.py       # Per-package Markdown table from a coverage.py JSON report (task bot2:test:unit:cover)
```

## The game adapter

The training framework plays a game only through a `GameAdapter`
([adapter.py](../../../bot2/src/bot/adapter.py)). `bot.game.GAMES`
([game/\_\_init\_\_.py](../../../bot2/src/bot/game/__init__.py)) lists the games: `quest`, whose adapter is
[`Quest`](quest-training.md) and which is the default. `game_named()` finds the one that a config or a model
names, and refuses an unknown game, and one that has been
[removed](../../provenance.md#the-archery-in-bot2), with an error that names it. An adapter whose learner is
not a player also implements `DrawsLearner`, by which the tools that need a player as the learner refuse it
([which ones](training.md#games-with-a-player-as-the-learner)). A `GameAdapter` supplies:

- the action space (`action_dims`) and the control mapping: from an action of the policy to controls,
  from controls to events, and from an event to an action of the
  [training step API](../backend/training-step.md#training-step-api)
- the observation (`new_observer()`, `observation_size`)
- the state of a room, parsed from a step result (`parse_state()`)
- the reward and the end of an episode (`new_match()`): a `Match` makes one `EpisodeScorer` per room,
  which turns each step's state and player stats into a reward, whether the episode ended, and who
  died

`SteppedVecEnv`, `ModelOpponent`, `NeuralNetBot`, the model registry, the opponent pool and the game client
import nothing of a game, which [test_game_adapter.py](../../../bot2/tests/unit/test_game_adapter.py) checks.
The unit tests run them on a game of their own, the
[toy game](../../../bot2/tests/unit/toy_game.py), the smallest one whose learner is a player.

## Learner (Stable-Baselines3)

Training uses Stable-Baselines3's `PPO` with `MlpPolicy`: separate policy and value networks, which
read the game's observation, a `MultiDiscrete` action distribution
over the controls, GAE with time-limit bootstrapping (from `infos[i]["TimeLimit.truncated"]` and
`terminal_observation`), and clipped policy updates. `PPOConfig` (see
[Configuration](cli-and-config.md#configuration-config)) supplies every hyperparameter. Two
slow-marked tests in [test_sb3_learning.py](../../../bot2/tests/unit/test_sb3_learning.py) fail
unless it learns (`task bot2:test:unit:slow`). The PPO algorithm and the networks are Stable-Baselines3's.

---

## Data Flow

### Training Loop
```
OrchestratorConfig
    ↓
TrainingOrchestrator.setup()
    ├── SteppedVecEnv (num_envs stepped rooms)
    ├── PPO("MlpPolicy", env, **PPOConfig.to_sb3_kwargs())
    └── MetricsLogger
    ↓
PPO.learn(callback=_TrainingCallback)
    each completed episode: return, length, outcome → EpisodeMetrics
    each log interval:      fps, rolling win/draw rate (last 100 episodes)
    each update:            policy/value loss, entropy, approx KL → MetricsLogger
    each eval interval:     eval_episodes episodes vs the opponent → win rate, Wilson interval
    each checkpoint interval: PPO.save (.zip)
    ↓
total steps reached: final evaluation → ModelRegistry.register_sb3_model(evaluations=[...])
stopped before that: PPO.save (.zip), no model registered
```

### Environment Step
```
SteppedVecEnv.step(actions)                      # one decision
    ├── for each of decision_steps server steps:
    │   ├── game.map_controls(previous, wanted, …)   # agent's events, first server step only
    │   ├── opponent(states, opponent_ids, sim_times)  # opponent's events, every server step
    │   ├── POST /api/training/step                  # one request, every room, sent once
    │   ├── check each room: errorCode, simTimeMs    # any failure raises
    │   └── EpisodeScorer.score(state, stats)        # the step's reward, summed over the decision, and
    │                                                # whether the episode ended; an ended room only
    │                                                # keeps pace after
    ├── Observer.build(state, agent_id, now_ms=simTimeMs)
    ├── POST /api/training/step (reset)          # only if episodes ended
    └── opponent.reset(ended)
    ↓
Returns: (obs, rewards, dones, infos)  # SB3 auto-reset convention
```

### Self-Play

For a game whose learner is a player ([none for now](training.md#games-with-a-player-as-the-learner)).

```
SelfPlayTrainer.setup()
    ├── ModelRegistry → OpponentPool (matching models)
    └── learner: new network, or init_model_id's weights
    ↓
PPO.learn, one learner throughout
    each episode start:   pool.draw() → latest 50%, earlier 30%, stationary 20%
    each update boundary at or after a multiple of snapshot_interval:
        evaluate vs stationary, and vs the latest model
        → ModelRegistry.register_sb3_model() as the next generation
        → the snapshot joins the pool, the learner trains on
    ↓
checkpoint (no further registration)
```

---

## Key Defaults

| Parameter | Value | Location |
|-----------|-------|----------|
| Tick rate | 50 Hz | [constants.py](../../../bot2/src/bot/models/constants.py) |
| Observation, action space | The game's: [observation](quest-training.md) and controls of an enemy of the quest | [observation.py](../../../bot2/src/bot/game/quest/observation.py), [controls.py](../../../bot2/src/bot/game/quest/controls.py) |
| Ticks per step | 4 (80 ms of sim time) | [constants.py](../../../bot2/src/bot/models/constants.py) |
| Decision steps | 1 (the learner decides every server step); `ticks_per_step × decision_steps` at most 50 (1 s) | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |
| Live decision interval | The model's `20 × decision_ticks` ms of wall time, one decision of its training (`ticks_per_step × decision_steps` ticks); 80 ms for models whose metadata predates `decision_ticks` | [bot_manager.py](../../../bot2/src/bot/service/bot_manager.py), [model_metadata.py](../../../bot2/src/bot/training/registry/model_metadata.py) |
| Episode limit | `max_game_duration_sec` 60 s of sim time, a field of `TrainingGameConfig` (`OrchestratorConfig.game_config`): 750 server steps, at any `decision_steps` | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |
| PPO steps/rollout (per env) | 2048 | [ppo_config.py](../../../bot2/src/bot/config/ppo_config.py) |
| PPO epochs | 10 | [ppo_config.py](../../../bot2/src/bot/config/ppo_config.py) |
| Learning rate | 3e-4 | [ppo_config.py](../../../bot2/src/bot/config/ppo_config.py) |
| Discount (γ) | 0.99 | [ppo_config.py](../../../bot2/src/bot/config/ppo_config.py) |
| GAE lambda | 0.95 | [ppo_config.py](../../../bot2/src/bot/config/ppo_config.py) |
| Clip range (ε) | 0.2 | [ppo_config.py](../../../bot2/src/bot/config/ppo_config.py) |
| Num environments | 4 | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |
| Room settings | The `arena` map; room i plays `map_types[i % len(map_types)]` | [room_settings.py](../../../bot2/src/bot/models/room_settings.py) |
| Scenarios | Every map; a room takes a new card every `scenario_episodes` 20 of its episodes | [scenarios.py](../../../bot2/src/bot/models/scenarios.py) |
| Self-play snapshot interval | 500,000 env steps | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |
| Self-play opponents | latest 50%, earlier 30%, stationary 20% | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |
| Opponent | `stationary` | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |
| Evaluation episodes | 100 | [orchestrator_config.py](../../../bot2/src/bot/training/orchestrator_config.py) |

---

## Key Patterns

1. **Pydantic v2**: `model_config = ConfigDict(...)`, `Field(alias="...")`, `model_validate()`
2. **Async/await**: Game client and bot service I/O is async, with `async with` context managers;
   the stepped environment is synchronous
3. **Protocols and ABCs**: `GameAdapter`, `Opponent` and `Policy` are Protocols, for duck typing;
   `MetricsWriter` is an abstract base class that writers subclass
4. **Immutable value objects**: frozen dataclasses (`Seats`, the quest's controls and states) and frozen Pydantic models (`RoomSettings`, `ScenarioSpec`, `PPOConfig`)
5. **Factory functions**: `stepped_env_factory()` (the orchestrator's `EnvFactory`), config
   `from_yaml()` methods

---

## Dependencies

The project's own dependencies are what the Bot Service needs:

- **torch**: Neural networks
- **gymnasium**: RL environment interface
- **numpy**: Observations and actions
- **stable-baselines3**: The PPO learner (installed without the Atari/OpenCV extras)
- **fastapi/uvicorn**: The Bot Service's HTTP API
- **httpx**: HTTP client (async for the game client, sync for the stepped environment)
- **websockets**: The game client's connection
- **pydantic**: Data validation
- **filelock**: The model registry's lock between processes
- **pyyaml**: The model registry's `index.yaml`, and the training configuration files

The **`training` dependency group** has what only training and the command line use:

- **httpcore**: httpx's transport layer, used directly by `CoalescingTransport`
- **typer/rich**: CLI framework
- **tensorboard**: Metrics visualization
- **matplotlib**: Dashboard charts

`uv sync` installs `training` and `dev` by default. The Bot Service's image has neither, so code
that the service imports must not need them: `bot.training` imports nothing itself, so that
`bot.training.registry` can be imported alone. `TestServiceWithoutTraining` runs the service with
these packages blocked.

**Two builds of torch.** `uv.lock` holds the same version of torch as a CUDA build, which the
`training` group selects on Linux and Windows, and as a CPU build, which the `cpu` group selects.
The two groups exclude each other. The image is installed with
`uv sync --no-default-groups --group cpu`. The lock file also has the build on PyPI, which the
`training` group selects on macOS (the Apple Silicon build: PyTorch has no CUDA build for macOS and
no build for Intel Macs), and which an install with neither group gets. The exact version in
`pyproject.toml` keeps the builds the same, so both indexes must have a version before it can be
raised.

---

## Extension Points

| To add... | Implement/Modify |
|-----------|------------------|
| New game | Implement `GameAdapter` ([adapter.py](../../../bot2/src/bot/adapter.py)), and `DrawsLearner` if its learner is not a player, and add it to `GAMES` in [game/\_\_init\_\_.py](../../../bot2/src/bot/game/__init__.py) |
| New reward or end of an episode in the quest | Modify [game/quest/scoring.py](../../../bot2/src/bot/game/quest/scoring.py) |
| New opponent type | Implement the `Opponent` Protocol in [gym/opponents.py](../../../bot2/src/bot/gym/opponents.py) and pass it to `SteppedVecEnv` |
| New observation features in the quest | Modify [game/quest/observation.py](../../../bot2/src/bot/game/quest/observation.py); models trained before no longer fit |
| New metrics writer | Subclass the `MetricsWriter` ABC in [training/metrics/writers/](../../../bot2/src/bot/training/metrics/writers/) |
| New CLI command | Add to appropriate module in [cli/commands/](../../../bot2/src/bot/cli/commands/) |
