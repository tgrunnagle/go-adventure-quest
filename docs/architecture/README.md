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
physics in a tick loop (50 Hz by default), and sends state to clients over WebSocket. A world has a room for each
of its zones, the maps between which heroes walk, and with a database it is saved and outlasts them. Players, the
Bot Service's bots and, for the enemies of a live quest room, its enemy controller send inputs over
WebSocket; training sends the inputs of every room of an
environment over HTTP, in one training step request. A room has a game master who manages its
settings and bots, and can be a training room that runs faster than real time or a stepped room that
advances only when the trainer steps it. The engine runs the rooms, and the rules are those of the game
behind it: the quest, a co-op game on maps larger than the
screen. Most of its enemies follow a simple script or a model; a script-only enemy
follows a script that finds its way around walls (`backend/pkg/quest/raid.go`, `stalk.go`, `boss.go`, `paths.go`).

- [Backend overview and directory tree](backend/overview.md): summary, tech stack, source tree,
  extension points
- [The seam between the engine and the game](backend/ruleset.md): the `Game`, `Ruleset` and `Room`
  interfaces, and when a room calls the rules
- [Server, rooms and events](backend/rooms.md): `Server`, `GameRoom` lifecycle and tick loop,
  usernames and joining again, players without a connection, the event system, object management
- [Worlds](backend/worlds.md): what is saved in Postgres and when, going to sleep and waking, one server for a
  database
- [Zones and passages](backend/zones.md): the maps of a world, the way of a hero from one to another, travel between fires, gates and
  their levers, what belongs to a zone and what to the world
- [Login](backend/login.md): accounts and access tokens, the settings, what is checked where, Keycloak in compose
- [Settings and the game master](backend/game-master.md)
- [The quest](backend/quest.md): the co-op game: heroes, enemies, attacks, bolts, checkpoints,
  what a player sees, state keys and events
- [The enemies of the quest and their scripts](backend/enemies.md): what an enemy does by itself, the marauder and the hunter, path
  finding, enemies that follow inputs
- [The boss of the quest](backend/boss.md): the Warden, its hall, its two attacks, and what it leaves
- [The main quest](backend/main-quest.md): its chapters, the goal of a hero, the last words of a boss, who has fallen in which zone
- [Stamina, the dodge roll and the guard](backend/defence.md): what attacks, rolls and blocks cost, i-frames,
  guard break, parry and stagger, when an attack settles whether it hurts a hero, and what counts on a slow connection
- [Items of the quest](backend/items.md): weapons and attack sets, items on the ground and held, picking
  up, equipping and dropping
- [NPCs and conversations](backend/npcs.md): who talks on the maps, the files with their lines, the side stories, the facts that heroes keep, conditions, rewards, when a conversation begins and ends
- [Experience, levels, attributes and skills](backend/progression.md): what a kill gives, who gets it, the levels, what their points give
- [Mana and spells](backend/spells.md): what a spell costs, those of Fire, Frost and Lightning, slows, the chain, explosions
- [Control of enemies in live games](backend/enemy-control.md): the Bot Service's enemy controller, its token
  and messages, and the fallback to the script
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
- [Physics](backend/physics.md): units, collision detection, moving among walls, the sim clock
- [SIEM events and client limits](backend/siem-and-limits.md)
- [Maps](backend/maps.md)

## bot2

The Python framework in `bot2/` trains models with Stable-Baselines3's PPO on a stepped vector
environment: one HTTP request steps every room of the environment. It trains for one game for now, the
quest, where the learner is an enemy that fights a party of scripted heroes. Self-play, model opponents,
curricula and bot players are for a game whose learner is a player, and have none for now. Models live in a
versioned registry, and the Bot Service plays them in live rooms, as enemies of the quest.

- [bot2 overview, directory tree and data flow](bot/overview.md): summary, source tree, the game adapter,
  the learner, data flow, key defaults, patterns, dependencies, extension points
- [Data models](bot/data-models.md): constants, the state of a room, the messages of the APIs
- [Gym environment](bot/gym.md): the stepped vector environment, its opponents, scenarios and resets
- [Training enemies of the quest](bot/quest-training.md): the learning enemy, its party, controls,
  observation, reward and config
