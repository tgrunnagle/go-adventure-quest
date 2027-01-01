# Plan: port go-towerfall into go-adventure-quest

Goal: reuse go-towerfall's server engine, bot training and web client as the base of a top-down 2D
light-RPG souls-like with small-group co-op PvE, and remove or generalize what is specific to
TowerFall.

Source: `tgrunnagle/go-towerfall` at `50edde3` (`main`, 2026-12-27). File paths below are paths in
that repository.

**The port is complete.** All stages below are done, and the server, the client and bot2 play the quest only.
The sections up to the stages are the record of the port, and describe the code as it was when each was
written. What comes next are the [milestones](#after-the-port-game-milestones).

## Approach

1. **Import everything at one pinned commit, then cut.** The first commit is an unmodified copy, so
   every later change shows up as a readable diff.
2. **Cut the leaf features first** (items, hazards, rounds, lava). What is left is a small archery
   game: a player, an arrow and blocks.
3. **Extract the engine/game seam while that archery game still runs.** Its tests are the safety net
   for the refactor.
4. **Build the top-down game behind the seam, move bot training to it, then delete the archery.**

The tempting alternative is to delete TowerFall first and build on what remains. It leaves the
riskiest refactor, splitting `GameRoom`, with no working game to test against.

## What the source gives us

| Area | Keep as engine | Generalize | Drop |
| --- | --- | --- | --- |
| Rooms and loop | `room_manager.go`, `event_manager.go`, `simclock/`, tick loop, `simLock` model, seeded random source | `game_room.go`, `object_manager.go` | `match.go`, `item_drops.go`, map rotation |
| Network | `server.go`, WebSocket envelope, `seq`/`simTimeMs` ordering, reconnect, `peers.go`, `room_directory.go`, `client_limits.go` | `message_handlers.go`, `types/api_types.go`, `http_handlers.go` | `SwitchTeam`, `ItemVote`, pause/resume endpoints |
| Objects and physics | `base_game_object.go`, `geo/`, wall push-out in `player_movement.go` | `teams.go` (`CanHarm` becomes factions), `player_game_object.go` | Gravity, jumps, wall jumps, stomps, edge wrap, all 16 item kinds, jump pads, spikes, crumbling platforms |
| Maps | Text layout parser, block merging, map metadata | Cell types, spawn points, map size | The eight shipped maps |
| Room roles | Spectating, bot players | Game master becomes world owner; `settings.go` keeps the mechanism only | Match settings, teams |
| Training | Stepped rooms, `POST /api/training/step`, `SteppedVecEnv` transport and seeding, PPO config, model registry, metrics, dashboard, lineup workers, Bot Service | Controls, observation, reward, termination, scenarios, rule-based bot | Shipped models, reference models, arrow-specific rewards |
| Web client | Connection, input loop, gamepad, state ordering, interpolation, `Sprites.js`, `Sounds.js`, block layer, React shell | `GameStateManager.js`, `GameModule.js`, lobby and game pages | Replay, crown, match score, lava, item vote, team switch, kill calls |
| Repo | Taskfile, compose, unit/integration/e2e layout, agent guides, docs checks | Names, architecture docs | See stage 0 |

Some TowerFall mechanics are close to souls-like ones and are worth adapting, not deleting:

| TowerFall | Becomes |
| --- | --- |
| Dash (duration, cooldown) | Dodge roll; add stamina cost and i-frames |
| Catch window and cooldown | Parry window and its recovery |
| Shot charge, cancel, over-charge | Heavy attack or bow draw |
| Grace after a shield pops | Invulnerability window |

## Constraints found in the code

These shape the plan, because the source assumes short matches in one-screen arenas.

1. **The game rules live inside the room.** `GameRoom` holds match, lava, team and item state, and
   `GameRoom.Handle` calls about a dozen `Resolve*` functions in a fixed order. This is the main
   thing to split.
2. **Nothing is persisted** (solved since: [worlds](../architecture/backend/worlds.md)). There is no database. A room is removed after 1 minute without a
   connected person, and a player is a random token that belongs to one room.
3. **Removed objects leak.** `GameObjectManager.removeLocked` leaves a `nil` entry that only a room
   reset clears. A persistent world never resets, so this must be fixed.
4. **Map objects get a new random ID on every load.** Saved state that refers to a chest or a door
   needs stable IDs.
5. **One screen, no camera.** Every map must have the same canvas size, 800x600 px on all shipped
   maps, and the client draws the whole room.
6. **Everyone receives every update.** `viewOf` already builds updates per recipient, but only for
   cloaking. It is the place to add area-of-interest filtering.
7. **Collision checks scan every object in the room.** Fine for an arena, not for many enemies.
8. **Commands get no answer.** `Key` and `Click` are fire-and-forget. Crafting and trading need a request
   ID and a success or error reply. Picking up, equipping and dropping do not: the next update shows
   whether they worked.
9. **Training is adversarial.** Self-play, the champion gate and the balance evaluation all measure
    win rates between players. That suits trained enemies, but the two sides are no longer equal:
    enemies and players have different bodies, moves and goals.
10. **Only players can be controlled.** The training step API and the Bot Service send actions for
    players, and each live bot is a player with its own WebSocket connection. Trained enemies need
    control of non-player actors, many per room.

## Target structure

```
backend/pkg/engine/     rooms, tick loop, objects, events, clock, network, peers, limits, training step
backend/pkg/engine/geo/
backend/pkg/quest/      rules: actors, combat, enemies, items, progression, maps
backend/pkg/store/      persistence
bot2/src/bot/           training framework, game-independent
bot2/src/bot/game/      controls, observation, reward, termination, scripted bot
frontend/public/engine/ connection, input, camera, state, sprites, sounds
frontend/public/game/   object renderers, HUD
frontend/src/           React: menus, inventory, crafting, trade windows
```

`engine` must not import `quest`; a test on the import graph enforces it.

### Backend seam

Settled in stage 2 and described in
[the seam between the engine and the game](../architecture/backend/ruleset.md): a `Game` supplies the
maps and makes a `Ruleset` for each room, and the rules use the room through a narrow `Room`. The
rooms and the network are in `engine/server`.

### Bot seam

Settled in stage 2 and described in
[the game adapter](../architecture/bot/overview.md#the-game-adapter): one `GameAdapter` supplies the
action space, the control mapping, the observation, the state parser, the reward and the end of an
episode.

### Client seam

A registry from `objectType` to renderer class, settled in stage 2 and described in
[renderers](../architecture/frontend/objects.md#renderers-registryjs). `GameStateManager` names no
class of an object.

## Stages

Each stage is one or more PRs, and the tests are green at the end of each.

### Stage 0: import

- Export the tracked files with `git archive 50edde3` and commit them unmodified, except for the
  exclusions below. Do not import the git history.
- Record the source commit in `docs/provenance.md`, so later engine fixes can be found with
  `git log 50edde3..` in go-towerfall and ported by hand.
- Leave out:
  - `bot2/models/` and `bot2/reference/`: models of another game, stored in Git LFS
  - `k8s/` and the release, release-image, image-scan and k8s workflows, until there is something to
    deploy
  - `tools/blender-mcp/` and `docs/images/`
- Fix what the exclusions break: the Taskfile, the CI gate, the Bot Service's difficulty map and the
  tests that load shipped models.

**Done when** backend, bot2 and frontend checks pass, and `task compose` serves a playable game.

### Stage 1: rename and cut the leaves

- Rename everything that could collide with go-towerfall on the same machine: compose project and
  image names, the `towerfall-fixed` slot and its ports 24000/24001, `TOWERFALL_*` variables, the
  `X-Towerfall-Forwarded` header, page titles and the Python package metadata.
- Keep the Go module name `go-ws-server` and the directory `bot2`. They are already generic, and
  keeping them makes porting upstream fixes easier.
- Delete, one PR per group, each across backend, client, bot2, tests and docs:
  1. Items, room effects, item drops and the item vote
  2. Jump pads, spikes and crumbling platforms
  3. Rounds, lava, map rotation, pause, awards, replay, crown and score
  4. Teams in live rooms. Keep `CanHarm` as the hook for factions, and keep teams in stepped rooms,
     which the lineup trainer and the champion gate use
- Keep self-play, the lineup trainer, the champion pipeline and gate, the balance evaluation and the
  hiding test. Trained enemies use them in stage 4.

**Done when** the game is free-play archery on one map, and a search for `towerfall` finds only the
provenance file.

### Stage 2: extract the seam

- Move the generic code to `engine`, the archery to `game`, and introduce `Ruleset`.
- Replace the fixed fields of `GameUpdate`, the player stats and the training step result with the
  ruleset's `RoomState` and `Stats`.
- Fix the leak of removed objects, and give map objects stable IDs.
- Let actions name any controllable actor, not only a player, in the training step API.
- Introduce `GameAdapter` in bot2 and the renderer registry in the client.

**Done when** the archery plays as before, the import-graph test passes, a two-object toy ruleset
runs in a test room, and training step throughput is no worse than before the stage.

### Stage 3: top-down base game

- New movement: eight directions, no gravity, no wrap, sliding along walls. Reuse the stepped move
  and push-out code.
- Maps of any size, a camera in the client, and a uniform grid for collision queries.
- Actors with health and a faction. One melee attack, one scripted enemy that chases and attacks,
  death and respawn at a checkpoint.
- Area-of-interest filtering in `viewOf`.
- Placeholder top-down pixel art in go-towerfall's style, drawn by its art scripts.

**Done when** a browser test shows two players in one world killing an enemy together, on a map
larger than the screen.

### Stage 4: trained enemies

- The policy controls an enemy. New controls, observation (players, allied enemies, the walls
  around it), reward and termination go behind `GameAdapter`. One model can play several kinds.
- The other side is a party of scripted player bots. Party bots exist for training and tests only.
- Wind-up times are rules of the game, so a policy can choose an attack but never skip its telegraph.
- The Bot Service controls the enemies of a live room over one connection per room, authenticated
  as a service. Enemies fall back to the scripted behaviour if it is unavailable.

**Done when** the training pipeline works, from a config to a registered and evaluated model of the
quest, and the runtime does: two players can fight a trained enemy in a live game.

How good the enemies are is left to a later milestone (I in the table below): a trained party with self-play between two
unequal sides, easy, medium and hard levels that differ in how often a policy decides, and a champion
gate and balance evaluation against a target clear rate per level. The goal there is a fair fight, not
the highest win rate.

### Stage 5: remove the archery

- Delete the archery ruleset, renderers, adapter, maps and tests.
- Rewrite `README.md`, `CLAUDE.md` and `docs/architecture/` for the new game.

**Done when** no arrow, stomp or jump code is left. Done: the port is complete. What was removed is in
[provenance](../provenance.md#the-removed-game).

## After the port: game milestones

Ordered so that each builds on the one before, but for combat (B), which begins before login (A): stamina and
the dodge need nothing of it.

| Milestone | Mechanics | Engine work it needs |
| --- | --- | --- |
| A. Login | Done: sign-in for invited friends only ([login](../architecture/backend/login.md)), and heroes that [belong to accounts](../architecture/backend/worlds.md#whose-hero-it-is) | OpenID Connect (see below) |
| B. Combat | Stamina, dodge with i-frames, parry, poise, light and heavy attacks, two weapons, one boss. Done: stamina and the dodge roll with i-frames, the guard and the parry ([defence](../architecture/backend/defence.md)), more than two weapons, and one boss, [the Warden](../architecture/backend/boss.md). The client [predicts](../architecture/frontend/prediction.md) the movement of its own hero. Open: poise, light and heavy attacks | Playtests at 100 to 150 ms round trip |
| C. Persistence | Done: [worlds](../architecture/backend/worlds.md) that sleep when everybody has left and are opened again with their code, with the items, weapons and checkpoints of their heroes, and the lobby lists the worlds of a browser. Heroes belong to accounts since the login of milestone A. There are no corpse runs: a dead hero keeps its items | `store` package on Postgres, a versioned document for each world |
| D. Loot | Item definitions and instances, inventory, weapons and armor, drop tables. Done: weapons as items of the map, each with an attack set, and picking them up, equipping and dropping them ([items](../architecture/backend/items.md)). Open: armor, instances with stats of their own, drop tables, a limit for the inventory | Item, enemy and recipe data in files, not code (done for enemies and weapons). Equipping needs no replies |
| E. Progression | Experience, levels, skill trees. Done: experience, levels, the attributes and skill trees that points of the levels go into, and four active skills that a player uses in a fight ([progression](../architecture/backend/progression.md)). Open: a hotbar that players fill, an active skill of the Endurance tree, mana and spells | Stat modifiers computed from gear and skills in one place |
| F. Crafting and NPCs | Recipes from loot, stations, NPC vendors, gold | Interaction prompts, React windows over the canvas |
| G. Player trading | Offer, confirm, swap | One database transaction per trade; each item instance has exactly one owner |
| H. World | Several zones, dungeons, more bosses. Done: three [zones](../architecture/backend/zones.md), one of them a dungeon with a gate, a shortcut and a [boss](../architecture/backend/boss.md) at its end. Open: more dungeons, more bosses | A world is a set of zones, each zone one room; players move between rooms |
| I. Fair enemies | Easy, medium and hard enemies, each in a target clear rate | A trained party, self-play with two unequal sides, a champion gate and balance evaluation by clear rate |

Persistence was built before login: a world is protected by its code and an 8-character password, and
its heroes belonged to usernames. Login came next, because the playtests are with friends, and the server
must not be open to everyone by then. With it heroes belong to accounts.

### Login

- **Any OpenID Connect provider**, chosen by configuration: issuer URL, client ID and audience. No
  code is specific to Keycloak.
- **Keycloak is the first provider**, run by compose with an imported realm: self-registration off. Its admin
  adds the players.
- **No credentials in the repository**, which is public. The realm file is committed without users and secrets, and
  `task compose` makes the admin's password.
- The browser uses the authorization code flow with PKCE. The backend verifies the access token
  against the provider's published keys. A WebSocket sends its token in the first message, not in
  the URL.
- An account is identified by its subject, not by its email or name. The issuer is not part of it, since it has the
  port, which compose may change: a server trusts one provider.
- A hero of a world belongs to an account, by that subject. A hero from before login goes to the first account with its
  name, and a world with heroes of accounts does not open without login.
- The Bot Service needs no login: it controls enemies with a token of the game server for one room.
- Turning login off, for training and tests, takes an explicit setting. A missing issuer stops the
  server instead of leaving it open.
- Watch out: the browser and the backend container reach Keycloak at different addresses, but the
  issuer in the token must match, and compose picks its ports dynamically.

Design choices to hold to from the start:

- **Zone = room.** It reuses the tick loop, locks and training rooms as they are, and keeps each
  simulation small. All zones of a world run on one server.
- **One writer per database.** The server that started last owns it, and every write of an older one is
  refused, so no two servers can have the same world and duplicate items. Before several backend pods run
  persistent worlds, each world needs an owner of its own in the database.
- **Item changes are saved immediately**, with the whole world in one document. Positions, health and enemy
  state are not saved.
- **Combat numbers live in data files**, so training can vary them and balancing needs no code change.

## Risks

| Risk | Mitigation |
| --- | --- |
| Splitting `GameRoom` breaks locking or determinism | Stage 2 changes structure only; keep the seeded-room and race tests, and run them with the race detector |
| Dodges and parries feel unfair under latency | Done for up to 200 ms from what the page shows to the arrival of the press: a roll and a guard count from the [seen time](../architecture/backend/defence.md#seen-time), and a blow on a hero waits for the [hold](../architecture/backend/defence.md#the-hold) of that hero. The page shows the own movement at once ([prediction](../architecture/frontend/prediction.md)), and a [step out of the way](../architecture/backend/defence.md#a-step-out-of-the-way) counts until the blow is settled. Browser tests play with a round trip of 150 ms. Left: the blows of heroes on enemies that have moved on, and longer delays |
| Training slows down with larger states | Measure steps per second in stages 2, 3 and 4; the grid and filtered views come before many enemies |
| Trained enemies are unfair or dull | Target clear rates instead of maximum wins; fixed telegraphs; scripted enemies stay available |
| Item duplication | Unique item instances, transactional moves, tests that crash between steps |
| Scope | Milestones A to D already make a playable game; E to H are separable |

## Relation to the existing Adventure Quest PRD

The `adventure-quest` repository has a PRD for the same theme built on Unreal, Steam and
player-hosted sessions. Its game design mostly holds here: combat, death, discovery, crafting and
progression. Its technical architecture does not. This game is 2D, top-down and in pixel art like
go-towerfall, the Go server is authoritative, worlds live on the server, and the client is a browser.

## Decisions

Made on 2026-12-27:

1. The Adventure Quest PRD's game design applies, without Unreal and Steam.
2. Trained bots are enemies, not companions.
3. Login uses a configurable identity provider, starting with Keycloak and seeded users, so that
   only invited friends can play.

Settled with milestone C: Postgres, for trades in transactions and several pods later.

## Baseline

Checked after stage 0 on Windows with Go 1.27.5 and Node 24.4.1: static checks, builds, all unit
tests and all bot2 integration tests pass, the slow ones included. `task compose` deploys the game.

Of the 95 browser tests, 94 passed. "two players play a match to its end" (`match.spec.js`) failed
once and then passed 12 times in a row: the client still showed `round_over`, a phase of 3 seconds,
after 10 seconds. The cause is unknown. It ran against backend and client code identical to
go-towerfall's. Stage 1 removes rounds and this test with them, but if a client can miss an update,
the engine we keep has that fault too.
