# React application

> **Covers**: Routing, the landing page, the game page, the bots panel, the game wrapper and the inventory window.
>
> **Code**: [`frontend/src/`](../../../frontend/src/),
> [`frontend/src/pages/`](../../../frontend/src/pages/),
> [`frontend/src/components/`](../../../frontend/src/components/)
>
> **Related**: [API client and WebSocket communication](protocol.md), [Game engine and
> state](engine.md), [HTTP API](../backend/http-api.md), [Build configuration](build.md)

## React Application

### Routing ([App.js](../../../frontend/src/App.js))

Simple two-route setup using `BrowserRouter` and `Routes` in `App`:
- `/` -> LandingPage (lobby)
- `/game` -> GamePage (active game)

### LandingPage ([pages/LandingPage.js](../../../frontend/src/pages/LandingPage.js))

Game lobby with create/join forms.

**State**: activeOption, roomName, roomCode, playerName, roomPassword, isSpectator, error,
isLoading, maps, selectedMap, mapsStatus (loading, failed or ready), mapLoads

**Key functions:**
- `loadMaps()` - Fetches available maps on mount, and again on each press of Retry
  (`retryMapLoad()`)
- `handleCreateGame()` - Validates fields, calls API, navigates to /game with query params
- `handleJoinGame()` - Validates fields, calls API, includes training mode params if applicable

**Errors:** when a create or a join is refused, the form shows the `error` text of the server's
response, such as "invalid room password" or "Room is full". Without a response, or when it has no
such text, the form shows "Failed to connect to server". Either way it can be sent again.

**Maps:** a failed load of the maps (a timeout, a network error or a 5xx) is tried twice more, 1 s
and then 2 s later; a 4xx is not tried again. Until the maps arrive the map select says "Loading
maps..." and is disabled. Once the tries are spent, the create form shows "Failed to load maps"
below the map select, with a Retry button that loads them again, tries included. This error
(`mapsStatus` failed) is kept apart from the forms' `error`: a submit does not clear it, loaded maps
do not clear a form's error, and the join form never shows it. Leaving the page cancels a retry that
is waiting. Each failed try logs one "Error loading maps:" line to the console.

**Form fields:**

| Create Game | Join Game |
|-------------|-----------|
| Room Name | Room Code |
| Player Name | Room Password |
| Map Selection | Player Name |
| | Join as Spectator checkbox |

The name fields, Room Name included, take at most 64 characters, the server's limit. The create form
preselects the first map of the server.

