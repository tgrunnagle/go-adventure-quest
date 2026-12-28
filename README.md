# go-adventure-quest

A top-down 2D light-RPG souls-like with small-group co-op, in progress. It starts as a copy of
[go-towerfall](https://github.com/tgrunnagle/go-towerfall), and at this stage it still is that
archery game, which the rest of this file describes. See the
[port plan](docs/plans/port-from-go-towerfall.md) for where it is going and
[docs/provenance.md](docs/provenance.md) for what was copied.

## Features

- Online multiplayer: create a room and share its code and password, or join as a spectator
- Switch between playing and spectating during a game, for example to watch the bots play
- Archery combat: charge your shots, catch arrows in flight, and stomp on other players
- Dashes, double jumps and wall jumps
- Eight maps, each with its own pixel-art theme. One has jump pads, spikes and a crumbling platform, and Cloud Castle is nearly all clouds that crumble underfoot and drift back
- 16 items, from bomb arrows and black holes to low gravity; choose which ones drop
- Matches to 3, 5 or 10 rounds, or free play, everyone for themselves or in two teams
- Keyboard and mouse, or Xbox controller
- Go game server that runs the simulation and sends real-time state over WebSockets
- React frontend with a canvas game client that interpolates movement
- Bots to play against: the game master adds and removes them with buttons on the game page
- Tools to train bots with reinforcement learning (`bot2/`)

## Project Structure

- `/backend` - Go WebSocket server
- `/frontend` - React frontend application
- `/bot2` - Python bots and reinforcement learning training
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

`task compose` starts the backend server, the frontend application and the Bot Service,
which runs bots. By default each checkout (e.g. each git worktree) gets its own
deployment, named after its directory plus a short hash of its path, and published on free
host ports, so several can run side by side. The task prints the URLs when it finishes.
The ports stay fixed across container restarts.

```bash
task compose                                   # parallel deployment on free ports
task compose DEPLOY_NAME=demo                  # choose the deployment name
task compose BACKEND_PORT=4100 FRONTEND_PORT=4101  # pin the host ports
task compose FIXED=true                        # the shared "fixed" slot on 24000/24001
task compose DEV_MODE=true                     # show debugging aids in the game client
task compose:ls                                # list towerfall deployments on this machine
task compose:down                              # tear down what this checkout deployed last
task compose:down DEPLOY_NAME=demo             # or tear down a specific deployment
```

Each checkout records each of its deployments in `.compose-deployments/` and the last one
in `.compose-deployment.env` (both gitignored). Running `task compose` again with the same
name replaces that deployment; deployments under other names keep running, so one checkout
can run several. `task compose:down` removes the last one (run it again for the next).
Neither touches a deployment started from another checkout: `task compose` refuses to
replace one, and a bare `task compose:down` skips it. `FIXED=true` always uses the project
name `towerfall-fixed`, so only one checkout can hold 24000/24001 at a time.

With `FIXED=true`, the backend server is available at `ws://localhost:24000/ws` and the
frontend at `http://localhost:24001`. A plain `docker compose up --build -d` uses
`ws://localhost:4000/ws` and `http://localhost:4001` instead.

The Bot Service has no host port: players reach it through the backend. The game master of a
game, at first its creator, picks a difficulty and adds and removes bots with the buttons in
the "Bots" section of the game page. A script can add one through the API, with the game
master's token. The room ID and the player's token are in the address of the game page
(`roomId` and `playerToken`):

```bash
curl -X POST http://localhost:<backend port>/api/rooms/<roomId>/bots \
  -H 'X-Player-Token: <playerToken>' -d '{"botType": "rule_based", "playerName": "Robot"}'
```

A bot leaves its game once all people have. `GET /api/rooms/<roomId>/bots`, with the token
of any player of the game, lists its bots. To see the bots of all games, ask the service from
its container, with the project name that `task compose` prints:

```bash
docker compose -p <project> exec bot-service uv run python -c \
  "import urllib.request as r; print(r.urlopen('http://127.0.0.1:8080/bots').read().decode())"
```

`DEV_MODE` (default `false`) reaches the backend and the frontend. With `true`, the game
client shows the points where blocks stop players; the backend does not read it yet. To
set it when running the frontend locally, put `DEV_MODE=true` in `frontend/.env`. `npm
start` and `npm run build` then write it to the tracked `frontend/public/config.js`; don't
commit that change.

**Upgrading:** the old `task compose` started a project named after the checkout
directory (e.g. `go-towerfall`) on 4000/4001 with `restart: always`. The new tasks never
remove it, and it keeps holding those ports, which blocks a plain `docker compose up`. Run
`docker compose down` once in each checkout that used the old task.

### Running Locally

#### Backend Server

```bash
cd backend
go run main.go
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
they move and play a round. The game master also adds bots with the buttons, which then play. They need Node and
run against the deployment that `task compose` made from this checkout:

```bash
task compose
task fe:test:e2e
```

The task installs the test package and the browser. A failed test leaves a trace in
`test/e2e/test-results/`; open it with `npx playwright show-trace <trace.zip>` from
`test/e2e/`.

### Bot2

See [bot2/README.md](bot2/README.md) to install it and train bots, and
[docs/architecture/](docs/architecture/README.md#bot2) for how it works.

## Game Rules

- Each round starts with a countdown: 3, 2, 1. You can aim, but not move or shoot until it is over
- The last player standing wins the round. If nobody is left, or 60 seconds pass, it is a draw
- With sudden death, which you can turn on when you create a match, lava rises from the bottom of the room after 40 seconds and has covered it by 60. It kills who is below its surface, so get to high ground
- The first to win the chosen number of rounds wins the match. In free play there are no rounds, and killed players come back after 5 seconds
- In a match of two teams, orange and blue, the last team standing wins the round, and nobody can hurt a teammate. Who joins goes to the smaller team, and you can switch teams with T (View on a controller) before a round, between rounds and while the game master pauses, also to the bigger team. The game master also moves any player, bots included, to the other team with the "Switch team" buttons in the Teams section of the game page, as with T only outside the rounds. If a team leaves during a match, the other one wins it
- The leader of a match wears a crown, and with teams the whole leading team does. If items drop, a player 2 or more wins behind whoever has the most starts each round with a shield, which saves you from one death, and with teams so does every player of a team that far behind
- Kill other players with an arrow, or by landing on them from above
- You start each life with four arrows and can carry no more than that. Pick up arrows from the ground before they vanish after 15 seconds, or catch them in flight
- Hold a shot longer for more power, but not too long, or it breaks
- You have two moves in the air, each a jump or a dash, until you land. You can also kick off walls
- On some maps, jump pads throw you up higher than a jump, and spikes kill you
- Cracked platforms, and the clouds of Cloud Castle, crumble: once somebody stands on one it shakes, half a second later it is gone with every arrow that lay on it, and 5 seconds after that it is back
- Items drop into the arena. Take one to find out what it does
- In a match with items, you choose the next item while you are dead: three kinds show at the bottom of the screen, and the one with the most votes drops. Vote with 1, 2 or 3, or on a controller with left, up or right on the D-pad, and vote again to change your mind

| Action | Keyboard and mouse | Xbox controller |
|---|---|---|
| Move | A and D | Left stick or D-pad |
| Jump, or kick off a wall | W | A, or up |
| Fall fast | S | Down |
| Dash | Space | LB or X |
| Aim | Mouse | Right stick |
| Shoot | Hold and release left click | Hold and release RT |
| Catch an arrow, or cancel a shot | Right click | LT or B |
| Switch teams, outside a round in a match with teams | T | View |
| Mute | M | |
| Vote for the next item, while dead | 1, 2 or 3 | D-pad left, up or right |
