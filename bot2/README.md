# bot2 - ML Reinforcement Learning Bot

A framework that trains models with reinforcement learning to play the game through the game server API: a stepped vector environment, and Stable-Baselines3's PPO as the learner. For now it trains the enemies of the [quest](../docs/architecture/backend/quest.md). It also has the Bot Service, which plays the models in live games.

For detailed architecture information, see the bot2 topic files in [docs/architecture/](../docs/architecture/README.md#bot2).

## Quick Start

### Installation

```bash
task bot2:install
```

This installs the project with its `dev` and `training` dependency groups, which uv
installs by default, and the CUDA build of torch on Linux and Windows, or on macOS the
Apple Silicon build from PyPI (PyTorch has no CUDA build for macOS, and no build at all
for Intel Macs, where the Bot Service runs only in Docker). The `training`
group has what only training and the command line use. Put a package there if the Bot
Service does not import it: the service's image ([Dockerfile](Dockerfile)) is installed
without both groups, with the CPU build of torch from the `cpu` group:

```bash
uv sync --no-default-groups --group cpu
```

That command changes `.venv` in a checkout too; `task bot2:install` changes it back.

Shipped models (`models/models/*/model.zip` and `models/enemies/models/*/model.zip`, see [Shipping a model](#shipping-a-model))
are stored in Git LFS, so install [Git LFS](https://git-lfs.com) and run `git lfs install`
once before cloning, or run `git lfs pull` in a clone made without it. Without them the model files are small text
pointers: loading a model, the image build and `task compose` fail, and the unit and
integration tests stop at the start, before running any test, with a message naming each
`model.zip` that is not a zip archive and saying to run `git lfs pull`.

### Running Training

Training runs on **stepped rooms**: training rooms that advance only when the
environment steps them, all rooms in one `POST /api/training/step` request per
step. The game server must be started with `TRAINING_STEP_API_ENABLED=true`;
without it, training fails at its first reset with a message naming the flag.

Start the game server with `task compose LOGIN=false` (see the root README): training has no
login. It sets the flag and gives the backend a free port:

```bash
task compose LOGIN=false
```

`task be:run` also works, on port 4000 (bot2's default), if you set the flag
yourself: `TRAINING_STEP_API_ENABLED=true task be:run`. With `task compose LOGIN=false`, point
bot2 at the backend URL the task prints, or at `DEPLOY_BACKEND_PORT` in
`.compose-deployment.env`:

```bash
export GAME_SERVER_HTTP_URL=http://localhost:<port>
export GAME_SERVER_WS_URL=ws://localhost:<port>/ws
export ADVENTURE_QUEST_SERVER_URL=http://localhost:<port>   # read by the integration tests
```

Each server step (one step request) advances every room by `ticks_per_step` 20 ms
ticks (default 4, so 80 ms of sim time), and the learner decides every
`decision_steps` server steps (default 1); set both in the training config
([config/quest.yaml](config/quest.yaml)). Between its decisions the learner sends nothing, while the
opponent keeps deciding every server step, and a decision's reward is the sum of its
server steps'. `ticks_per_step × decision_steps` is the learner's decision interval
in ticks, at most 50 (1 s), and for an enemy of the quest at most 20 (400 ms). The registered model records the interval
as `decision_ticks`, and the Bot Service plays the model live at that cadence;
evaluation plays each model at its own interval too.

Every step count of a run counts decisions: `total_timesteps`, `ppo_config.core.n_steps`,
and the checkpoint, evaluation, log and snapshot intervals. So at `decision_steps: 3`
the same settings cover three times the sim time and send three times the requests,
and `gamma` discounts per decision. Episode limits count server steps, so an episode
still lasts at most 60 s of sim time.

### Training enemies of the quest

A run trains a model that plays enemies of the quest against a party of two heroes, on the `arena` map
unless the config names another. `enemy_kinds` lists the kinds that it learns to play, which cannot be the
marauder, the hunter or the Warden: those only follow a script.

```bash
uv run python -m bot.cli train start --config config/quest.yaml
uv run python -m bot.cli model evaluate <id> --opponent scripted_hero
```

The party is set with `opponent` in the config or `--opponent`: `scripted_hero`, heroes that fight, or
`stationary` (the default), heroes that stand still. An episode is a **win** when both heroes are dead, a
**loss** when the enemy dies, and a **draw** at the episode limit (`game_config.max_game_duration_sec`, 60 s
of sim time). Training logs each episode and a rolling win rate over the last 100 episodes; each evaluation
plays `eval_episodes` (default 100) episodes and reports the win rate with a 95% Wilson interval, and the
damage and kills, which the registered model's metadata keeps.

To start a run from a registry model's weights, set `init_model_id` (or `--init-model-id`).
See [Training enemies of the quest](../docs/architecture/bot/quest-training.md). The Bot Service plays the
enemies of live quest games with the models that its assignment names (see [Shipping a model of an
enemy](#shipping-a-model-of-an-enemy)).

#### Room settings

The **room settings** in `game_config` are for training and every evaluation of the run:

```yaml
game_config:
  room_name: "Quest"
  map_types: [arena, vale]       # room i plays map_types[i % len(map_types)]
```

`map_type: arena`, the default, is the same as `map_types: [arena]`; setting both is refused. Each room keeps
its map for the whole run, so a run of one room sees one map. A setting that breaks a rule is refused at load
with the field named, and a map the game server does not have stops the run with the server's message.
`model evaluate --config <training config>` evaluates on the same settings.

### Tools for a game whose learner is a player

Self-play, model opponents, curricula and bot players put models on the seats of players. **No game that ships
can use them for now**, since the learner of the quest is an enemy: each refuses the quest with that reason,
before it creates a room. They are kept, tested on a small game of the tests, for a game whose learner is a
player. The next two sections are for such a game, `<config>` being its training config.

To train against one registry model instead of a stage, set `opponent_model_id` in the config; the run is then
evaluated against that model.

### Curriculum

`train curriculum start` trains through several stages from one command. Its file names a base training
config and lists the steps:

```yaml
config: <config>               # base training config, relative to this file
steps:
  - {opponent: stationary, timesteps: 500000, min_win_rate: 0.8}
  - {opponent: self_play, timesteps: 5000000}
```

```bash
uv run python -m bot.cli train curriculum start <curriculum file> --background
uv run python -m bot.cli train curriculum status <curriculum-id>
uv run python -m bot.cli train curriculum resume <curriculum-id>
```

Every step trains on the base config's [room settings](#room-settings).

Each step is an ordinary run, which `train list` shows, and starts from the model the
one before it registered last. The whole file is checked before anything is trained.
`--server`, `--seed` and `--background` work as on `train start`, and `--registry` names
a registry to use in place of the curriculum's own.

`min_win_rate` is an optional **gate**: the lower bound of the 95% interval of the model's
win rate must be at least this, or the curriculum ends there as failed. With the default
100 evaluation episodes, 0.8 takes 88 wins. There is no retry. To train on from a model
that failed its gate, start a new curriculum with `init_model_id` set to it in the base
config and `--registry` naming its registry; the failure message gives both.

Stopping the current run, with `train stop` or Ctrl-C, stops the curriculum.
`train stop --force` kills its process, and its status is then `INTERRUPTED`.
`train curriculum resume` continues it, also after a failed run or a killed process:
completed steps are not trained again, and the unfinished run goes on from its
checkpoint. It uses the steps and the config recorded at the start, whatever the files
say now; `--server` gives it another server.

The record, the background log and, unless `--registry` names another registry, the
models (in `registry/`) are in `.training_curricula/<curriculum-id>/`. The base
config's `registry_path` and `checkpoint_dir` do not apply, and it must not set
`opponent_model_id`.

### Self-play

`opponent: self_play` trains one learner against a pool of its own snapshots. At the
first PPO update at or after each `snapshot_interval` steps (default 500,000) the
learner is evaluated against `stationary` and against the latest model in the
registry, and a copy of it is registered as the next generation. Each episode's
opponent is the latest model (50%), a random earlier one (30%) or a player that stands
still (20%); change the shares with `opponent_sampling`.

**A self-play run needs a registry directory of its own**: every model in the registry
with the same observation and action spaces is in the pool. The `--registry` option
or the config's `registry_path` sets it. A [curriculum](#curriculum) has one by default,
and trains the models that its self-play step starts from into it. To start self-play
alone, from a model in that registry:

```bash
uv run python -m bot.cli train start --config <config> --registry ./self_play_registry \
    --opponent self_play --init-model-id ppo_gen_000 --timesteps 5000000
uv run python -m bot.cli model evaluate ppo_gen_010 --opponent ppo_gen_000 \
    --registry ./self_play_registry --episodes 200
```

Only snapshots are registered. A run that ends or is stopped saves a checkpoint with
the steps since the last one. Resume a stopped or failed run with
`train resume --run-id <run-id>`, which keeps its registry and checkpoint directory.
To go on from a checkpoint file, for example to train a completed run further, name
the registry again: without `--registry`, `train resume --checkpoint` uses the
config's `registry_path`, else `./model_registry`.

```bash
uv run python -m bot.cli train resume \
    --checkpoint .training_runs/<run-id>/checkpoints/checkpoint_<steps>.zip \
    --config <config> --opponent self_play --registry ./self_play_registry \
    --timesteps 10000000
```

### Starting models

A change to the observation or the controls makes every trained model unusable: train a new one from scratch.
A run that starts from a model needs it in its registry. To start from a [shipped
model](#shipping-a-model-of-an-enemy), copy it into a registry of your own first:
`uv run python -m bot.cli model copy <model id> --registry ./models/enemies --to <your registry>`.

### Shipping a model

A **shipped model** is a trained model in [models/](models/), which the image of the Bot
Service contains. In a deployment, the service plays only shipped models. There are two registries: the one in
`models/enemies/` has the models of the quest's enemies (see [Shipping a model of an
enemy](#shipping-a-model-of-an-enemy)), and the one in `models/` is for the models of bot players. It is
empty, as no game has bot players for now, so [models/difficulties.yaml](models/difficulties.yaml), which
names the model that plays each difficulty, names none.

To add a model, copy it from the registry it was trained in, and commit the result in a PR of its own:

```bash
uv run python -m bot.cli model copy <model id> --registry <training registry> --to <shipped registry>
```

The copy keeps its ID and metadata. `.gitattributes` puts each `model.zip` in `models/` in
Git LFS, so `git add` stores it there with no extra step, and the image build needs the LFS
objects: it fails, naming the file, when a `model.zip` is an LFS pointer.
`tests/unit/service/test_shipped_models.py` fails if a shipped model does not load or
does not fit the live game, so replace or remove it after a change to the observation or
the controls. Two things to know before adding one:

- Loading a model can run code from its file. Add only models trained by this project.
- Each model is in the image and fetched by every job that builds it. A model of two layers
  of 256 is about 6 MB.

To have a model play a difficulty of the bot players, name its ID in `models/difficulties.yaml` in the same PR,
as the entry of `easy`, `medium` or `hard`:

```yaml
hard:
  model_id: <model id>
```

A bot of a difficulty that names no model is refused. The Bot Service does not start when the file names a
model that does not load, so change the entry before you remove its model.

### Shipping a model of an enemy

The models that play the quest's enemies in live games are in
[models/enemies/](models/enemies/), and
[models/enemies/assignment.yaml](models/enemies/assignment.yaml) names the model of each kind.
Train one with [config/quest.yaml](config/quest.yaml), look at the damage and the kills of its
evaluation, and copy it:

```bash
uv run python -m bot.cli model copy <model id> --registry <training registry> --to ./models/enemies
```

Then name it in the assignment in the same PR. A kind without an entry, for now the shieldbearer, follows the server's
script, and the marauder, the hunter and the Warden always do: they cannot have an entry. The Bot Service does not start when a model does not load, does not know the attack
mechanic of its kind, or decides less often than every 400 ms, and the unit tests fail then too.
After shipping a larger model, or one that decides more often, measure again how many rooms one
service can control (see `docs/architecture/bot/enemy-service.md`).

### Stopping and resuming

`train stop --run-id <run-id>` asks a run to stop, on every platform. It stops after
the step it is on, or after the evaluation or update it is in, and saves a checkpoint
there. In the foreground, Ctrl-C does the same; a second Ctrl-C ends the run at once, at
its last checkpoint. After `train stop`, though not after Ctrl-C, `train status` shows
the run as `stopping` until it has ended. `train stop --force` kills the run, which loses
the steps since its last checkpoint.

A run stopped before its total steps registers no model. Continue it with `train resume
--run-id <run-id>`, and it registers one when it reaches its total, or measure it as it
is with `model evaluate <checkpoint>`. A run whose process died is shown as `failed` and
is resumed in the same way, from its last checkpoint. A run that ended before its first
checkpoint cannot be resumed; start a new one.

A resumed run keeps the checkpoint's PPO hyperparameters. Changing `ppo_config` in
the `--config` file has no effect, except for `device`, and the CLI warns when the
values differ. The seed comes from the config (random if unset), not from the
checkpoint. Resuming a checkpoint that is already at the total number of steps is
refused; pass a larger `--timesteps`.

### Managing runs

```bash
# Validate configuration
uv run python -m bot.cli config validate config/quest.yaml

# Start training
uv run python -m bot.cli train start --config config/quest.yaml

# Start training in background
uv run python -m bot.cli train start --background --config config/quest.yaml

# Check training status
uv run python -m bot.cli train status

# Stop training gracefully, leaving a checkpoint
uv run python -m bot.cli train stop --run-id <run-id>

# Continue a stopped or failed run in background
uv run python -m bot.cli train resume --background --run-id <run-id>
```

With `--background`, `train start` and `train resume` return once the run has taken its
first step. If it fails before that, for example because the server is unreachable, they
print the end of its log and exit non-zero.

Each run keeps its record, log, checkpoints and metrics in `.training_runs/<run-id>/`
(under the directory `train` is run from), so several runs can go side by side:

```
.training_runs/<run-id>/
├── run.json                      # The run's record, which `train status` reads
├── train.log                     # Progress, evaluations and errors, in the foreground too
├── trainer.lock                  # Locked while a process trains the run
├── stop.request                  # Written by `train stop`
└── checkpoints/
    ├── checkpoint_<steps>.zip
    └── metrics/                  # TensorBoard and JSON metrics
```

`checkpoint_dir` (or `--checkpoint-dir`) puts the checkpoints and metrics elsewhere;
two runs given the same directory overwrite each other's files. `train status
--run-id <run-id> --verbose` shows where a run's are, and `train list` lists the
run IDs. Delete a run's directory to discard it. Runs
may share a registry, since generations are numbered in the order models are
registered. Self-play runs are the exception: each needs a registry of its own.

Training uses the CPU by default, with one PyTorch thread per run, which is faster
than the GPU for this network. Set `ppo_config.training.device` to `cuda` or `auto`
to use a GPU. The CUDA build of torch (CUDA 13.2) needs NVIDIA driver 580 or later:
with an older driver torch finds no GPU, and `auto` trains on the CPU.

### Running Tests

```bash
# Run unit tests (no server required, excluding slow tests)
task bot2:test:unit

# Run only the slow unit tests: the Stable-Baselines3 learning tests.
# CI runs these nightly, not on PRs; run them in any change that touches the
# learner or its configuration and paste the result in the PR.
task bot2:test:unit:slow

# Run integration tests (requires a running server with TRAINING_STEP_API_ENABLED=true)
task bot2:test:integration

# Run all tests including slow tests
task bot2:test:all
```

### Running Checks

```bash
# Run lint, format and typecheck (not the tests)
task bot2:check

# Individual checks
task bot2:lint        # Linting with ruff
task bot2:lint:fix    # Auto-fix lint issues
task bot2:format      # Format code with ruff
task bot2:typecheck   # Type checking with ty
```

## CLI Commands

### Training

```bash
uv run python -m bot.cli train start --config config/quest.yaml  # Start training
uv run python -m bot.cli train resume --run-id <id>                 # Resume from its last checkpoint
uv run python -m bot.cli train resume --run-id <id> --background    # The same, in background
uv run python -m bot.cli train resume --checkpoint <file>.zip       # Resume from an SB3 checkpoint
uv run python -m bot.cli train start --config config/quest.yaml --opponent stationary  # Against heroes that stand still
uv run python -m bot.cli train status                               # Check status
uv run python -m bot.cli train stop --run-id <id>                   # Stop gracefully, leaving a checkpoint
uv run python -m bot.cli train stop --run-id <id> --force           # Kill the run
uv run python -m bot.cli train list                                 # List all runs
uv run python -m bot.cli train curriculum start <file>             # Train several stages in order (no shipped game can, see above)
uv run python -m bot.cli train curriculum status <id>               # Its steps, with runs, states and win rates
uv run python -m bot.cli train curriculum resume <id>               # Continue it after a stop or a failure
```

### Models

```bash
uv run python -m bot.cli model list                     # List all models
uv run python -m bot.cli model show <model-id>          # Show model details
uv run python -m bot.cli model compare <id1> <id2>      # Compare models
uv run python -m bot.cli model evaluate <id>            # Win rate (95% CI), damage, kills and deaths over 100 episodes vs stationary
uv run python -m bot.cli model evaluate <id> --opponent scripted_hero --episodes 200  # vs heroes that fight
uv run python -m bot.cli model evaluate <id> --opponent scripted_hero --config config/quest.yaml  # On the config's maps
uv run python -m bot.cli model evaluate .training_runs/<run-id>/checkpoints/checkpoint_2000000.zip --decision-steps 2  # A checkpoint, at the decision steps of its run (a registry model plays at the interval it records)
uv run python -m bot.cli model export <id> --output model.zip  # Export model
uv run python -m bot.cli model copy <id> --registry <from> --to <registry>  # Copy a model to another registry
```

### Configuration

```bash
uv run python -m bot.cli config validate config/quest.yaml    # Validate config
uv run python -m bot.cli config generate config/new.yaml --preset quick  # Generate config
uv run python -m bot.cli config show config/quest.yaml        # Show config
```

### Dashboard

```bash
uv run python -m bot.cli dashboard summary                       # Show generation metrics in terminal
uv run python -m bot.cli dashboard generate --output ./reports   # Generate HTML dashboard
uv run python -m bot.cli dashboard generate --format both        # Generate HTML and PNG files
uv run python -m bot.cli dashboard compare 0 1                   # Compare two generations side-by-side
```
