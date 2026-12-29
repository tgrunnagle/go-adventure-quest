# Gym environment

> **Covers**: The stepped vector environment: its rooms, learner, opponents, scenarios, steps, resets and
> errors.
>
> **Code**: [`bot2/src/bot/gym/stepped_env.py`](../../../bot2/src/bot/gym/stepped_env.py),
> [`bot2/src/bot/gym/opponents.py`](../../../bot2/src/bot/gym/opponents.py),
> [`bot2/src/bot/models/scenarios.py`](../../../bot2/src/bot/models/scenarios.py),
> [`bot2/src/bot/models/room_settings.py`](../../../bot2/src/bot/models/room_settings.py)
>
> **Related**: [Training enemies of the quest](quest-training.md), [Training orchestration, self-play and
> opponents](training.md), [The game adapter](overview.md#the-game-adapter), [Training step API and training
> mode](../backend/training-step.md)

## Gymnasium Environments (`gym/`)

One environment, built on the server's stepped rooms. The server must run with
`TRAINING_STEP_API_ENABLED=true`.

### Stepped vector environment (`gym/stepped_env.py`)

| Reference | Description |
|-----------|-------------|
| [stepped_env.py](../../../bot2/src/bot/gym/stepped_env.py) | `SteppedVecEnv` - SB3 `VecEnv` over stepped rooms |
| [stepped_env.py](../../../bot2/src/bot/gym/stepped_env.py) | `reset()` - Create rooms on first use, then one reset step |
| [stepped_env.py](../../../bot2/src/bot/gym/stepped_env.py) | `step_wait()` - One step request per server step of a decision, then one reset request for ended envs |
| [opponents.py](../../../bot2/src/bot/gym/opponents.py) | `Opponent` Protocol, `StationaryOpponent`, `make_opponent()`, `evaluation_stage()` |
| [stepped_env.py](../../../bot2/src/bot/gym/stepped_env.py) | `SteppedEnvError` and its subclasses `TrainingStepAPIDisabledError`, `RoomStepError`, `SimTimeMismatchError` |
| [stepped_env.py](../../../bot2/src/bot/gym/stepped_env.py) | `CoalescingTransport` - Sends each request in one write |
| [scenarios.py](../../../bot2/src/bot/models/scenarios.py) | `ScenarioSpec`, `Scenario`, `build_scenarios()`, `ScenarioDeck` - The scenarios a run's rooms draw, and the deck that deals them |

**Spaces.** The action space is `MultiDiscrete(game.action_dims)`, and the observation space is that of the
game's observer. For the quest see [Training enemies of the quest](quest-training.md).

**Rooms.** Each env is one stepped room created through `POST /api/createGame` with `trainingMode`,
`stepped`, `disableRespawnTimer`, a `seed` and the run's room settings, with each other player joined
through `POST /api/joinGame`. Rooms are created on the first `reset()` and reused afterwards,
except that a room drawing scenarios (see Scenarios below) is created again for each new card. Every
room seed derives from the run seed, the env index and the episode number (`derive_seed`), so two
environments with the same run seed and the same actions see the same games. Creation and joining
retry only a request that never reached the server (`httpx.ConnectError`, `ConnectTimeout` or
`PoolTimeout`), as a lost answer may hide a create or join that succeeded: retrying it would leave
an orphan room or join a second opponent. Any other transport error stops the run. A step result
with a player the env did not join, in its object states or its player stats, stops the run too.
`close()` asks the server to remove the rooms, which count towards its limit of 256 stepped rooms;
if that fails it logs a warning, and the server removes them after 10 idle minutes.

**A learner that the game brings.** The learner of the [quest](quest-training.md) is not a player that
joins but an actor of the map, an enemy. A game says so by implementing `DrawsLearner`
([adapter.py](../../../bot2/src/bot/adapter.py)) beside `GameAdapter`. Then every player of the room is
an opponent, its creator the first of them, and the env draws the learner after each reset
(`draw_learner()`), from the seed. The learner's inputs go into the step request under the actor's ID,
with the creator's token as everybody's do. The actors of a room are those that its first reset reported:
a later result with another one, or without the state or the statistics of one, stops the run with a
`SteppedEnvError` that names the room. A decision longer than the game's `max_decision_ticks` is refused
when the env is made.

