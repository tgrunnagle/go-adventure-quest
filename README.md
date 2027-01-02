# go-adventure-quest

A 2D light-RPG souls-like with small-group co-op, seen from an angle, in progress. So far it is a quest: heroes fight
the enemies of a map together. See
[docs/plans/](docs/plans/) for where it is going and [docs/provenance.md](docs/provenance.md) for
the game whose code it started from.

## Features

- Online multiplayer: create a world and share its code and password
- The lobby lists the worlds you have played in this browser, with a button into the last one, and a page finds its way back into its world after
  the server restarted
- Heroes seen from an angle who fight skeletons, archers, brutes, shieldbearers, marauders and hunters together, and two bosses, in a world
  of four large zones that heroes walk between
- Swords, longswords and bows to find, equip and hand on, and fires to come back to after a death
- Keyboard and mouse, or Xbox controller
- Go game server that runs the simulation and sends real-time state over WebSockets
- React frontend with a canvas game client that interpolates movement
- Enemies played by trained models, and the tools to train them with reinforcement learning
  (`bot2/`)

## Project Structure

- `/backend` - Go WebSocket server
- `/frontend` - React frontend application
- `/bot2` - Python reinforcement learning training, and the service that plays its models in live games
- `/test/e2e` - Browser tests of the frontend and server together
- `/docs` - Architecture documentation

## Development Setup