**Map preview.** While the create form is open, a "Map Preview" card under the join card shows the
selected map ([MapPreview](../../../frontend/src/components/MapPreview.js)), drawn from its `theme`
and `layout` by `window.drawMapPreview`, which `GameModule.js` puts on `window` (see [Blocks and
backdrop](rendering.md#blocks-and-backdrop-blocklayerjs)). The column of options lines up with it
(`options-aligned`).

### GamePage ([pages/GamePage.js](../../../frontend/src/pages/GamePage.js))

Container component that extracts URL parameters and renders GameWrapper.

**URL query parameters** (read with `useLocation()` in `GamePage`):
- `roomId`, `playerId`, `playerToken` - Session identifiers (required)
- `canvasSizeX`, `canvasSizeY` - Canvas dimensions (required)
- `roomCode`, `isSpectator` - Optional. `isSpectator` is the role shown until the first full update
- Training mode: `trainingMode`, `tickMultiplier`, `maxGameDurationSec`, `maxKills`

Redirects to `/` with `navigate('/')` if required parameters missing.

The heading names the room ("Game Room: <name>"): the `roomName` of the room's settings from the
newest full update, so that it follows a rename, and in a training room, which has no settings, the
name of the rejoin. Below it the page shows "Player Name", "Room Code" and "Password" when they are
set, from `onGameInfoChange`, so from the `RejoinGameResponse`.

Above the game the page shows "Game master: <name>" for the room's [game
master](../backend/game-master.md#game-master), the player or spectator who may manage its bots,
and "Game master: you" to the game master itself. With none it shows nothing. `GameModule` takes it
from the newest full update (`gameMasterId` and `gameMasterName`: a spectator has no player state to
take the name from) and passes each change to the page through `onGameMasterChange`, as it passes
the room's name through `onGameInfoChange`. An update that is not full, or a full one older than the
last applied, leaves it as it is.

**Settings.** In a room with [settings](../backend/game-master.md#settings) (not a training room)
the page shows a "Settings" button, which opens the "Room settings" window, a `<dialog>`
([components/RoomSettingsDialog.js](../../../frontend/src/components/RoomSettingsDialog.js)), with
the one setting, "Room Name". `GameModule` passes the room's `settings` to the page through
`onSettingsChange`, as it passes the game master. The window shows the name the room has, and
follows it until the game master types another, which starts a draft. **OK** sends the draft with
`changeSettings()` and closes the window once the server accepts it; with nothing changed it sends
no request and closes. A refusal keeps the window open with the server's error and the draft.
**Cancel** and Escape close it and drop the draft. The name takes at most 64 characters
(`MAX_ROOM_NAME_LENGTH`, which the create form uses too), and with it empty or only spaces OK is
disabled and a hint says "The room needs a name". The keys typed into the field are not the game's
(see `handleKeyDown()` in GameModule.js). Everyone else sees the window read only, with "Only the
game master can change the settings" and one **Close** button.

Below that row the page renders [BotsPanel](#botspanel-componentsbotspaneljs), the "Bots" section,
in every game. It shows itself only in a game with [bot players](../backend/bot-api.md#bot-players), and
there is none for now.

**Role.** The page takes whether this person plays or spectates from `onSpectatorChange`, and from
the URL until the first full update. The rest of the page below follows it at once when the person
[switches](../backend/rooms.md#role-switch).

Below the game a player sees how to connect an Xbox controller, since the browser reports none
before a button on it is pressed, and the controls of all devices in the room's game
([components/GameControls.js](../../../frontend/src/components/GameControls.js)) in a `<details>` that starts
collapsed. A spectator sees neither, but "You are spectating", that Play makes it a player (not in a
training room), how to mute with M, and in a training
room "Training Mode - Nx Speed", "Max Duration" and "Max Kills" from the training URL parameters.

### BotsPanel ([components/BotsPanel.js](../../../frontend/src/components/BotsPanel.js))

The "Bots" section above the game, below the room's info: the room's bots of the Bot Service, by
name. GamePage renders it with the room ID, the player token from the URL, and whether the player is
the game master. React draws it, not the game engine, as everything around the canvas (see [Hybrid
Design](overview.md#hybrid-design)).

- **Everybody in the game** sees the name of each bot, in the order they were added. Only the game
  master sees a "Remove" button at each, the "Difficulty" choice and "Add bot". They come and go
  with the role, as `onGameMasterChange` reports it.
- **Difficulty:** the game master chooses next to "Add bot" between Easy, Medium, the default, and
  Hard. The choice is there whenever the section is, with the same options whichever models the Bot
  Service has: the page does not ask for models, and the Bot Service picks the model that plays a
  difficulty (see [Bot players](../backend/bot-api.md#bot-players)).
- **Add bot** sends the chosen `difficulty` and the name "Bot 1", or "Bot N" with the lowest N that
  no bot in the list has (`nextBotName()` in [botNames.js](../../../frontend/src/botNames.js)). The
  Bot Service appends the difficulty's mark, so the bot joins as "Bot 1 (H)", and the list, the
  canvas and the kill feed show that name. "Bot 3 (H)" takes the number 3 as "Bot
  3" does.
- **The list** is asked for with `listBots()` when the page opens, after each click, and every 10 s,
  so that the page shows what others did. Only the answer to the newest request is shown. The
  section is hidden while the list cannot be had, so a deployment without the Bot Service shows
  none. An answer of 409 says that the room's game has no bot players: the section stays hidden and the page
  asks no more. For others than the game master it is hidden while there is no bot.
- **While a request runs** its button is disabled, until the list after it is there, so the next
  name counts the bot just added. A refusal shows the server's error, such as "This game has the
  most bots it can have", and clears with the next click.
- **Focus:** a clicked button gives up the focus, so that Space dashes and does not press it again.
  So does the choice of the difficulty once it changes.

### GameWrapper ([components/GameWrapper.js](../../../frontend/src/components/GameWrapper.js))

Bridge between React and game engine.

**Props**: roomId, playerId, playerToken, isSpectator, canSwitchRole, canvasSizeX, canvasSizeY,
setPlayerName, setRoomName, setRoomCode, setRoomPassword, setGameMaster, setIsSpectator,
setSettings, setGame, onExitGame

**Buttons** below the canvas: Mute, "Inventory (I)" for a hero of the quest, "Spectate" for a player or
"Play" for a spectator, and Exit Game. That of the role calls `switchRole()` of the game and gives up the focus, so that Space dashes and
does not press it again. It is there only with `canSwitchRole`: once the room's settings are known,
so never in a training room, which has none.

**Initialization** (the `useEffect` that calls `initGame()`):
- Creates canvas ref
- Calls `window.gameInstance.initGame()` with callbacks for connection status, game info, mute
  changes, and errors
- Does nothing on unmount: the browser's Back button leaves the game open, and the Exit Game button
  calls `exitGame()`

**Callbacks:**
- `onConnectionChange` - Updates connected state. While it is false the page shows "Connecting to
  server..."
- `onGameInfoChange` - Propagates room/player info to parent
- `onGameMasterChange` - Propagates the game master, as `{id, name, isYou}` or null, to parent
- `onSpectatorChange` - Propagates whether this person spectates, or null before the first full
  update, to parent through `setIsSpectator`, once for each change
- `onSettingsChange` - Propagates the room's settings, or null without any, to parent, once for each
  change
- `onInventoryChange` - Sets the weapons of the player's hero, or null for a spectator and in the archery,
  once for each change
- `onInventoryOpenChange` - Shows and hides the inventory window
- `onMutedChange` - Updates the label of the mute button
- `onError` - Sets the error the page shows, such as a refused rejoin, the server's `ErrorMessage`
  ("Room not found") or "Connection error". Each successful rejoin clears it with null

### Inventory window

[InventoryWindow](../../../frontend/src/components/InventoryWindow.js), which `GameWrapper` shows over the
right of the game while the player has it open: with I, the "Inventory (I)" button or its own **Close**. It
lists the weapons of the hero in the order in which Q goes through them, the sword first, each with its name,
damage and attack set. The equipped one says "Equipped" and the others have **Equip**. All but the sword have
**Drop**. The list is `inventory` of `GameModule`, which follows the server's updates, so it changes with
each pickup and only once the server has done what a button asks. The buttons are disabled while the hero is
dead.

It is a `<dialog>` that is open but not modal, so the player walks and fights on beside it. A click in it is
no attack (see `handleCanvasMouseDown()` in [GameModule](engine.md#gamemodule-gamemodulejs)). A clicked
button gives up the focus, or Space would press it again. The window closes when the player spectates.