**Room settings.** A run's **room settings** (`RoomSettings`,
[room_settings.py](../../../bot2/src/bot/models/room_settings.py)) are the maps its rooms are
created with: `map_types` (a list) or `map_type` (one map, the same as `map_types: [map_type]`).
Setting both and an empty map list are refused, naming the field.
Room i of an env plays `map_types[i % len(map_types)]` for the whole run, so 16 rooms on two maps
have 8 on each; a run of one room sees one map, so spread maps across rooms. A run that
sets neither plays the `arena`. A create the server refuses with a 400, such as one of a map it
does not have, stops the env with a `SteppedEnvError` that quotes its message. `SteppedVecEnv` takes `room_settings` (or `map_type` alone);
`OrchestratorConfig.game_config` carries the fields flat, and every training and evaluation room of a run,
and `bot model evaluate --config`, uses them.

**Scenarios.** Instead of fixed room settings, a run's rooms can draw scenarios from a deck. A
**scenario** (`Scenario`) is what a room is created with: a map.
`ScenarioSpec` ([scenarios.py](../../../bot2/src/bot/models/scenarios.py)) lists `maps` (default:
every map of the adapter's game in `GET /api/maps`; a name not in `MAP_TYPES`, the shipped maps, or one listed twice is
refused). `SteppedVecEnv` takes `scenarios` (a `ScenarioSpec`, refused together with `map_type` or room settings other than the default ones)
and `scenario_episodes` (default 20). On its first `reset()` it reads `GET /api/maps` and builds
every scenario the spec allows (`build_scenarios`), one for each map. A map the server does not list stops the env with a `SteppedEnvError`.

The **scenario deck** (`ScenarioDeck`) deals them in a shuffled order that gives each map an equal
share: in rounds of one card per map, in a new shuffled order each round, each map from its own pile
of its scenarios, dealt without replacement and reshuffled when empty. The deck's order derives from the run seed. Each
room takes a card when it is created, in env order, and again after every `scenario_episodes` of its
episodes: a new card closes the room and creates a new one with that scenario, in the auto-reset
path of `step_wait()`, before the reset request, and joins the opponents, whose player IDs are then
the new room's. The close comes first, so the env never holds more than `num_envs` rooms. The new
room continues the env's episode count, which its create and reset seeds derive from, so its seeds
do not repeat earlier episodes'. A failed close logs one warning per room and the run goes on (the
server removes the room after 10 idle minutes); a failed create stops the run as the first one does.
A new card costs a close, a
create and the joins, in series inside one `step_wait()`: at 20 episodes per card, one per several
thousand steps per room. No tool passes `scenarios` for now, nor `room_scenarios` below: the
orchestrator keeps fixed room settings.

Instead of a deck, `room_scenarios` gives each room a list of scenarios up front: room i plays
`room_scenarios[i]`, one episode per scenario in order, and keeps its last scenario after the list
ends. A room is closed and created again, as for a new card, only when its next episode's scenario
differs from its current one. No
deck is built and `GET /api/maps` is not read. It is refused with `map_type` or room settings other
than the default ones, and unless it holds a non-empty list for each room. `map_types()` returns
the maps in `GET /api/maps` whose `game` is the adapter's `name`, creating no room; it raises `SteppedEnvError` when they cannot be read.

**State.** A reset result carries the map's objects, which never change, and later results do not, so the
adapter keeps them from the reset (`parse_state()`). Every result carries the players and what else moves.
The learner's observation and every opponent's are built from this state, each from its own point of view.