- [Training orchestration, self-play and opponents](bot/training.md): orchestrator and its config,
  which games have a player as the learner, self-play and the opponent pool, opponents and curricula
- [Evaluation](bot/evaluation.md): outcomes, win rates, `bot model evaluate`
- [Model registry and metrics](bot/registry.md)
- [Game client, bots and Bot Service](bot/bots-and-service.md): the async game client, the bot that plays
  a model as a player, the Bot Service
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
- [Game engine and state](frontend/engine.md): `GameModule`, `GameStateManager`, the camera and its projection,
  animations, constants
- [Input and aim](frontend/input.md): keyboard, mouse and controller, the walk keys turned for the server, aiming
- [Prediction of the own hero](frontend/prediction.md): what the page shows before the server has answered, the numbers of
  the inputs, the correction
- [Game objects](frontend/objects.md)
- [Rendering: sprites, blocks and render order](frontend/rendering.md)
- [Figures: poses, clips and layers](frontend/figures.md)
- [Effects, kill feed, main quest and sounds](frontend/effects.md)
- [React application](frontend/react-app.md): routing, landing page, game page, overlay and menu, the list of worlds, the way
  back into a world
- [Talk window](frontend/talk-window.md): the prompt at an NPC, the window with the conversation, its keys
- [Travel window](frontend/travel-window.md): the prompt at a fire, the window with the fires to travel to, their names
- [Login in the page](frontend/login.md): signing in and out, renewing the token
- [API client and WebSocket communication](frontend/protocol.md)
- [Build configuration](frontend/build.md)

## Where to look

