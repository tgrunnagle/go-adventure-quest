# Local deployment

Read before running the game locally, or changing `docker-compose.yaml`. The rules in "Avoid conflicting with other agents" in [CLAUDE.md](../../CLAUDE.md) apply to everything here.

## Docker compose

Always deploy with a dynamic name and ports:

- Use `task compose` (or `task compose DEPLOY_NAME=<name>`). It names the deployment `adventure-quest-<checkout dir>-<path hash>` (or `adventure-quest-<name>`), lets Docker pick free host ports, and prints the frontend and backend URLs. Read the ports from that output or from `.compose-deployment.env` (the last deployment; each one is also recorded in `.compose-deployments/<project>.env`); don't assume fixed ones.
- Running `task compose` again with the same name replaces that deployment. A different `DEPLOY_NAME` adds a second deployment from the same checkout and leaves the first running.
- `task compose` builds the bot2 image, which contains the shipped models from Git LFS: run `git lfs pull` first in a clone made without the LFS objects, or the build fails.
- Don't use `task compose FIXED=true` (ports 24100/24101), bare `docker compose up` (ports 4000/4001), or `task be:run` (which also binds 4000) unless the user asks for the fixed ports. Only one checkout can hold them, and taking them can collide with or replace another session's deployment.
- Point clients at the dynamic backend port: bot2 integration tests read `ADVENTURE_QUEST_SERVER_URL=http://localhost:<port>`; the bot service and game clients read `GAME_SERVER_HTTP_URL=http://localhost:<port>` and `GAME_SERVER_WS_URL=ws://localhost:<port>/ws`.
- Tear down with `task compose:down DEPLOY_NAME=<name>`, or bare `task compose:down`, which removes the deployment this checkout made last (run it again to remove the next one recorded). Use `task compose:ls` to see all deployments, and don't tear down ones this checkout didn't create.
