# Architecture docs

How the game server, the bot2 training framework and the frontend work, in topic files of at most
25 KB. Each topic file starts with a header that says what it covers, the code it describes, and
its related topics. Find the topic below, by component, by task, or by term, and read that file.

When a change alters behaviour that a topic file describes, update that file in the same change.
`task docs:check` checks every relative link in the repository's markdown files, refuses line
anchors (`#L<n>`, which go stale), and checks each topic file's size and header.

`backend.md`, `bot.md` and `frontend.md` are stubs that list where each section of the old single
files went.

## Backend

The Go game server in `backend/` is authoritative: it holds every room in memory, runs each room's
physics in a tick loop (50 Hz by default), and sends state to clients over WebSocket. Players, the
Bot Service's bots and, for the enemies of a live quest room, its enemy controller send inputs over
WebSocket; training sends the inputs of every room of an
environment over HTTP, in one training step request. A room has a game master who manages its
settings and bots, and can be a training room that runs faster than real time or a stepped room that
advances only when the trainer steps it. A server runs two games, and a room's map says which one it
plays: the archery, which bots train on, and the quest, a top-down co-op game on a map larger than the
screen or on a one-screen map. Most of its enemies follow a simple script or a model; a script-only enemy
follows a script that finds its way around walls (`backend/pkg/quest/raid.go`, `stalk.go`, `paths.go`).

- [Backend overview and directory tree](backend/overview.md): summary, tech stack, source tree,
  extension points
- [The seam between the engine and the game](backend/ruleset.md): the `Game`, `Ruleset` and `Room`
  interfaces, and the archery's rules
- [Server, rooms and events](backend/rooms.md): `Server`, `GameRoom` lifecycle and tick loop,
  spawning, the event system, object management
- [Settings and the game master](backend/game-master.md)
- [Game objects: the player](backend/game-objects.md): moves, dash, wall jump, stomp,
  shooting, catching, harm, state keys
- [The quest](backend/quest.md): the top-down co-op game: heroes, enemies, attacks, bolts, checkpoints,
  and the scripts of the enemies, two of which find their way around walls
- [Items of the quest](backend/items.md): weapons and attack sets, items on the ground and held, picking
  up, equipping and dropping
- [Control of enemies in live games](backend/enemy-control.md): the Bot Service's enemy controller, its token
  and messages, and the fallback to the script
- [Arrows](backend/arrows.md): flight, landing, pickup, lifetime, states, state keys
- [Blocks](backend/blocks.md)
- [HTTP API](backend/http-api.md): every REST endpoint, room codes and passwords, creating,
  joining and resetting rooms, request and response types
- [Bot players and the Bot Action API](backend/bot-api.md): bot players, adding bots through the
  Bot Service, the bot action API with its responses and status codes
- [WebSocket protocol](backend/websocket.md): client and server messages, updates
- [Concurrency model and several pods](backend/concurrency.md): locks, goroutines, passing
  requests to the pod that owns a room
- [Training step API and training mode](backend/training-step.md): `POST /api/training/step`,
  training rooms, stepped rooms
- [Physics](backend/physics.md): constants, collision detection, sim clock, extrapolation
- [SIEM events and client limits](backend/siem-and-limits.md)
- [Maps](backend/maps.md)

## bot2

The Python framework in `bot2/` trains bots with Stable-Baselines3's PPO on a stepped vector
environment: one HTTP request steps every room of the environment. A learner trains against
the rule-based bot, against snapshots of itself (self-play), or on many lineups at once in worker
processes (the lineup trainer). The champion pipeline runs lineup training until a snapshot passes
the champion gate, the balance evaluation plays the difficulties' champions against each other, and
the hiding test shows which parts of its observation a model uses.
It trains for one of two games: the archery, or the quest, where the learner is an enemy that fights a
party of scripted heroes. Models live in a versioned registry, and the Bot Service plays them, or the
rule-based bot, in live rooms, as bots of the archery and as enemies of the quest.

