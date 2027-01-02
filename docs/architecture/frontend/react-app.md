# React application

> **Covers**: Routing, the landing page, the game page, the bots panel, the game wrapper, the overlay and the menu, the
> windows of the inventory and the hero, the zone map, the list of worlds and the way back into a world.
>
> **Code**: [`frontend/src/`](../../../frontend/src/),
> [`frontend/src/pages/`](../../../frontend/src/pages/),
> [`frontend/src/components/`](../../../frontend/src/components/)
>
> **Related**: [Login in the page](login.md), [API client and WebSocket communication](protocol.md), [Game engine and
> state](engine.md), [HTTP API](../backend/http-api.md), [Build configuration](build.md)

## React Application

### Routing ([App.js](../../../frontend/src/App.js))

Three routes with `BrowserRouter` and `Routes` in `App`:
- `/` -> LandingPage (lobby)
- `/game` -> GamePage (active game)
- `/signed-in` -> SignedInPage (where the [login](login.md#signing-in) provider returns to)

### LandingPage ([pages/LandingPage.js](../../../frontend/src/pages/LandingPage.js))

The lobby is a title screen: a picture that fills the window, the title, and below it one menu in a column (`Lobby`). With
[login](login.md) it shows only "Sign in" until somebody has signed in, then also the account's name and "Sign out" in a corner, and the
forms have no Player Name.

**The menu**, from above:
- **Continue** and "Your Worlds", the [list of worlds](#the-list-of-worlds), if there are any
- **Create New World** and **Join Existing World**, each of which opens its form in place of the menu. Without worlds the
  first one is the main button, the large one

**Back**, or Escape wherever the focus is, leads from a form to the menu. A form keeps what was typed until the page is left, but no
error. A form that opens has the focus in its first field, and after Back the button that opened it has it. While a world is being opened or
created all buttons are disabled, and Escape does nothing.

**The picture** is `src/assets/city.png`, 640×360, drawn by [generate-art.js](../../../frontend/scripts/generate-art.js). In
[LandingPage.css](../../../frontend/src/pages/LandingPage.css) an art pixel has the least whole number of screen pixels (`--px`) with
which it covers the window. What does not fit is cut off at the sides, the top or the bottom, so that the figure on the bridge stays in the window.
The title lies on it, over a dark veil (`.landing-header::before`), as the moon is behind it in some windows. In a window of 1280×720 or more everything fits, and only the list scrolls;
in a smaller one, or with a default font so large that the list would have no room, the page scrolls over the picture.

**State**: openForm (`create`, `join` or null for the menu), lastForm, roomName, roomCode, playerName, roomPassword, error,
isLoading

**Key functions:**
- `handleCreateGame()` - Validates fields, calls `createWorld()`, navigates to its address
- `handleJoinGame()` - Validates fields, calls `joinWorld()`, navigates to its address

**Errors:** when a create or a join is refused, the form shows the `error` text of the server's
response, such as "invalid room password" or "Room is full". Without a response, or when it has no
such text, the form shows "Failed to connect to server". Either way it can be sent again.

**Form fields:**

| Create World | Join World |
|-------------|-----------|
| World Name | World Code |
| Player Name | World Password |
| | Player Name |

The name fields, World Name included, take at most 64 characters, the server's limit. The lobby shows no maps: a
new world starts in the first [zone](../backend/zones.md), the Vale.

### GamePage ([pages/GamePage.js](../../../frontend/src/pages/GamePage.js))

Container component that extracts URL parameters and renders GameWrapper, with what the [overlay and the
menu](#overlay-and-menu) say. It fills the window (`.game-container`) and does not scroll.

**URL query parameters** (read with `useLocation()` in `GamePage`):
- `roomId`, `playerId`, `playerToken` - Session identifiers (required). The page replaces `roomId` when the player is in
  another zone of its world, as the game says through `onGameInfoChange`, so that it is right after a reload
- `canvasSizeX`, `canvasSizeY` - The screen of the map, the limit of the [view](engine.md#camera-camerajs) (required)
- `roomCode`, `isSpectator` - Optional. The code is for [the way back](#the-way-back).
  `isSpectator` is in the address of a page that [watches a training
  room](protocol.md#session-state-via-url), and counts until the first full update
- Training mode: `trainingMode`, `tickMultiplier`, `maxGameDurationSec`, `maxKills`

Redirects to `/` with `navigate('/')` if required parameters missing.

The heading at the top left names the room ("World: <name>"): the `roomName` of the room's settings from the
newest full update, so that it follows a rename, and in a training room, which has no settings, the
name of the rejoin. Below it the page shows "Zone", the name of the map that the player is on. The menu has "Player Name", "World Code" and
"Password" when they are set. They come from `onGameInfoChange`, so from the `RejoinGameResponse`.

The menu shows "Game master: <name>" for the room's [game
master](../backend/game-master.md#game-master), the player who may manage its bots,
and "Game master: you" to the game master itself. With none it shows nothing. `GameModule` takes it
from the newest full update (`gameMasterId` and `gameMasterName`: the page has no state of a player who is
far away to take the name from) and passes each change to the page through `onGameMasterChange`, as it passes
the room's name through `onGameInfoChange`. An update that is not full, or a full one older than the
last applied, leaves it as it is.

**Settings.** In every room the menu has a "Settings" button, which opens the "World settings" window, a `<dialog>`
([components/RoomSettingsDialog.js](../../../frontend/src/components/RoomSettingsDialog.js)). Its switch "Sound" is each
player's own: everybody can use it, and it counts at once, so that Cancel does not take it back (see
[Mute](effects.md#sounds-soundsjs)). In a training room, which has no
[settings](../backend/game-master.md#settings), there is nothing else in it but **Close**. Elsewhere it also has the one
setting of the room, "World Name". `GameModule` passes the room's `settings` to the page through
`onSettingsChange`, as it passes the game master. The window shows the name the room has, and
follows it until the game master types another, which starts a draft. **OK** sends the draft with
`changeSettings()` and closes the window once the server accepts it; with nothing changed it sends
no request and closes. A refusal keeps the window open with the server's error and the draft, unless the [login has
ended](login.md#renewing-the-token): then the window closes, and the page says so with "Sign in".
**Cancel** and Escape close it and drop the draft. The name takes at most 64 characters
(`MAX_ROOM_NAME_LENGTH`, which the create form uses too), and with it empty or only spaces OK is
disabled and a hint says "The world needs a name". The keys typed into the field are not the game's
(see `handleKeyDown()` in GameModule.js). Everyone else sees the name read only, with "Only the
game master can change the name" and one **Close** button.

GamePage renders the window beside the menu and not in it: a modal window in a menu that closes would be hidden, and
still block the page.

In the menu the page also renders [BotsPanel](#botspanel-componentsbotspaneljs), the "Bots" section,
which shows itself only in a game with [bot players](../backend/bot-api.md#bot-players). The quest has
none for now.

**Role.** The page takes whether this person plays or is a [spectator](../backend/rooms.md#spectators) of a
training room from `onSpectatorChange`, and from the URL until the first full update.

In the menu a player sees how to connect an Xbox controller, since the browser reports none
before a button on it is pressed, and the controls of all devices
([components/GameControls.js](../../../frontend/src/components/GameControls.js)) in a `<details>` that starts
collapsed. A spectator sees neither, but at the bottom of the game "You are spectating", in a world a line about the key of the [zone map](#zone-map), and
"Training Mode - Nx Speed", "Max Duration" and "Max Kills" from the training URL parameters.

### BotsPanel ([components/BotsPanel.js](../../../frontend/src/components/BotsPanel.js))

The "Bots" section of the menu, which stays on the page while the menu is closed: the room's bots of the Bot Service, by
name. GamePage renders it with the room ID, the player token from the URL, whether the player is
the game master, and `onLoginEnded`, which it calls when a list finds the [login
ended](login.md#renewing-the-token). React draws it, not the game engine, as everything around the
canvas (see [Hybrid Design](overview.md#hybrid-design)).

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
- **Focus:** a clicked button gives up the focus, so that Space rolls and does not press it again.
  So does the choice of the difficulty once it changes.

### GameWrapper ([components/GameWrapper.js](../../../frontend/src/components/GameWrapper.js))

Bridge between React and game engine: the canvas, which fills the window, and what lies [over it](#overlay-and-menu).

**Props**: roomId, playerId, playerToken, canvasSizeX, canvasSizeY,
setPlayerName, setRoomName, setRoomCode, setRoomPassword, setGameMaster, setIsSpectator,
setSettings, setZone, onGone, onLoginEnded, wayBack, onExitGame, title and menu (what the corner and the menu show),
children (what else lies over the game)

**Initialization** (the `useEffect` that calls `initGame()`):
- Creates canvas ref
- Calls `window.gameInstance.initGame()` with callbacks for connection status, game info,
  errors, and a room or player that is gone
- Does nothing on unmount: the browser's Back button leaves the game open, and the Exit Game button
  calls `exitGame()`

**Callbacks:**
- `onConnectionChange` - Updates connected state. While it is false the page shows "Connecting to
  server..."
- `onGameInfoChange` - Propagates room/player info to parent, and the zone as `{playerId, roomId, name}` through `setZone`
- `onGameMasterChange` - Propagates the game master, as `{id, name, isYou}` or null, to parent
- `onSpectatorChange` - Propagates whether this person spectates, or null before the first full
  update, to parent through `setIsSpectator`, once for each change
- `onSettingsChange` - Propagates the room's settings, or null without any, to parent, once for each
  change
- `onInventoryChange` - Sets the weapons of the player's hero, or null for a spectator,
  once for each change
- `onHeroSheetChange` - Sets the level, the attributes and the skills of the hero, in the same way
- `onTalkChange` - Sets the line of the [conversation](talk-window.md), or null
- `onTravelChange` - Sets the [travels](travel-window.md) that the hero can begin, or null
- `onOpenWindowChange` - Which window is open: `menu`, `inventory`, `hero`, `travel` or null
- `onUnmarkedChange` - Sets who is listed below the [zone map](#zone-map), or null in a room without one, once for each
  change
- `onZoneMapOpenChange` - Shows and hides the zone map
- `onError` - Sets the error the page shows, such as a refused rejoin, the server's `ErrorMessage`
  ("Room not found") or "Connection error". Each successful rejoin clears it with null
- `onGone` - Passes the server's reason on once it does not know the room or the player any more, which starts
  [the way back](#the-way-back)
- `onLoginEnded` - Passes the reason on once only a new [sign-in](login.md#renewing-the-token) can go on with the game

While there is a `wayBack`, its text is shown in place of the error and of "Connecting to server...", and once it is
over with a "Back to the lobby" button, and with "Sign in" too if the login has ended (`needsLogin`).

### Overlay and menu

`GameWrapper` lays these over the canvas, in this order from below:

- **The [zone map](#zone-map)**, while it is open, whatever else is.
- **The corner** at the top left, always: the world's name and the zone, "Menu (Esc)", "Map (M)" in a world, and for a hero "Inventory (I)" and "Hero (K)". With free
  points the last one says how many, of attributes and skills together: "Hero (K): 4".
- **The text of a spectator** at the bottom.
- **The menu** ([GameMenu](../../../frontend/src/components/GameMenu.js)) or the window of the [inventory](#inventory-window), the [hero](#hero-window) or the [fires](travel-window.md), at the
  right. `openWindow` of `GameModule` says which one is open, so opening one closes the others.
- **The [talk window](talk-window.md#the-window)** at the bottom right, in a conversation, whatever `openWindow` says.
- **Messages** in the middle at the top: "Connecting to server...", an error, or the [way back](#the-way-back), so they show
  whichever window is open. Only a modal window, that of the settings, is over them.

Escape, the button and **Close** close the menu. It holds the player's name, the code and the password, the game master,
Settings with the sound, the bots, the controls and Exit Game. It is a `<dialog>` that is open but not modal, so the
player walks and fights on beside it. It stays on the page while it is closed, so that the list of bots goes on.
A window that is higher than the page scrolls inside itself.

**The mouse.** The texts let it through to the game (`pointer-events: none`), so a click on the world's name strikes. A click on a
button or in a window is no attack (see `handleCanvasMouseDown()` in [Input handling](input.md#input-handling-gamemodulejs)). A clicked
button gives up the focus (`click()` in [click.js](../../../frontend/src/click.js)), or Space would press it again.

### The list of worlds

[worlds.js](../../../frontend/src/worlds.js) keeps the worlds that this browser has played in its `localStorage`,
under `adventure-quest.worlds`: for each code one entry `{code, name, password, playerName, players, playedAt}`. Entries from before worlds had zones also have a `mapType`, which nothing reads. The
server has no list of anybody's worlds. A storage belongs to an address with its port, so another browser, or the
same one at another address, has a list of its own. `players` are the last 10 players (`MAX_PLAYERS`) that the server
gave this browser in the world, each `{id, name}`, for [the way back](#the-way-back).

- **With [login](login.md)** an entry also has `account`, the ID of the account that played it, and only that account sees
  it. Two accounts have an entry each for the same code. Everybody sees an entry without `account`, from before login, and
  whoever plays it takes it over.
- **An entry comes** with a create or a join whose answer says `saved` (`rememberWorld()`), so none for a training
  room or on a server without a database. It replaces the entry of the same world, with the name of the player
  too. The list keeps the 20 played last (`MAX_WORLDS`) of each account.
- **A new name** of the world comes with the room's settings, which GamePage passes to `renameWorld()`. That adds no
  entry.
- **The lobby** shows them as "Your Worlds" ([WorldList](../../../frontend/src/components/WorldList.js)) in its menu, last played first, with the player's name.
  Without any neither the section nor Continue is there. `useWorlds()` follows changes, those of other tabs included.
- **Play** joins with the password and the name of the entry, or with login that of the account, always as a player. When that is refused, the
  server's reason shows at the world, which stays in the list: it may be full, or the name or, with login, the account may be playing.
- **Continue** does what Play does for the world played last, whose name it shows. A refusal shows below the button.
- **Remove** takes the world off this list only, as the section says.
- **A storage that is blocked, full or holds something else** never stops the page: what is no entry is left out, and
  what cannot be written is not kept.

[play.js](../../../frontend/src/play.js) has the create and the join that the lobby and the way back share. Before
`joinWorld()` sends a join, it waits for `exitGame()` of the [game engine](engine.md#gamemodule-gamemodulejs): the
Back button leaves the game open, and the server would refuse a name or account that is still playing. A join that its page gave
up meanwhile is left again (`leavePlayer()`), and the next join waits for that, 2 s at most.

### The way back

When the server refuses a rejoin with "Room not found" (it has started anew, or the world went to sleep) or
"Player not found in room" (60 s [without a connection](../backend/rooms.md#without-a-connection), an exit, or a join that
took the place of its [name or, with login, account](../backend/rooms.md#usernames)),
the page joins the world again by itself: `useWayBack()` in [useWayBack.js](../../../frontend/src/useWayBack.js).

- **It joins** with the password and the player's name from the list of worlds.
- **Only for a player of this browser:** the `playerId` of the address must be in the `players` of its world.
  Otherwise a link that somebody wrote could join a kept world. Such a page, and one whose world is not in the list or
  is a training room, shows the reason.
- **Exit Game** replaces the game's address with the lobby, so that Back does not start a way back.
- **The new address** replaces the old one in the history, so that Back leads to the lobby.
- **Without an answer, and after a 429, 502, 503 or 504,** it tries again after 2, 4, 8, 16 and 30 s
  (`RETRY_DELAYS_MS`), or later if `Retry-After` asks for it. Meanwhile the page says so.
  A 409 after a try without an answer is tried again too: that try may have joined, and its player then holds the
  name or account for 10 s.
- **A login that has ended** ends it too, with "Sign in", which leads back to the same address. One that cannot be renewed or
  checked yet is tried again as a 503.
- **Any other refusal ends it**, such as "Alice is playing in this game" when the name or account has joined from another page. So does
  the last retry. The page then shows the reason and "Back to the lobby".
- **A third way back within 5 minutes** is not begun (`MAX_WAYS_BACK`), so that two tabs with one address do not
  throw each other out for ever. The count is that of the open page.
- **Leaving the page** ends it, and a player that has joined meanwhile leaves again.

### Inventory window

[InventoryWindow](../../../frontend/src/components/InventoryWindow.js), which `GameWrapper` shows over the
right of the game while the player has it open: with I, the "Inventory (I)" button or its own **Close**. It
lists the weapons of the hero in the order in which Q goes through them, the sword first, each with its name
and what it does (`detailsOf()` in Inventory.js), such as "22–28 damage, melee, 0.4 s, reach 34" or for a bow "range 360": the range of its damage with the [attributes](../backend/progression.md#attributes) and the
[skills](../backend/progression.md#skills) of the hero, its attack set, how long an attack takes by the hero's `times`, and how far it goes. The equipped one says "Equipped" and the others have **Equip**. All but the sword have
**Drop**. The list is `inventory` of `GameModule`, which follows the server's updates, so it changes with
each pickup and only once the server has done what a button asks. The buttons are disabled while the hero is
dead.

As the [menu](#overlay-and-menu), it is not modal, and a click in it is no attack. The window closes when the page has no hero any more.

### Hero window

[HeroWindow](../../../frontend/src/components/HeroWindow.js) shows `heroSheet` of `GameModule`: the level, and two parts, each with its free points and its own
**Take back all points**. "Attributes" has each [attribute](../backend/progression.md#attributes) with its value and what it gives now. "Skills" has the
[skill trees](../backend/progression.md#skills), and each skill with its rank as "2 / 5" and what it gives now and at the next rank, the damage of one that works with the weapon in hand as a range. It opens and closes with K, "Hero (K)" or its **Close**, and
otherwise works as the inventory window does, in whose place it opens.

- **+1** and **+5** spend points on an attribute, +5 as many as there are up to five. They are disabled without a free point.
- **−1** takes one back, and is disabled at the start of the attribute. So it is for a point that a learned skill needs, and the row says which: "Bulwark needs 20".
- **+1** of a skill learns a rank, and is disabled without a free skill point, at the last rank, and without what the skill needs, which its row says: "Needs 20 Constitution",
  "Needs Vigor". **−1** takes a rank back, and is disabled at rank 0 and for a rank that another skill needs: "Bulwark needs rank 1".
- An [active skill](../backend/progression.md#active-skills) shows its damage with the weapon in hand now and at the next rank, or "Needs a melee weapon" with one that it does not work with. A [spell](../backend/spells.md#spells) shows its own damage, whatever the weapon. Below that are
  its synergy, how far it explodes or reaches, whom it strikes and how long it slows, its stamina, rounded up, or of a spell its mana, and its cooldown, once learned that of `times` if that has it. Challenge shows how much it heals, and below that its taunt.
- **Slot 1 to 4**: a learned active skill has a button for each [slot](../backend/progression.md#slots). The one that it is in is pressed (`aria-pressed`). Another one
  moves it there, where it changes places with what is there, and the pressed one empties its slot.
- **Take back all points** does not ask, since it costs nothing to spend them again.
- They work for a dead hero too. An attribute that the page does not know is there with its ID as its name, without what it gives, and so is a skill, in a tree "Other".

### Zone map

[ZoneMapWindow](../../../frontend/src/components/ZoneMapWindow.js), which `GameWrapper` shows over the middle of the
game while the player has it open: with M, the "Map (M)" button of the corner or its own **Close**. It shows the outline of the whole
zone and where its players are, and stays open when the hero goes into another zone. There is none in a training room,
which gets no [`Party`](protocol.md#order-of-party-messages), so the button is not there and M does nothing.

As the [menu](#overlay-and-menu), it is not modal, and a click in it is no attack. The game shows through it. It is open
beside the menu, the inventory or the hero window too, which lie over it. It begins below the corner's row of buttons. In a narrow window
the corner has more rows, which lie over the map, so its buttons stay in reach.

- **On the map** ([ZoneMap.js](../../../frontend/public/ZoneMap.js), drawn by `GameModule` in every frame): the walls,
  a circle in the [colour](../../../frontend/public/PlayerColor.js) of each other player in the zone with its name, and a
  yellow diamond with "You" for the own hero. A dead one is dimmed. The own hero is where the page has it, without waiting
  for a `Party`. Enemies, items, bolts, fires and passages are not on it.
- **Below it**: the players in other zones and the spectators, by name and zone.
- **Turned like the game**: the zone is a diamond, twice as wide as high, by the [projection](engine.md#camera-camerajs), so that up on
  the map is up on the screen.
- **Size**: the whole zone (`zoneMapSize()`) in at most `ZONE_MAP_PART` (75 %) of the width and the height of the game's canvas.