**Steps.** `ticks_per_step` (default 4, 80 ms of sim time) sets how far each server step advances
every room. Each server step is one `POST /api/training/step` covering every room of the env, and a vector step
is one decision of `decision_steps` server steps (see Decision steps below): on its first server
step the agent's controls go through the control mapping, and on every server step the opponent (see
[Opponents](training.md#opponents)) adds its events. The adapter parses the response's object states, the
observation is built with the room's `simTimeMs` as the current time, and the game's `EpisodeScorer` gives
the reward and says whether the episode has ended, from the state and the response's player stats. Each
episode starts with every control released.

**Decision steps.** `decision_steps` (default 1) is how many server steps one env step spans: one
env step is one decision of the agent, and "server step" is one step request. With `decision_steps`
k, `step_wait()` sends k requests. The agent's controls go through the control mapping on the
decision's first server step only, and it sends nothing on the other k − 1, as a live bot sends
nothing between decisions. That is narrower than holding its controls: the mapping is not run again,
so an input that the server dropped is corrected only at the next decision. The opponents are called, and send
events, on every server step, so the agent trains against full-speed play. The env step's reward is
the sum of its server steps' rewards, and each room's sim time rises by k × `ticks_per_step` × 20 ms per env step. A room whose
episode ends inside a decision still takes the decision's remaining server steps, with no agent
events, and what they return is ignored: its terminal observation, reward and info come from the
server step it ended on, and it is reset at the end of `step_wait()`, so every room takes the same
requests. The episode limit (`max_episode_steps`) and
`infos[i]["episode"]["l"]` count server steps, so an episode lasts at most 60 s of sim time at any
interval. `ticks_per_step × decision_steps` is the decision interval in ticks, at most 50 (1 s): it
is what a run's models record as `decision_ticks`.

**Several opponents.** `extra_opponents` adds an opponent player per entry, each played by an opponent of
its own. Unless the game brings its learner, which of the players the agent is, is drawn for each episode,
because the place in the join order can make a game easier. The draw depends only on the run seed, the env
and the episode. The game's match says whether the dead stay dead until the reset (`dead_stay_dead`): the
rooms are then created with `disableRespawn`, and a server whose response does not confirm it raises a
`SteppedEnvError`.

**A death that no state shows.** In a room where players respawn, one that dies and comes back within one
server step is alive in every state, but the server has let go of its keys. The environment reads the deaths
from the player stats and counts the agent's keys as released (`controls_after_death()`), and it tells an
opponent which of its players died (`DeathListener.on_deaths`, which `ModelOpponent` has). A held key is
pressed again at the player's next decision that wants it.

**Auto-reset.** An env whose episode ended is reset within the same step, in SB3's convention: one
more request resets only the ended rooms; the returned observation is the new episode's first;
`infos[i]["terminal_observation"]` holds the ended episode's last; `infos[i]["TimeLimit.truncated"]`
is true when the time limit cut it off rather than a termination rule; and `infos[i]["episode"]`
holds its return (`r`, the sum of its rewards), length in server steps (`l`), the wall seconds since
the env was created (`t`, as SB3's `Monitor` reports), its `scenario`, which is the map (`map`) it was played
on, and what the game says of the episode (`EpisodeScorer.episode_info()`), such as the kills, the deaths and
the outcome. `infos[i]["termination_reason"]` names the rule that ended it. The opponent is reset for the
ended envs.

**Errors stop the run.** A step is not idempotent (replaying one advances the room twice), so it is
sent exactly once. A transport failure, a non-200 response, a room entry with an `errorCode`, or a
`simTimeMs` that did not rise by exactly 20 ms × `ticks_per_step` raises a `SteppedEnvError` naming
the room and the values; no observation is returned. So do player stats without one of the statistics that
the game needs (`required_stats`), since reading them as 0 would train on wrong rewards. A server
without the step API fails at reset with `TrainingStepAPIDisabledError`, whose message names
`TRAINING_STEP_API_ENABLED`.

**Throughput.** Against a local server, 8 envs with random actions run at well over the 1,000
env-steps per second floor (`tests/integration/test_stepped_env.py::TestThroughput`, slow). httpx
writes a request's headers and body separately; behind Docker Desktop's port proxy the second write
waited for a delayed ACK, about 40 ms per request, so `CoalescingTransport` buffers a request's
writes and sends them together.
