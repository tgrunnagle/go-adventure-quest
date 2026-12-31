# Local deployment

Read before running the game locally, or changing `docker-compose.yaml`. The rules in "Avoid conflicting with other agents" in [CLAUDE.md](../../CLAUDE.md) apply to everything here.

## Docker compose

Always deploy with a dynamic name and ports:

- Use `task compose` (or `task compose DEPLOY_NAME=<name>`). It names the deployment `adventure-quest-<checkout dir>-<path hash>` (or `adventure-quest-<name>`), lets Docker pick free host ports, and prints the frontend, backend and Keycloak URLs. Read the ports from that output or from `.compose-deployment.env` (the last deployment; each one is also recorded in `.compose-deployments/<project>.env`); don't assume fixed ones.
- Running `task compose` again with the same name replaces that deployment. It keeps the frontend port if that is still free, since a browser keeps its [list of worlds](../architecture/frontend/react-app.md#the-list-of-worlds) for one address with its port; the backend port may change. A different `DEPLOY_NAME`, or `LOGIN=false`, adds a second deployment from the same checkout and leaves the first running.
- `task compose` builds the bot2 image, which contains the shipped models from Git LFS: run `git lfs pull` first in a clone made without the LFS objects, or the build fails.
- Don't use `task compose FIXED=true` (ports 24100 to 24102), bare `docker compose up` (ports 4000/4001), or `task be:run` (which also binds 4000) unless the user asks for the fixed ports. Only one checkout can hold them, and taking them can collide with or replace another session's deployment.
- Point clients at the dynamic backend port, of a deployment without login: bot2 integration tests read `ADVENTURE_QUEST_SERVER_URL=http://localhost:<port>`; the bot service and game clients read `GAME_SERVER_HTTP_URL=http://localhost:<port>` and `GAME_SERVER_WS_URL=ws://localhost:<port>/ws`.
- **A deployment has a Postgres with its [worlds](../architecture/backend/worlds.md)**, in a volume named `<project>_database`. It has no host port and no password: look into it with `docker compose -p <project> exec database psql -U postgres`. The game server waits for it, and does not run without it.
- **The volume stays** when `task compose` replaces the deployment, and so does that of the accounts, `<project>_keycloak`. `task compose:down` deletes both, with the file of the admin password. `task compose:down KEEP_VOLUMES=true` keeps them, as does every teardown of the `FIXED=true` deployment, and prints the command that deletes them.
- **To redeploy new code and keep the state,** run `task compose` again with the same name. If you have to tear the deployment down first, pass `KEEP_VOLUMES=true`.
- **Going back to an older branch**, the game server may refuse to start with "its tables are of a newer version than this server knows" (`docker compose -p <project> logs game-server`). Use another `DEPLOY_NAME` for that branch, or delete the volume.
- **Another major version of Postgres** cannot read the volume of the one before. Whoever changes it in `docker-compose.yaml` says so in the PR, and local worlds are deleted with the volume.
- **To back a volume up**, stop the deployment with `task compose:down KEEP_VOLUMES=true` and copy the volume: `docker run --rm -v <project>_keycloak:/data -v "$PWD":/backup alpine tar czf /backup/keycloak.tgz -C /data .` (in Git Bash with `MSYS_NO_PATHCONV=1`). The same with `<project>_database`. Back both up together: without the accounts' volume, players need new accounts, and nobody can play the [heroes](../architecture/backend/worlds.md#whose-hero-it-is) of the old ones.
- Tear down with `task compose:down DEPLOY_NAME=<name>`, or bare `task compose:down`, which removes the deployment this checkout made last (run it again to remove the next one recorded). Both delete its worlds and accounts, unless it is the `FIXED=true` one or `KEEP_VOLUMES=true` is passed. Use `task compose:ls` to see all deployments, and don't tear down ones this checkout didn't create.

## Login

A deployment requires [login](../architecture/backend/login.md) and runs a Keycloak, which is ready about 20 s after the rest and takes about 1 GB of memory.

- **Without login:** `task compose LOGIN=false` deploys no Keycloak, and lets everybody play under any name. Only it has the training step API, so training, the bot2 integration tests and `task fe:test:e2e` need it. Its default name ends in `-nologin`, so it runs beside the one with login. `task be:run` has no login either.
- **To add a player:** open the Keycloak address that `task compose` prints, sign in as `admin` with the password in the file that it names, and choose **Add user**. Give it a username, then a password under **Credentials**, with **Temporary** on: the player chooses its own at the first sign-in. The username is the name in the game. The hero belongs to the account: a new account with an old name gets a new one.
- **The password file** is `.compose-deployments/<project>.keycloak-admin-password` (gitignored). `task compose` makes it with the volume, and the password never goes to the output. Whoever loses it deletes the accounts with the volume, or has to follow Keycloak's guide for a new admin.
- **Sign-in works at `localhost` only:** the realm accepts no other address, and Keycloak's port is open to this machine only.
- **The realm file** `keycloak/quest-realm.json` is read only into an empty volume. After a change to it, use another `DEPLOY_NAME`, or make the same change on the admin page. Put no user and no secret into it.
- **A new version of Keycloak** is raised by hand in `docker-compose.yaml`. It updates the volume at its first start, and an older version cannot read it any more.