The repository is developed on macOS (Apple Silicon) and Windows, and CI runs on Linux.
Every task is a [go-task](https://taskfile.dev/installation/) task (`task --list`), which
runs its commands in its own POSIX shell on every OS, so they are the same everywhere.
The one script, `docs/check.sh`, runs in bash: macOS and Linux have it, and on Windows
[Git for Windows](https://gitforwindows.org) installs it (Git Bash).

| Tool | For | macOS (Homebrew) | Windows (winget) |
|------|-----|------------------|------------------|
| git and Git LFS | everything | `brew install git git-lfs` | `winget install Git.Git GitHub.GitLFS` |
| go-task | every `task` | `brew install go-task` | `winget install Task.Task` |
| Go (the `toolchain` in `backend/go.mod`) | backend | `brew install go` | `winget install GoLang.Go` |
| uv (installs Python 3.11 itself) | bot2 | `brew install uv` | `winget install astral-sh.uv` |
| Node 24 | frontend, browser tests | `brew install node@24` | `winget install Schniz.fnm`, then `fnm install 24` |
| Docker with Compose 2.23.1 or later | `task compose`, images | Docker Desktop, OrbStack or Colima | Docker Desktop |

Run `git lfs install` once before cloning. `task be:test:race` also needs a C compiler:
the Xcode command line tools on macOS (`xcode-select --install`), or gcc or clang on PATH
on Windows. The bot2 tasks install the CUDA build of PyTorch on Windows and Linux and
the Apple Silicon build on macOS; Intel Macs, for which PyTorch has no build, can run the
Bot Service only in Docker (`task compose`).

## Running the Application

### Using Docker Compose (Recommended)

Requires Docker with Docker Compose 2.23.1 or later (`docker compose version`), whose
inline `configs` the compose file uses, and [go-task](https://taskfile.dev/installation/).

`task compose` starts the backend server, the frontend application, the Bot Service,
which plays the enemies, and Keycloak, where players sign in. It prints where to add players, and which file has the
admin's password (see [Login](docs/agents/deployment.md#login)). By default each checkout (e.g. each git worktree) gets its own
deployment, named after its directory plus a short hash of its path, and published on free
host ports, so several can run side by side. The task prints the URLs when it finishes.
The ports stay fixed across container restarts.

```bash
task compose                                   # parallel deployment on free ports
task compose LOGIN=false                       # without login, for training and tests; runs beside the first
task compose DEPLOY_NAME=demo                  # choose the deployment name
task compose BACKEND_PORT=4100 FRONTEND_PORT=4101  # pin the host ports
task compose FIXED=true                        # the shared "fixed" slot on 24100 to 24102
task compose:ls                                # list adventure-quest deployments on this machine
task compose:down                              # tear down what this checkout deployed last
task compose:down DEPLOY_NAME=demo             # or tear down a specific deployment
task compose:down KEEP_VOLUMES=true            # tear down, but keep the worlds and accounts
```

Each checkout records each of its deployments in `.compose-deployments/` and the last one
in `.compose-deployment.env` (both gitignored). Running `task compose` again with the same
name replaces that deployment; deployments under other names keep running, so one checkout
can run several. `task compose:down` removes the last one (run it again for the next).
The worlds and the accounts of a deployment are in Docker volumes. Running `task compose` again keeps them, and
`compose:down` deletes them, except with `KEEP_VOLUMES=true` and for the `FIXED=true` deployment. Neither touches a deployment started from another checkout: `task compose` refuses to
replace one, and a bare `task compose:down` skips it. `FIXED=true` always uses the project
name `adventure-quest-fixed`, so only one checkout can hold 24100/24101 at a time.

With `FIXED=true`, the backend server is available at `ws://localhost:24100/ws` and the
frontend at `http://localhost:24101`. A plain `LOGIN_DISABLED=true docker compose up --build -d` uses
`ws://localhost:4000/ws` and `http://localhost:4001` instead, without login.

The Bot Service has no host port: only the backend reaches it. It plays the enemies with the
trained models in the repository. The game has no bot players for now, so the game page has no "Bots" section
(see [Bot players](docs/architecture/backend/bot-api.md#bot-players)).

### Running Locally

#### Backend Server

```bash
cd backend
LOGIN_DISABLED=true go run main.go
```

The server will be available at `ws://localhost:4000/ws`

#### Frontend Application

```bash
cd frontend
npm install
npm start
```

The frontend will be available at `http://localhost:4001`

### Browser tests

The browser tests (`test/e2e/`) play a two-player game in headless Chromium with
[Playwright](https://playwright.dev/): one player creates a game, another joins it, and
they move and fight. They need Node and
run against the deployment that `task compose` made from this checkout:

```bash
task compose LOGIN=false
task fe:test:e2e
```

Those of the login make a deployment of their own: `task fe:test:e2e:login`.

The task installs the test package and the browser. A failed test leaves a trace in
`test/e2e/test-results/`; open it with `npx playwright show-trace <trace.zip>` from
`test/e2e/`.

### Bot2

See [bot2/README.md](bot2/README.md) to install it and train models, and
[docs/architecture/](docs/architecture/README.md#bot2) for how it works.

## Game Rules

A world has four zones, the Vale, the Moor, the Crypt and the Drowned Parish. Everybody starts in Lastlight, the camp of the Vale. An opening in its west has the passage to
the Moor right behind it: walk onto the light to go there, and take the one in the east of the Moor to come back.
The passage to the Crypt, a dungeon, is in the north-east of the Moor. The way from the Crypt to the Drowned Parish opens once the Warden has fallen, in the south of his hall.

- Fight the enemies together: everyone who harmed one gets the kill. They come back after 45 seconds, and a boss once everybody has left the world
- An enemy that dies gives experience to every living hero of the zone, wherever it stands, and to a dead one that harmed it. With enough of it you get a new level, up to 20. The pale blue bar at the bottom left shows the way to the next one. Each new level also gives you three points for your attributes. A point of Strength makes your swords 1% stronger and one of Dexterity your bows, one of Constitution gives you 2 health and 1 stamina, and one of Intelligence 2 mana and spells that are 1% stronger. Each new level gives you a point for a skill too. The skills are in six trees: Sharp Edge makes your swords 8% stronger with each rank and True Flight your bows, Vigor gives you 8% more health and Deep Breath 6% more stamina, and Bulwark, which needs 20 Constitution and Vigor, makes a blocked blow 6% cheaper. Warmth brings your mana back 15% faster, Deep Chill makes the slows of your spells 0.4 seconds longer, and Storm Mastery your spells of lightning 8% stronger. Eleven more you use with a key, and they then need a while before you can use them again. With a sword Bash hits hard and staggers, and Whirl, which needs 20 Strength and Bash, hits all around you. With a bow Heavy Shot sends one large bolt, and Volley, which needs 20 Dexterity and Heavy Shot, three at once. With any weapon Challenge heals you, and the enemies near you turn on you. The six spells work with any weapon too: Firebolt shoots a bolt of fire, and Fireball, which needs 20 Intelligence and Firebolt, shoots one that explodes and hurts all enemies near it. Ice Bolt and Frost Nova, which strikes all around you, slow the enemies that they hurt to half their speed for 2 seconds. Lightning flies through enemies, and Chain Lightning strikes up to three, from one to the next. Frost Nova and Chain Lightning need 20 Intelligence and the first spell of their tree. You can take points back at any time and spend them anew
- Skeletons swing at who is in front of them, archers shoot from a distance, and brutes charge in a straight line. Marauders find their way around walls, come at you from several sides and step back after each blow. Hunters shoot at where you will be if you walk on, and move to another place after each shot
- Shieldbearers hold a shield up while they wait to strike, and blows from the front cost them stamina, not health. Break their guard with three quick blows of your sword, get behind them, parry them, or strike while they attack
- An attack takes a moment to begin, and then goes where the enemy looked. Step aside while it raises its club, axe or mace, draws its bow or lowers its head, or roll: nothing hurts you while you begin to roll
- Hold your guard up and blows from the front cost you stamina, not health. One that costs more than you have left breaks your guard: the rest hurts, and you can do nothing for a moment
- Raise your guard just before a blow lands and you parry it: it costs nothing, and whoever struck you, unless from afar, stands open for a second and a half. To press again and again does not work
- Strikes, skills, rolls and blocked blows cost stamina, the yellow bar, which comes back when you pause and your guard is down
- Spells, such as Firebolt and Ice Bolt, cost mana instead, the blue bar. They need their whole cost, and it comes back all the time
- You keep your weapons, health, kills and level on the way, and enemies do not follow you. The Moor, the Crypt and the Parish are larger than the Vale, and only they have marauders and hunters
- A gate in the Crypt closes the short way between its entrance and the fire deep inside. Walk to the lever on the inner side, and it is open for everybody, for good
- The Warden waits in the great hall behind the fire deep in the Crypt, and never leaves it. When it raises its glaive it is about to sweep: get out of reach, or behind it. When it bends down and points the glaive at you it is about to charge: step aside. Leave it alone for 5 seconds and it is as good as new. It drops a greatsword, which hits harder than a longsword, the first time that it dies in a world
- Mother Osk waits in the south-east of the Drowned Parish, behind a shield. Blows from the front cost her stamina until her guard breaks, and she stands open for two seconds: get behind her, strike while she attacks, or break her guard. She sweeps and charges too, and drops a mace, which hits the hardest of all but is slow, the first time that she dies
- You begin with a sword. Longswords, which hit harder, and bows, which shoot, lie in all zones: pick them up, and equip one at a time. Drop a weapon to give it to another player
- Touch a fire, and you come back there 3 seconds after you die, also from another zone, with all your weapons. From one fire you can travel to any other that you have touched, while no enemy is after you
- Your hero stays yours: leave a game and join it again with the same account, and you have your weapons, your level and your fire back. Without login your name is your hero, and nobody can join under the name of somebody who is playing

| Action | Keyboard and mouse | Xbox controller |
|---|---|---|
| Walk | W, A, S and D | Left stick or D-pad |
| Aim | Mouse | Right stick |
| Lock the aim on the enemy nearest to the mouse, change to another one next to the mouse, or end the lock | Z | |
| Strike | Left click | RT or X |
| The active skills in your four slots | 1, 2, 3, 4 | A, LB, press the left stick, press the right stick |
| Roll, where you walk or else backwards | Space | B |
| Guard | Hold the right mouse button | Hold LT |
| Pick up a weapon, or else talk to somebody near you | E | Y |
| In a conversation, answer | 1, 2, 3, 4, or click an answer | D-pad up and down, then A |
| End a conversation | Escape, or walk away | Walk away |
| Beside a fire, choose another one to travel to | T | |
| Next weapon | Q | RB |
| Inventory, to equip or drop a weapon | I | |
| Your hero, to spend the points of its levels and choose the slots of its skills | K | |
| Menu, with the code of the world, the settings and Exit Game | Escape, without a conversation | |
| Map of the zone, with the other players | M | |
| Sound on or off | In "Settings" | |
