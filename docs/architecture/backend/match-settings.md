# Match settings, mode switches and the game master

> **Covers**: Changing a room's settings, switching between free play and matches, and the game
> master role.
>
> **Code**: [`backend/pkg/server/settings.go`](../../../backend/pkg/server/settings.go),
> [`backend/pkg/server/game_master.go`](../../../backend/pkg/server/game_master.go),
> [`backend/pkg/server/match.go`](../../../backend/pkg/server/match.go),
> [`backend/pkg/server/settings_handlers.go`](../../../backend/pkg/server/settings_handlers.go)
>
> **Related**: [Matches: rounds, phases and lava](matches.md), [Server, rooms and events](rooms.md),
> [HTTP API](http-api.md), [Bot players and the Bot Action API](bot-api.md), [WebSocket
> protocol](websocket.md)

**Changing the settings:** `PUT /api/rooms/{id}/settings` (see [HTTP API](http-api.md#http-api)) may
come at any time (`changeSettings()` in [settings.go](../../../backend/pkg/server/settings.go)). A
change that would disturb a round waits for the next one; the rest is in effect at once
(`applySettings()`). Each feature reads the settings in effect at its own check, so:
- **At once**: in free play, and in a match room in `waiting` or `paused`, a change is in effect
  when it is accepted, and drops any pending settings.
- **At the next round**: in a match room in `countdown`, `playing`, `round_over` or `match_over` a
  change becomes the pending settings, and the settings in effect stay as they are until the next
  round, so nothing about the round on changes: neither its lava nor the awards at its end.
  `applyPendingSettings()` puts them in effect at the next round, before `startRound()` and before
  `endMatchOver()` starts a new match (where `startMatch()` clears the wins) or enters `waiting`, so
  they hold in every step of the round's start. A pause keeps them, and the resume applies them. The
  update of the tick that applies them is a full one (`fullUpdateOwed`).
- A second change replaces the pending settings. A change that equals the settings in effect cancels
  them, and one that equals them changes nothing.
- A new `roundsToWin` keeps the wins, and `match` carries it once it is in effect. The match ends at
  the next round win whose winner then has at least that many wins, so with first to 5 lowered to 2
  during a round in which a player has 3, that round still counts to 5, and the next round that
  player wins ends the match.
- Every room that is not a training room reads the maps of the rotation when it is created, also
  without map rotation, so turning it on later or choosing a map reads no file. Turning it off
  leaves the next round on the map the room is on.
- **A new map**: `mapType` in a change chooses one of the server's maps, named as on `POST
  /api/createGame`; a change without it keeps the map. At once (`chooseMap()`), the map's objects
  replace the old map's, the arrows go, and every player is placed, alive, at one of its spawn
  locations, as at the start of a round. During the rounds of a match it waits with the pending
  settings, and `pendingSettings` carries it; at the next round it becomes `nextRoundMap`, which
  `startRound()` puts in place of a map that rotation would draw, so with map rotation on the chosen
  map is the next round's only. Entering `waiting` puts it in place at once, and the next round
  keeps it. A map chosen at once in `waiting` or `paused` is also the next round's. With a switch of
  mode the map goes with it: a switch to a match at once is placed on the map first, so round 1
  counts down on it with the players held and rotation draws round 2, and a switch to free play, at
  once or at the next round, leaves the room on the chosen map.
- `roomName` renames the room at once in every phase, a round included, also when the rest of the
  change waits. A request without `roomName` keeps the name.
- The check of the game master, of the phase and the change are one hold of `simLock`, with
  `LockObject` taken inside it for the role, so the role or the phase cannot change in between. The
  rejoin, the create and the full update read the name under `simLock` too, so a rename races none
  of them. A change that changes nothing, neither the name, the settings in effect nor the pending
  settings, sends no update; any other sends a full update with the new `settings` and
  `pendingSettings`.

**Switching modes:** `roundsToWin` in a change may go from 0 to 1 to 10 and back (`startMatchMode()`
and `endMatchMode()`, called by `applySettings()`). The `match` pointer on `GameRoom` changes with
the mode, so `simLock` guards it too; `IsMatchRoom()` reads `matchRoom`, an atomic copy, for the
SIEM events, and whoever acts on the mode checks `match` again under `simLock`.
- **Free play to a match** is at once, as every change in free play: a new match starts, with the
  scores and the stats at 0. With two players the countdown of round 1 starts in the same hold, so
  the full update of the change shows it; with fewer the room waits for a second player.
- **A match to free play** takes effect at the next round, or at once in `waiting` or `paused`. The
  round on finishes as a round, with its `round_over`, and then, in place of the next round, the
  match ends, and with it its scores: every player is placed, alive, at a spawn location, as at the
  start of a round, and respawns after 5 s from then on. The next update is a full one without
  `match`. The choices of a match turn off with it: a change to free play must leave out
  `mapRotation`, `suddenDeath` and the match-only features, as `POST /api/createGame` requires,
  which the window on the game page does.
- **The rule of respawn** of every player follows the mode at each death (`respawns()`, set at the
  join of each player), so players who joined before a switch, and bots, behave as those who joined
  after it. A player who joins during a match waits for the next round, as before.
- `/api/rooms/{id}/reset` follows the mode (see Reset in [matches.md](matches.md)).

## Game master

Each room has a game master, and only it may add and remove the room's bots, change the room's
settings, and pause and resume a match room at the end of a match (see Pause under
[Matches](matches.md#matches), and Changing the settings above). Implemented in
[game_master.go](../../../backend/pkg/server/game_master.go). The endpoints of the game master in
[settings_handlers.go](../../../backend/pkg/server/settings_handlers.go) share one check of the
request (`gameMasterRequest()`): the token, the room and whether the player is the game master, in
the order of the bot endpoints. Then it refuses a training room (see the statuses under [HTTP
API](http-api.md#http-api) and [Bot players](bot-api.md#bot-players)).

- **Game master**: the player or spectator of a room who may manage its bots, change its
  [settings](matches.md#matches), and pause a match at its end. Not the owner of a room, which is
  the pod that holds it (see [Several Pods](concurrency.md#several-pods)), nor its creator, the
  client that the limit of open rooms counts (see [Client
  Limits](siem-and-limits.md#client-limits)).
- **Candidate**: who the role can pass to (`gameMasterCandidatesLocked()`): a player with an open
  connection that is no [bot player](bot-api.md#bot-players). Only while there is no such player, a
  spectator with an open connection. A bot player never is one, and in a training or stepped room a
  spectator never is: the room's client may drive it over HTTP without a connection, and whoever
  watches would take the role over after 30 s.

The server keeps no other role. A closed browser tab sends no exit, so its player or spectator stays
in the room without a connection, and the role also passes on after a time without one:

- The player who created the room is its game master from the start.
- The role passes to a random candidate when the game master exits (`RemovePlayer`), or has had no
  connection for 30 s (`GameMasterTimeout`). A creator that has not connected yet counts as without
  a connection from its join on. `runGameMasterChecks()` looks once a second, so the role passes 30
  to 31 s after the loss.
- Without a candidate, a game master that is still in the room keeps the role. After 30 s without a
  connection, the next candidate to connect gets it, which may be the same player.
- If the game master exits and there is no candidate, as when only bot players and people without a
  connection are left, the room has none. The next candidate to connect gets the role.
- A game master that switches between playing and spectating keeps the role, its rights and a pause
  that it holds (see [Role switch](rooms.md#role-switch)).
- A spectator that has the role keeps it when a player joins or connects. The role passes from it
  only as from a player.
- A player that lost the role and comes back is an ordinary player. A player that rejoins within 30
  s keeps it.
- Choosing and setting the role is one step, under `LockObject`, in the same hold that removes a
  player that exits. So two exits at the same moment leave exactly one game master, who is in the
  room.
- The role ends with the room. A reset of the room and a new match do not change it.
- A role that passes, or a game master that has had no connection for 30 s, ends a
  [pause](matches.md#matches) that it holds, and the next match starts.
- Every full update names the game master (`gameMasterId` and `gameMasterName`, see [WebSocket
  Protocol](websocket.md#websocket-protocol)), and a change of the role sends one at once.
- The room learns who has a connection from the server: after each change to `connectionsByRoom`,
  and under `serverLock`, the server hands it the set of players with a connection
  (`syncConnectedPlayersLocked()`), so the two never disagree, also when a connection moves to
  another player. It reads the wall clock for this, which tests replace (`withWallClock()`).