| Task | Topic file | Code entry point |
|---|---|---|
| Add or change an HTTP endpoint | [backend/http-api.md](backend/http-api.md) | `backend/pkg/engine/server/routes.go`, `http_handlers.go` |
| Change bot players, adding bots or the Bot Action API | [backend/bot-api.md](backend/bot-api.md) | `backend/pkg/engine/server/http_handlers.go`, `bot_lists.go` |
| Add or change a WebSocket message | [backend/websocket.md](backend/websocket.md), [frontend/protocol.md](frontend/protocol.md) | `backend/pkg/engine/server/message_handlers.go`, `frontend/public/GameModule.js` |
| Change the rules of a room: actions, statistics, spawns, reset | [backend/ruleset.md](backend/ruleset.md) | `backend/pkg/engine/ruleset.go`, `backend/pkg/quest/rules.go` |
| Change how a room ticks | [backend/rooms.md](backend/rooms.md) | `backend/pkg/engine/server/game_room.go` |
| Change what a name or an account stands for, or how a player joins again | [backend/rooms.md](backend/rooms.md#usernames), [backend/items.md](backend/items.md#death-leaving-and-reset) | `backend/pkg/engine/server/username.go`, `world.join()` and `admit()` in `world.go`, `backend/pkg/quest/item.go` |
| Change when a player without a connection leaves | [backend/rooms.md](backend/rooms.md#without-a-connection) | `backend/pkg/engine/server/lost_players.go` |
| Change what a world keeps, when it is saved, or how it wakes | [backend/worlds.md](backend/worlds.md) | `backend/pkg/engine/server/worlds.go`, `world_saver.go`, `backend/pkg/quest/saved.go` |
| Change how a hero goes from one zone to another, or what it takes along | [backend/zones.md](backend/zones.md), [frontend/protocol.md](frontend/protocol.md#into-another-zone) | `backend/pkg/engine/server/zones.go`, `world.go`, `backend/pkg/quest/passage.go`, `handleRejoinGameResponse()` in `frontend/public/GameModule.js` |
| Change who may play, or how a login is checked | [backend/login.md](backend/login.md), [frontend/login.md](frontend/login.md) | `backend/pkg/login/`, `backend/pkg/engine/server/login.go`, `frontend/src/login.js` |
| Change the tables or the SQL | [backend/worlds.md](backend/worlds.md#the-database) | `backend/pkg/store/store.go` |
| Change room settings or the game master | [backend/game-master.md](backend/game-master.md) | `backend/pkg/engine/server/settings.go`, `settings_handlers.go`, `game_master.go` |
| Change how actors move among walls | [backend/physics.md](backend/physics.md#movement-seen-from-above) | `backend/pkg/engine/movement/slide.go` and its copy `frontend/public/Movement.js`, `backend/pkg/engine/grid/grid.go` |
| Change the quest: heroes, enemies, attacks, checkpoints | [backend/quest.md](backend/quest.md), [backend/enemies.md](backend/enemies.md) | `backend/pkg/quest/rules.go`, `actor.go`, `bolt.go`, `brain.go` |
| Change stamina, the dodge roll, the guard of heroes or shieldbearers, the parry or when an attack hurts | [backend/defence.md](backend/defence.md) | `backend/pkg/quest/stamina.go`, `roll.go`, `guard.go`, `hold.go`, `bolt.go`, `rules.go`, `kinds.json` |
| Change the numbers of the quest, or add a kind of enemy | [backend/quest.md](backend/quest.md#actors) | `backend/pkg/quest/kinds.json`, `kinds.go`, and its copy `bot2/src/bot/game/quest/kinds.json` |
| Change how the marauder or the hunter fights, or how a script-only enemy finds its way | [backend/enemies.md](backend/enemies.md#script-only-enemies) | `backend/pkg/quest/raid.go`, `stalk.go`, `paths.go` |
| Change the Warden, or add a boss | [backend/boss.md](backend/boss.md) | `backend/pkg/quest/boss.go`, `kinds.json`, `items.json`; `frontend/public/game_objects/ActorGameObject.js` |
| Change the main quest: its chapters, goals or last words | [backend/main-quest.md](backend/main-quest.md), [frontend/effects.md](frontend/effects.md#the-main-quest-storyjs) | `backend/pkg/quest/story.json`, `story.go`; `frontend/public/Story.js` |
| Change how the Bot Service controls enemies in live games | [backend/enemy-control.md](backend/enemy-control.md), [bot/enemy-service.md](bot/enemy-service.md) | `backend/pkg/engine/server/enemy_control.go`, `bot2/src/bot/service/enemy_controller.py` |
| Change which model plays a kind of enemy in live games | [bot/enemy-service.md](bot/enemy-service.md) | `bot2/src/bot/service/enemy_assignment.py` |
| Change the levels, attributes or skills of heroes, or what a kill gives | [backend/progression.md](backend/progression.md), [frontend/react-app.md](frontend/react-app.md#hero-window) | `backend/pkg/quest/progression.json`, `progression.go`, `attributes.go`, `skills.go`, `actor.go` (`Actor.numbers()`), `kinds.json`; `frontend/public/Progression.js`, `frontend/src/components/HeroWindow.js` |
| Change what an active skill or a spell does, mana, or a skill's cooldown, slots, look or sound | [backend/progression.md](backend/progression.md#active-skills), [backend/spells.md](backend/spells.md), [frontend/input.md](frontend/input.md), [frontend/objects.md](frontend/objects.md#individual-game-objects) | `backend/pkg/quest/progression.json`, `active.go`, `mana.go`, `slow.go`, `chain.go`, `bolt.go` (`explode()`), `challenge.go`, `hotbar.go`, `rules.go`; `frontend/public/Progression.js`, `GameModule.js` (`useSlot()`, `assignSlot()`), `Prediction.js`, `Weapons.js` (`SKILL_LOOKS`), `ExplosionEffects.js`, `NovaEffects.js`, `ChainEffects.js`, `Sounds.js` |
| Change the weapons of heroes, or what they do with items | [backend/items.md](backend/items.md), [frontend/react-app.md](frontend/react-app.md#inventory-window) | `backend/pkg/quest/items.json`, `weapons.go`, `item.go`, and its copy `bot2/src/bot/game/quest/items.json`; `frontend/public/Weapons.js` |
| Add an NPC, a fact or a reward, or change what one says | [backend/npcs.md](backend/npcs.md), [frontend/talk-window.md](frontend/talk-window.md) | `backend/pkg/quest/npcs/`, `npcs.go`; `frontend/public/Talk.js`, `frontend/public/game_objects/NpcGameObject.js`, `frontend/src/components/TalkWindow.js` |
| Change how heroes travel between fires, or name a fire | [backend/zones.md](backend/zones.md#travel), [backend/maps.md](backend/maps.md#fires), [frontend/travel-window.md](frontend/travel-window.md) | `backend/pkg/quest/travel.go`, `fires.go`, `maps/*.json`; `frontend/public/Travel.js`, `frontend/src/components/TravelWindow.js` |
| Change the zone map | [frontend/react-app.md](frontend/react-app.md#zone-map) | `frontend/public/ZoneMap.js`, `backend/pkg/engine/server/party.go` |
| Change blocks | [backend/blocks.md](backend/blocks.md) | `backend/pkg/engine/game_objects/block_game_object.go` |
| Add or change a map, a passage between two, or a gate | [backend/maps.md](backend/maps.md), [backend/zones.md](backend/zones.md#gates) | `backend/pkg/quest/maps/`, `backend/pkg/engine/game_maps/`, `backend/pkg/quest/gate.go`, `bot2/src/bot/models/scenarios.py` |
| Change locking or multi-pod routing | [backend/concurrency.md](backend/concurrency.md) | `backend/pkg/engine/server/server.go`, `peers.go`, `room_directory.go` |
| Change a deployment (compose) | [backend/concurrency.md](backend/concurrency.md#several-pods), [backend/worlds.md](backend/worlds.md#the-database), [backend/login.md](backend/login.md#keycloak-in-compose), [bot/bots-and-service.md](bot/bots-and-service.md#bot-service-service) | `docker-compose.yaml`, `keycloak/`, `Taskfile.yml` |
| Change the training step API or stepped rooms | [backend/training-step.md](backend/training-step.md), [bot/gym.md](bot/gym.md) | `backend/pkg/engine/server/http_handlers.go`, `bot2/src/bot/gym/stepped_env.py` |
| Add or change a SIEM event or a client limit | [backend/siem-and-limits.md](backend/siem-and-limits.md) | `backend/pkg/engine/server/siem_events.go`, `client_limits.go` |
| Change what the training framework needs from a game | [bot/overview.md](bot/overview.md#the-game-adapter) | `bot2/src/bot/adapter.py`, `bot2/src/bot/game/__init__.py` |
| Change how enemies of the quest are trained: observation, reward, party | [bot/quest-training.md](bot/quest-training.md) | `bot2/src/bot/game/quest/`, `bot2/src/bot/gym/quest_env.py`, `bot2/config/quest.yaml` |
| Change training, self-play or opponents | [bot/training.md](bot/training.md) | `bot2/src/bot/training/orchestrator.py`, `self_play.py` |
| Change how models are evaluated | [bot/evaluation.md](bot/evaluation.md) | `bot2/src/bot/training/policy_rollout.py`, `bot2/src/bot/cli/commands/model.py` |
| Change the model registry | [bot/registry.md](bot/registry.md) | `bot2/src/bot/training/registry/` |
| Change training metrics or the dashboard | [bot/registry.md](bot/registry.md#metrics-logging-trainingmetrics), [bot/cli-and-config.md](bot/cli-and-config.md#dashboard-dashboard) | `bot2/src/bot/training/metrics/`, `bot2/src/bot/dashboard/` |
| Change bot2's game client, its bot players or the Bot Service | [bot/bots-and-service.md](bot/bots-and-service.md) | `bot2/src/bot/bots/`, `bot2/src/bot/client/`, `bot2/src/bot/service/` |
| Add or change a CLI command | [bot/cli-and-config.md](bot/cli-and-config.md) | `bot2/src/bot/cli/` |
| Change when an animation shows which frame | [frontend/objects.md](frontend/objects.md#clips-animationjs) | `frontend/public/Animation.js`, `Weapons.js`, `game_objects/ActorGameObject.js` |
| Change how a hero moves or looks, or draw a new weapon or something worn | [frontend/figures.md](frontend/figures.md) | `frontend/scripts/poses.js`, `hero.js`, `generate-actor-art.js`, `frontend/public/Clips.js`, `Equipment.js` |
| Draw a new type of object | [frontend/objects.md](frontend/objects.md#renderers-registryjs) | `frontend/public/game_objects/registry.js` |
| Change how the client applies updates | [frontend/engine.md](frontend/engine.md) | `frontend/public/GameStateManager.js` |
| Change the client's input, gamepad or aiming | [frontend/input.md](frontend/input.md) | `frontend/public/GameModule.js`, `WalkKeys.js`, `Gamepad.js`, `Aim.js` |
| Change how the own hero is shown before the server answers | [frontend/prediction.md](frontend/prediction.md) | `frontend/public/Prediction.js`, `Movement.js`, `backend/pkg/quest/moves.go` |
| Change the client's camera, projection, view or overlay scale | [frontend/engine.md](frontend/engine.md#camera-camerajs) | `frontend/public/Camera.js`, `View.js` |
| Change the menu or what else lies over the game | [frontend/react-app.md](frontend/react-app.md#overlay-and-menu) | `frontend/src/components/GameWrapper.js`, `GameMenu.js` |
| Change the client's HTTP calls | [frontend/protocol.md](frontend/protocol.md) | `frontend/src/Api.js` |
| Change drawing, sprites, room themes or render order | [frontend/rendering.md](frontend/rendering.md) | `frontend/public/Sprites.js`, `BlockLayer.js`, `Walls.js`, `RoomThemes.js` |
| Change effects, the kill feed or sounds | [frontend/effects.md](frontend/effects.md) | `frontend/public/KillEffects.js`, `DefenceEffects.js`, `ExplosionEffects.js`, `NovaEffects.js`, `ChainEffects.js`, `KillFeed.js`, `Sounds.js` |
| Change the list of worlds in the lobby | [frontend/react-app.md](frontend/react-app.md#the-list-of-worlds) | `frontend/src/worlds.js`, `play.js`, `components/WorldList.js` |
| Change how a page comes back into its world | [frontend/react-app.md](frontend/react-app.md#the-way-back) | `frontend/src/useWayBack.js` |
| Change the lobby or the game page | [frontend/react-app.md](frontend/react-app.md) | `frontend/src/pages/` |
| Change the frontend build or its config | [frontend/build.md](frontend/build.md) | `frontend/package.json`, `frontend/craco.config.js` |

## Glossary

Each term links to the section that defines it.

- **Ruleset**: the rules of one room, which the game supplies and the engine calls
  ([the seam between the engine and the game](backend/ruleset.md)).
- **Quest**: the game that the server plays ([the quest](backend/quest.md)).
- **World**: a place with a code and a password that outlasts its rooms: it is saved, and whoever has the code
  and the password opens it again ([worlds](backend/worlds.md)).
- **Zone**: one map of a world, with a room of its own while the world is awake ([zones and
  passages](backend/zones.md)).
- **Zone map**: the window that shows the outline of the zone and where its players are
  ([zone map](frontend/react-app.md#zone-map)). It is not a map, which is a level.
- **Passage**: a place of a map that leads to a passage of another zone ([passages](backend/zones.md#passages)).
- **Gate**: a wall across a way in a zone, which a hero or the fall of a boss opens for good ([gates](backend/zones.md#gates)).
- **Lever**: the place where a hero opens a gate ([gates](backend/zones.md#gates)).
- **Awake** and **asleep**: a world is awake while it has rooms, and otherwise asleep, only in the database
  ([worlds](backend/worlds.md)).
- **Actor**, **hero** and **enemy**: whoever has health in the quest, played by a person or by a
  script ([actors](backend/quest.md#actors)).
- **Faction**: the side of an actor; those of one side cannot harm each other
  ([actors](backend/quest.md#actors)).
- **Footprint**: the circle on the ground that an actor takes up, with its radius (`rad`). Blows hit it, and not the figure
  that is drawn ([attack mechanics](backend/quest.md#attack-mechanics)).
- **Locked target**: the enemy that the aim of a player follows after a press of Z, until the lock ends. Only the page of that player
  knows it. Not the target of an enemy, which is the hero that it is after ([the lock](frontend/input.md#aim-aimjs)).
- **Attack mechanic**: how the blow of an attack reaches others: a sweep, a shot, a charge, a taunt or a chain
  ([attack mechanics](backend/quest.md#attack-mechanics)).
- **Bolt**: what an archer, a hunter, a bow or a spell shoots in the quest ([attack mechanics](backend/quest.md#attack-mechanics)).
- **Stamina**: what a hero spends on attacks, active skills but spells, rolls and blocked blows, and a shieldbearer on blocked blows, and
  gets back after a pause
  ([stamina](backend/defence.md#stamina)).
- **Mana**: what a hero spends on spells. It comes back all the time ([mana](backend/spells.md#mana)).
- **Roll**: the dodge of a hero: a quick move in one direction, and then a moment of standing
  ([the roll](backend/defence.md#the-roll)).
- **Part**: a stretch of what an actor does: the wind-up, strike or recovery of an attack, or the move or the crouch of a roll
  ([its state keys](backend/defence.md#state-keys-and-event)).
- **Clip**: the frames that show what an actor does, with a stretch for each part ([clips](frontend/objects.md#clips-animationjs)).
- **Pose**: how the body of a hero is held in one frame of a clip: where its hips, hands and feet are, and how it is
  turned ([from a pose to a picture](frontend/figures.md#from-a-pose-to-a-picture)).
- **Layer**: the pictures of the body of a hero, or of one thing that it holds or wears, in the poses of the body, in a sheet of their own ([layers](frontend/figures.md#layers)).
- **I-frames**: the first 300 ms of a roll, in which no attack hurts the hero
  ([the roll](backend/defence.md#the-roll), [when an attack settles](backend/defence.md#when-an-attack-settles)).
- **Guard**: what a hero or a shieldbearer holds up against blows from the front. A blocked blow costs stamina in place of health
  ([the guard](backend/defence.md#the-guard)).
- **Guard break**: a blow that costs more stamina than who guards has left: the rest hurts, and that one is
  staggered ([the guard](backend/defence.md#the-guard)).
- **Shieldbearer**: the kind of enemy that guards ([the guard of an enemy](backend/defence.md#the-guard-of-an-enemy)).
- **Parry**: to raise the guard just before a blow, which then costs nothing and staggers the attacker
  ([the parry](backend/defence.md#the-parry)).
- **Stagger**: a time in which an actor can do nothing, after a guard break, as its blow is parried, or when a Bash harms it
  ([the stagger](backend/defence.md#the-stagger)).
- **Seen time**: the sim time that a page showed as its player pressed something, from which a roll and a guard count
  ([seen time](backend/defence.md#seen-time)).
- **Hold**: how long a blow that touches a hero waits before it is settled, by how late the inputs of its player come
  ([the hold](backend/defence.md#the-hold)).
- **Prediction**: what the page shows of its own hero before the server has answered, by replaying the inputs that the server did not have yet
  ([prediction](frontend/prediction.md)).
- **Correction**: how a hero that the page has predicted wrongly gets to its place without a jump
  ([the correction](frontend/prediction.md#the-correction)).
- **Item**: something of the quest that lies on the ground or that one hero holds; for now each is a
  weapon ([items](backend/items.md#items)).
- **Weapon**: what a hero fights with: the sword, or an item that it has equipped. It has a damage range, an
  attack set, and maybe numbers of its own in place of those of the set ([weapons and attack sets](backend/items.md#weapons-and-attack-sets)).
- **Damage range**: the least and the most damage of a weapon, from which each attack draws one number as its wind-up begins
  ([weapons and attack sets](backend/items.md#weapons-and-attack-sets)).
- **Attack set**: the attacks that weapons of a sort have in common, by their slots: `melee` or `ranged`. A weapon can replace their numbers
  ([weapons and attack sets](backend/items.md#weapons-and-attack-sets)).
- **Inventory**: all the items that a hero holds, and the window that shows them
  ([items](backend/items.md), [inventory window](frontend/react-app.md#inventory-window)).
- **Experience** and **level**: what the living heroes of a zone and those who harmed an enemy get when it dies, and the
  number from 1 to 20 that follows from it ([progression](backend/progression.md)).
- **Attribute**: Strength, Dexterity, Constitution or Intelligence of a hero, a number that makes its blows or spells harder or its health,
  stamina or mana more ([attributes](backend/progression.md#attributes)). Not an attribute of a [SIEM event](backend/siem-and-limits.md).
- **Attribute point**: what each level after the first gives three of. A player spends one to raise an attribute of its hero by 1, and can
  take it back ([actions with attributes](backend/progression.md#actions-with-attributes)).
- **Skill**: something that a hero can learn, with a rank from 0 to 5. A passive one makes it better all the time ([skills](backend/progression.md#skills)).
- **Active skill**: a skill that is an attack of its own, which the player starts, such as Bash ([active skills](backend/progression.md#active-skills)).
- **Spell**: an active skill that costs mana in place of stamina and works with any weapon, such as Firebolt ([spells](backend/spells.md#spells)).
- **Slow**: a time in which an enemy walks at half its speed, after a spell of Frost has harmed it ([slows](backend/spells.md#slows)). Heroes are never slowed.
- **Chain**: the strikes of Chain Lightning, from one enemy to the next ([the chain](backend/spells.md#the-chain)).
- **Cooldown**: the time after the start of an active skill in which the hero cannot start it again
  ([active skills](backend/progression.md#active-skills)).
- **Hotbar**: the four slots of a hero for its active skills, which the keys 1 to 4 use ([slots](backend/progression.md#slots)).
- **Taunt**: what makes enemies turn on a hero and, for 6 s, follow no inputs ([Challenge](backend/progression.md#challenge)).
- **Rank**: how many skill points are in a skill ([skills](backend/progression.md#skills)).
- **Skill tree**: a group of skills, some of which need another one first: Blade, Bow, Endurance, Fire, Frost or Lightning ([skills](backend/progression.md#skills)).
- **Skill point**: what each level after the first gives one of, and a rank of a skill costs. A player can take it back
  ([actions with skills](backend/progression.md#actions-with-skills)).
- **Controlled enemy**: an enemy that follows outside inputs in place of its script, in training or from an
  enemy controller, while it is **engaged**, which means that it has a target
  ([controlled enemies](backend/enemies.md#controlled-enemies)).
- **Script-only enemy**: an enemy of a kind that no inputs can control, with a script of its own that finds
  its way around walls: the marauder, the hunter or a boss ([script-only enemies](backend/enemies.md#script-only-enemies)).
- **Boss**: an enemy with several attacks that stays in its **hall** and leaves a weapon the first time that it dies. The only one is the
  **Warden** ([the boss](backend/boss.md)).
- **Fallen**: what a boss is that has died at least once in the life of the world, also if it is back ([who has
  fallen](backend/main-quest.md#who-has-fallen)).
- **Chapter**: a step of the main quest, which ends as its boss falls ([the main quest](backend/main-quest.md)).
- **Goal**: the text that tells a player what to do next in the main quest ([the goal](backend/main-quest.md#the-goal)).
- **Hunter**: the script-only kind with a shot, which aims where a hero will be and moves between its shots
  ([the hunter](backend/enemies.md#the-hunter)).
- **Firing place**: ground from which a hunter can hit its hero, neither too near nor too far away and not where
  it last shot ([the hunter](backend/enemies.md#the-hunter)).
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
- **Travel**: the way of a hero from one fire to another that it has touched, at once and from zone to zone
  ([travel](backend/zones.md#travel), [travel window](frontend/travel-window.md)).
- **NPC**: somebody on a map who talks with heroes and has no part in the fights, or something to look at, whose lines describe it
  ([NPCs](backend/npcs.md)).
- **Conversation**: what a hero and an NPC say to each other: a line of the NPC at a time, with choices that lead to the next one
  ([conversations](backend/npcs.md#the-actions), [talk window](frontend/talk-window.md)).
- **Fact**: what a choice in a conversation notes about a hero, until a reset. Lines and choices of NPCs can depend on it
  ([facts and conditions](backend/npcs.md#facts-and-conditions)).
- **Reward**: the experience or the weapon that a hero gets once, along with a fact ([rewards](backend/npcs.md#rewards)). Not the reward of
  training, which is a number for the learner ([training enemies](bot/quest-training.md)).
- **View**: the part of a map that the client shows, in the shape of the window and at most 800×450 px. The **camera** keeps
  the player's hero in its middle ([camera](frontend/engine.md#camera-camerajs)).
- **Projection**: where a place on the ground is on the screen, which shows the world from an angle. A square cell is a diamond there, and
  walls stand up from the ground ([camera](frontend/engine.md#camera-camerajs)).
- **Overlay**: what lies over the game in the window: the HUD, the names and the kill feed on the canvas, at the overlay scale
  ([camera](frontend/engine.md#camera-camerajs)), and the page's texts, buttons and windows
  ([overlay and menu](frontend/react-app.md#overlay-and-menu)).
- **Menu**: the window over the game with the world's code, the settings with the sound, the bots, the controls and Exit Game,
  which Escape opens ([overlay and menu](frontend/react-app.md#overlay-and-menu)).
- **Settings**: the choices of a room that its game master can change
  ([settings](backend/game-master.md#settings)).
- **Game master**: the player of a room who may manage its bots and change its settings
  ([game master](backend/game-master.md#game-master)).
- **Spectator**: a connection to a training room without a hero, which gets the whole map. It joined as
  one and stays one ([spectators](backend/rooms.md#spectators)).
- **Account**: who somebody is at the login provider ([login](backend/login.md#login)). With login the hero of a
  player belongs to it ([whose hero it is](backend/worlds.md#whose-hero-it-is)).
- **Access token**: what the provider signs to say which account sends a request ([login](backend/login.md#login)).
- **Player token**: what the server gives a player of a room, and no proof of an account
  ([login](backend/login.md#login)).
- **Username**: the name that a player joins with, with login that of its account. Without login it stands for one hero in one
  world, which keeps its items, checkpoint, fires, experience, attributes, skills and facts when its player leaves ([usernames](backend/rooms.md#usernames)).
- **Bot player**: a player that joined with `isBot: true` ([bot players](backend/bot-api.md#bot-players)).
- **Training room**: a room created with training options, which may run faster than real time
  ([training mode](backend/training-step.md#training-mode)).
- **Stepped room**: a training room with a manual clock that advances only through the training
  step API; a **step** applies inputs and runs a number of ticks
  ([stepped rooms](backend/training-step.md#stepped-rooms)).
- **Sim clock**: a room's source of "now" for the simulation
  ([physics](backend/physics.md#sim-clock)).
- **Owner** and **peer**: the backend pod that holds a room, and any pod of the same deployment
  ([several pods](backend/concurrency.md#several-pods)).
- **Room directory**: what a backend pod knows about which peer owns which rooms
  ([room directory](backend/concurrency.md#room-directory)). Not a map.
- **SIEM event** and **client limit**: an OTLP log record about the game, and how often one
  client may do one thing ([SIEM events and client limits](backend/siem-and-limits.md)).
- **Learner**, **snapshot**, **generation** and **opponent pool**: the network being trained, a
  frozen copy of it in the registry, the registry's number for a model, and the models an
  episode's opponent is drawn from
  ([self-play](bot/training.md#self-play-trainingself_playpy)).
- **Curriculum** and **curriculum gate**: ordered training steps against opponents, and the win
  rate a step's model must reach before the next ([opponents](bot/training.md#opponents)).
- **Scenario** and **scenario deck**: what a training room is created with, a map, and the shuffled
  order that gives each map an equal share ([stepped vector
  environment](bot/gym.md#stepped-vector-environment-gymstepped_envpy)).
- **Outcome** and **win rate**: how an episode ended for the learner, and wins over completed
  episodes ([evaluation](bot/evaluation.md#evaluation-trainingpolicy_rolloutpy)).
- **Difficulty**: `easy`, `medium` or `hard`, how strong a bot player is, which a game master picks
  ([Bot Service](bot/bots-and-service.md#bot-service-service)).
- **Difficulty map** and **difficulty mark**: which model the Bot Service plays for each difficulty,
  and the end of such a bot's name, such as " (H)"
  ([Bot Service](bot/bots-and-service.md#bot-service-service)).