- [bot2 overview, directory tree and data flow](bot/overview.md): summary, source tree, the
  learner, data flow, key defaults, patterns, dependencies, extension points
- [Actions, data models and observation](bot/actions-and-observation.md): controls, data models,
  the egocentric observation
- [Gym environment and reward](bot/gym.md): the stepped vector environment, scenarios, reward
- [Training enemies of the quest](bot/quest-training.md): the learning enemy, its party, controls,
  observation, reward and config
- [Termination, match formats and outcomes](bot/termination.md): when an episode ends and who won it:
  one life, last one standing, kill target
- [Training orchestration, self-play and opponents](bot/training.md): orchestrator and its config,
  network kinds, self-play and the opponent pool, opponents and curricula
- [Lineup trainer](bot/lineups.md): seats, lineups, specs, workers, snapshots, the gate
- [Evaluation and champion pipeline](bot/evaluation-and-champions.md)
- [Champion gate](bot/champion-gate.md): the cells a model must pass to become a champion
- [Hiding test](bot/hiding-test.md): which inputs a model uses, the input groups, how to read a
  result
- [Balance evaluation](bot/balance.md): the champions of different difficulties playing each other,
  verdicts and recommendations
- [Model registry and metrics](bot/registry.md)
- [Game client, bots and Bot Service](bot/bots-and-service.md): the async game client, the
  rule-based and neural network bots, the Bot Service
- [Enemies of live games](bot/enemy-service.md): the model assignment, how the Bot Service plays the
  enemies of a room, its limits
- [CLI, configuration and dashboard](bot/cli-and-config.md)

## Frontend

The client in `frontend/` is a hybrid: React (`frontend/src/`) renders the lobby, forms and
routing, and a vanilla JavaScript game engine (`frontend/public/`) owns the WebSocket, input and
the canvas. They meet in the `GameWrapper` component, which hands its canvas to the game
module's `initGame()`.

- [Frontend overview, directory tree and quick reference](frontend/overview.md): tech stack,
  source tree, the hybrid design, key code locations, extension points
- [Game engine and state](frontend/engine.md): `GameModule`, `GameStateManager`, aiming,
  animations, constants
- [Game objects](frontend/objects.md)
- [Rendering: sprites, blocks and render order](frontend/rendering.md)
- [Effects, kill feed and sounds](frontend/effects.md)
- [React application](frontend/react-app.md): routing, landing page, game page, panels
- [API client and WebSocket communication](frontend/protocol.md)
- [Build configuration](frontend/build.md)

## Where to look

| Task | Topic file | Code entry point |
|---|---|---|
| Add or change an HTTP endpoint | [backend/http-api.md](backend/http-api.md) | `backend/pkg/engine/server/routes.go`, `http_handlers.go` |
| Change bot players, adding bots or the Bot Action API | [backend/bot-api.md](backend/bot-api.md) | `backend/pkg/engine/server/http_handlers.go`, `bot_lists.go` |
| Add or change a WebSocket message | [backend/websocket.md](backend/websocket.md), [frontend/protocol.md](frontend/protocol.md) | `backend/pkg/engine/server/message_handlers.go`, `frontend/public/GameModule.js` |
| Change the rules of a room: actions, statistics, spawns, reset | [backend/ruleset.md](backend/ruleset.md) | `backend/pkg/engine/ruleset.go`, `backend/pkg/game/ruleset.go` |
| Change how a room ticks | [backend/rooms.md](backend/rooms.md) | `backend/pkg/engine/server/game_room.go` |
| Change how people switch between playing and spectating | [backend/rooms.md](backend/rooms.md#role-switch), [frontend/react-app.md](frontend/react-app.md) | `backend/pkg/engine/server/role_switch.go`, `frontend/public/GameModule.js` |
| Change room settings or the game master | [backend/game-master.md](backend/game-master.md) | `backend/pkg/engine/server/settings.go`, `settings_handlers.go`, `game_master.go` |
| Change player movement, shooting or catching | [backend/game-objects.md](backend/game-objects.md), [backend/arrows.md](backend/arrows.md), [backend/physics.md](backend/physics.md) | `backend/pkg/game/player_game_object.go` |
| Change the quest: heroes, enemies, attacks, checkpoints | [backend/quest.md](backend/quest.md) | `backend/pkg/quest/rules.go`, `actor.go`, `bolt.go`, `brain.go` |
| Change the numbers of the quest, or add a kind of enemy | [backend/quest.md](backend/quest.md#actors) | `backend/pkg/quest/kinds.json`, `kinds.go`, and its copy `bot2/src/bot/game/quest/kinds.json` |
| Change how the marauder or the hunter fights, or how a script-only enemy finds its way | [backend/quest.md](backend/quest.md#script-only-enemies) | `backend/pkg/quest/raid.go`, `stalk.go`, `paths.go` |
| Change how the Bot Service controls enemies in live games | [backend/enemy-control.md](backend/enemy-control.md), [bot/enemy-service.md](bot/enemy-service.md) | `backend/pkg/engine/server/enemy_control.go`, `bot2/src/bot/service/enemy_controller.py` |
| Change which model plays a kind of enemy in live games | [bot/enemy-service.md](bot/enemy-service.md) | `bot2/src/bot/service/enemy_assignment.py` |
| Change the weapons of heroes, or what they do with items | [backend/items.md](backend/items.md), [frontend/react-app.md](frontend/react-app.md#inventory-window) | `backend/pkg/quest/items.json`, `weapons.go`, `item.go`, and its copy `bot2/src/bot/game/quest/items.json`; `frontend/public/Weapons.js` |
| Change blocks | [backend/blocks.md](backend/blocks.md) | `backend/pkg/engine/game_objects/block_game_object.go` |
| Add or change a map | [backend/maps.md](backend/maps.md) | `backend/pkg/game/maps/`, `backend/pkg/quest/maps/`, `backend/pkg/engine/game_maps/`, `bot2/src/bot/models/scenarios.py` |
| Change locking or multi-pod routing | [backend/concurrency.md](backend/concurrency.md) | `backend/pkg/engine/server/server.go`, `peers.go`, `room_directory.go` |
| Change a deployment (compose) | [backend/concurrency.md](backend/concurrency.md#several-pods), [bot/bots-and-service.md](bot/bots-and-service.md#bot-service-service) | `docker-compose.yaml`, `Taskfile.yml` |
| Change the training step API or stepped rooms | [backend/training-step.md](backend/training-step.md), [bot/gym.md](bot/gym.md) | `backend/pkg/engine/server/http_handlers.go`, `bot2/src/bot/gym/stepped_env.py` |
| Add or change a SIEM event or a client limit | [backend/siem-and-limits.md](backend/siem-and-limits.md) | `backend/pkg/engine/server/siem_events.go`, `client_limits.go` |
| Change what the training framework needs from a game | [bot/overview.md](bot/overview.md#the-game-adapter) | `bot2/src/bot/adapter.py`, `bot2/src/bot/game/archery.py` |
| Change how enemies of the quest are trained: observation, reward, party | [bot/quest-training.md](bot/quest-training.md) | `bot2/src/bot/game/quest/`, `bot2/src/bot/gym/quest_env.py`, `bot2/config/quest.yaml` |
| Change the observation or the controls | [bot/actions-and-observation.md](bot/actions-and-observation.md) | `bot2/src/bot/game/observation/egocentric.py`, `bot2/src/bot/game/controls.py` |
| Change the reward, episode end or match formats | [bot/gym.md](bot/gym.md), [bot/termination.md](bot/termination.md) | `bot2/src/bot/game/reward.py`, `self_landing.py`, `termination.py` |
| Change training, self-play or opponents | [bot/training.md](bot/training.md) | `bot2/src/bot/training/orchestrator.py`, `self_play.py` |
| Change the lineup trainer | [bot/lineups.md](bot/lineups.md) | `bot2/src/bot/training/lineups/` |
| Change evaluation, the champion gate or the pipeline | [bot/evaluation-and-champions.md](bot/evaluation-and-champions.md), [bot/champion-gate.md](bot/champion-gate.md) | `bot2/src/bot/training/policy_rollout.py`, `champion_gate.py`, `champion_pipeline.py`, `recipe.py` |
| See or change which inputs a model uses (the hiding test) | [bot/hiding-test.md](bot/hiding-test.md) | `bot2/src/bot/training/hiding_test.py`, `bot2/src/bot/game/observation/input_groups.py` |
| Change or add a network kind | [bot/training.md](bot/training.md#network-kinds-slot_networkpy) | `bot2/src/bot/slot_network.py`, `bot2/src/bot/config/ppo_config.py`, `bot2/src/bot/training/lineups/numpy_policy.py` |
| Change the balance evaluation | [bot/balance.md](bot/balance.md) | `bot2/src/bot/training/balance.py`, `bot2/config/balance.yaml` |
| Change the model registry | [bot/registry.md](bot/registry.md) | `bot2/src/bot/training/registry/` |
| Change training metrics or the dashboard | [bot/registry.md](bot/registry.md#metrics-logging-trainingmetrics), [bot/cli-and-config.md](bot/cli-and-config.md#dashboard-dashboard) | `bot2/src/bot/training/metrics/`, `bot2/src/bot/dashboard/` |
| Change the rule-based bot, bot2's game client or the Bot Service | [bot/bots-and-service.md](bot/bots-and-service.md) | `bot2/src/bot/bots/`, `bot2/src/bot/client/`, `bot2/src/bot/service/` |
| Add or change a CLI command | [bot/cli-and-config.md](bot/cli-and-config.md) | `bot2/src/bot/cli/` |
| Draw a new type of object | [frontend/objects.md](frontend/objects.md#renderers-registryjs) | `frontend/public/game_objects/registry.js` |
| Change how the client applies updates | [frontend/engine.md](frontend/engine.md) | `frontend/public/GameStateManager.js` |
| Change the client's input, gamepad or aiming | [frontend/engine.md](frontend/engine.md) | `frontend/public/GameModule.js`, `Gamepad.js`, `Aim.js` |
| Change the client's camera, or how it plays a game | [frontend/engine.md](frontend/engine.md#camera-camerajs) | `frontend/public/Camera.js`, `Games.js` |
| Change the client's HTTP calls | [frontend/protocol.md](frontend/protocol.md) | `frontend/src/Api.js` |
| Change drawing, sprites, room themes or render order | [frontend/rendering.md](frontend/rendering.md) | `frontend/public/Sprites.js`, `BlockLayer.js`, `RoomThemes.js` |
| Change effects, the kill feed or sounds | [frontend/effects.md](frontend/effects.md) | `frontend/public/KillEffects.js`, `KillFeed.js`, `Sounds.js` |
| Change the lobby or the game page | [frontend/react-app.md](frontend/react-app.md) | `frontend/src/pages/` |
| Change the frontend build or its config | [frontend/build.md](frontend/build.md) | `frontend/package.json`, `frontend/craco.config.js` |

## Glossary

Each term links to the section that defines it.

- **Ruleset**: the rules of one room, which the game supplies and the engine calls
  ([the seam between the engine and the game](backend/ruleset.md)).
- **Archery** and **quest**: the two games of the server ([the archery's
  rules](backend/ruleset.md#the-archerys-rules), [the quest](backend/quest.md)).
- **Actor**, **hero** and **enemy**: whoever has health in the quest, played by a person or by a
  script ([actors](backend/quest.md#actors)).
- **Faction**: the side of an actor; those of one side cannot harm each other
  ([actors](backend/quest.md#actors)).
- **Attack mechanic**: how the blow of an attack reaches others: a sweep, a shot or a charge
  ([attack mechanics](backend/quest.md#attack-mechanics)).
- **Bolt**: what an archer, a hunter or a hero with a bow shoots in the quest ([attack mechanics](backend/quest.md#attack-mechanics)).
  Not an arrow, which is the archery's object.
- **Item**: something of the quest that lies on the ground or that one hero holds; for now each is a
  weapon ([items](backend/items.md#items)).
- **Weapon**: what a hero fights with: the sword, or an item that it has equipped. It has a damage and an
  attack set ([weapons and attack sets](backend/items.md#weapons-and-attack-sets)).
- **Attack set**: the attacks that a weapon gives, by their slots: `melee` or `ranged`
  ([weapons and attack sets](backend/items.md#weapons-and-attack-sets)).
- **Inventory**: all the items that a hero holds, and the window that shows them
  ([items](backend/items.md), [inventory window](frontend/react-app.md#inventory-window)).
- **Controlled enemy**: an enemy that follows outside inputs in place of its script, in training or from an
  enemy controller, while it is **engaged**, which means that it has a target
  ([controlled enemies](backend/quest.md#controlled-enemies)).
- **Script-only enemy**: an enemy of a kind that no inputs can control, with a script of its own that finds
  its way around walls: the marauder or the hunter ([script-only enemies](backend/quest.md#script-only-enemies)).
- **Hunter**: the script-only kind with a shot, which aims where a hero will be and moves between its shots
  ([the hunter](backend/quest.md#the-hunter)).
- **Firing place**: ground from which a hunter can hit its hero, neither too near nor too far away and not where
  it last shot ([the hunter](backend/quest.md#the-hunter)).
- **Enemy controller**: the connection of the Bot Service that sends the inputs of the enemies of one live
  room ([control of enemies](backend/enemy-control.md)).
- **Control token**: what the server gives the Bot Service to become the enemy controller of a room, once
  ([the request](backend/enemy-control.md#the-request)).
- **Model assignment**: which model plays which kind of enemy in live games
  ([the model assignment](bot/enemy-service.md#the-model-assignment)).
- **Party**: the heroes that a learning enemy fights in training
  ([the party](bot/quest-training.md#the-party)).
- **Checkpoint**: a fire where a hero that touched it comes back to life
  ([actors](backend/quest.md#actors)).
- **Camera**: which part of a map larger than the screen the client shows
  ([camera](frontend/engine.md#camera-camerajs)).
- **Team**: one of the two sides of a stepped room created with teams ([stepped
  rooms](backend/training-step.md#stepped-rooms)).
- **Enemy arrow**: an arrow shot by neither the player whose view it is nor a teammate of it; the
  bots' observation marks it and the rule-based bot dodges only it
  ([egocentric observation](bot/actions-and-observation.md#egocentric-observation-gameobservationegocentricpy)).
- **Settings**: the choices of a room that its game master can change
  ([settings](backend/game-master.md#settings)).
- **Game master**: the player or spectator of a room who may manage its bots and change its settings
  ([game master](backend/game-master.md#game-master)).
- **Spectator**: a person in a room without a player object, who watches; it joined as one or
  switched to it ([role switch](backend/rooms.md#role-switch)).
- **Role switch**: a person in a room changes between playing and spectating, on the same connection
  ([role switch](backend/rooms.md#role-switch)).
- **Bot player**: a player that joined with `isBot: true` ([bot players](backend/bot-api.md#bot-players)).
- **Training room**: a room created with training options, which may run faster than real time
  ([training mode](backend/training-step.md#training-mode)).
- **Stepped room**: a training room with a manual clock that advances only through the training
  step API; a **step** applies inputs and runs a number of ticks
  ([stepped rooms](backend/training-step.md#stepped-rooms)).
- **Sim clock**: a room's source of "now" for the simulation
  ([physics](backend/physics.md#extrapolation)).
- **Owner** and **peer**: the backend pod that holds a room, and any pod of the same deployment
  ([several pods](backend/concurrency.md#several-pods)).
- **Room directory**: what a backend pod knows about which peer owns which rooms
  ([room directory](backend/concurrency.md#room-directory)). Not a map, which is a level.
- **SIEM event** and **client limit**: an OTLP log record about the game, and how often one
  client may do one thing ([SIEM events and client limits](backend/siem-and-limits.md)).
- **Learner**, **snapshot**, **generation** and **opponent pool**: the network being trained, a
  frozen copy of it in the registry, the registry's number for a model, and the models an
  episode's opponent is drawn from
  ([self-play](bot/training.md#self-play-trainingself_playpy)).
- **Curriculum** and **curriculum gate**: ordered training steps against opponents, and the win
  rate a step's model must reach before the next ([opponents](bot/training.md#opponents)). Not the
  champion gate, which a lineup spec's `gate` names.
- **Scenario** and **scenario deck**: what a training room is created with, a map, and the shuffled
  order that gives each map an equal share ([stepped vector
  environment](bot/gym.md#stepped-vector-environment-gymstepped_envpy)).
- **Outcome** and **win rate**: how an episode ended for the agent, and wins over completed
  episodes ([termination](bot/termination.md#termination-gameterminationpy)).
- **Match format** and **kill-target match**: how a training room plays an episode (one life, last
  one standing or kill target), and a match in which players respawn and the first player to a set
  number of kills wins ([termination](bot/termination.md#termination-gameterminationpy)).
- **Arrows-held reward** and **self-landing**: a reward for the change in the arrows a bot holds, and
  an arrow that comes to rest beside its shooter, which can cost a penalty
  ([reward function](bot/gym.md#reward-function-gamerewardpy)).
- **Slot network**: a policy network with one shared encoder per kind of observation slot (players,
  arrows) and a small convolution over the map patch, chosen with `network.kind: slots`
  ([network kinds](bot/training.md#network-kinds-slot_networkpy)).
- **Seat**, **lineup** and **lineup spec**: one opponent player in a room, the seats of one
  worker's rooms, and the YAML file a lineup trainer run reads
  ([lineup trainer](bot/lineups.md#lineup-trainer-traininglineups)).
- **Lineage** and **challenger run**: the champions of one difficulty, and one lineup run that
  tries to produce the next champion ([champion pipeline](bot/evaluation-and-champions.md#champion-pipeline-trainingchampion_pipelinepy)).
- **Recipe** and **recipe version**: the settings that decide how a lineage's models are trained
  (network, PPO settings, schedules, rewards, opponent sampling, scenarios and their episodes,
  decision steps and episode limit, but not the gate, seed, budget, room count, snapshot and
  checkpoint intervals, evaluation settings or notes), and the number the pipeline config gives them
  ([champion
  pipeline](bot/evaluation-and-champions.md#champion-pipeline-trainingchampion_pipelinepy)).
- **Champion**, **champion gate** and **cell**: a model the champion pipeline promoted, the cells
  a model must all pass to become the next champion, and one measured rate in it
  ([champion gate](bot/champion-gate.md#champion-gate-trainingchampion_gatepy)).
- **Difficulty**: `easy`, `medium` or `hard`. In the champion pipeline, the name of a decision
  interval ([champion gate](bot/champion-gate.md#champion-gate-trainingchampion_gatepy)); for
  a live bot, the level a game master picks ([Bot Service](bot/bots-and-service.md#bot-service-service)).
- **Difficulty map** and **difficulty mark**: which bot the Bot Service plays for each difficulty,
  and the end of such a bot's name, such as " (H)"
  ([Bot Service](bot/bots-and-service.md#bot-service-service)).
- **Pairing** and **balance evaluation**: two difficulties, the harder and the easier, whose
  champions play each other 1v1, and one run over the configured pairings with a verdict for each
  ([balance evaluation](bot/balance.md#balance-evaluation-trainingbalancepy)).
- **Hiding test** and **input group**: matches between a model and an unmodified copy of itself in
  which one input group of the model's observation is set to 0, and the named set of observation
  features that is hidden together ([hiding
  test](bot/hiding-test.md#hiding-test-traininghiding_testpy)).
