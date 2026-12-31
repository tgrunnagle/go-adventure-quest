# Game engine and state

> **Covers**: `GameModule`, `GameStateManager`, aiming, the animations manager and the client
> constants.
>
> **Code**: [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js),
> [`frontend/public/Gamepad.js`](../../../frontend/public/Gamepad.js),
> [`frontend/public/GameStateManager.js`](../../../frontend/public/GameStateManager.js),
> [`frontend/public/Aim.js`](../../../frontend/public/Aim.js),
> [`frontend/public/AnimationsManager.js`](../../../frontend/public/AnimationsManager.js),
> [`frontend/public/Constants.js`](../../../frontend/public/Constants.js)
>
> **Related**: [Game objects](objects.md), [Rendering: sprites, blocks and render
> order](rendering.md), [API client and WebSocket communication](protocol.md)

## GameModule ([GameModule.js](../../../frontend/public/GameModule.js))

Singleton `Game` class exposed as `window.gameInstance`. Manages the WebSocket connection of the
open game, input handling, and animation loop. Loading the module connects to nothing. It adds
`mousedown` and `keydown` listeners that unlock sound (`unlockSounds()`), which stay. `initGame()`
starts loading the sprite sheets (`sprites.load()`).

**Key properties**:
- `renderers` - The class of each `objectType`, `RENDERERS` unless the constructor gets another map
- `canvas`, `ctx` - Canvas element and 2D context
- `gameStateManager` - GameStateManager instance
- `keysPressed` - Map of the held keys, by the names sent to the server (`W`, `A`, `S`, `D`,
  `SPACE`), to the devices that hold each one (keyboard, pad), in the order they were pressed
- `guardDevices` - The devices that hold the guard (mouse, pad); `isGuardToRepeat` says whether to press it again after a
  rejoin, and `isContextMenuBlocked` whether the browser's menu stays closed (see Guard below)
- `padState` - What the controller did in the last frame, null while it is not read
- `simTime` - The sim time of the newest update and when it came, for the [seen time](protocol.md#message-types) of inputs
- `socket`, `wsConnected` - The connection of the open game (null without one), and whether it is
  open
- `playerInfo`, `roomInfo` - Player and room of the open game, with the credentials for `RejoinGame`
- `awaitsNewZone` - Whether the hero has gone into another zone whose first full update has not come yet. Until then the page
  keeps the settings, the inventory, the attributes and the skills of the zone before, so its windows stay open
- `gameMaster` - The room's game master as `{id, name, isYou}`, or null
- `isSpectator` - Whether this person watches a training room: the newest full update holds no player of its own.
  Null before the first one
- `settings` - The room's settings from the newest full update, null without any (a training room)
- `inventory`, `heroSheet` - What the player's hero has to fight with, and its level, attributes and skills, null without a hero
- `openWindow` - The window that is open over the game: `menu` ([menu](react-app.md#overlay-and-menu)), `inventory`
  ([inventory window](react-app.md#inventory-window)), `hero` ([hero window](react-app.md#hero-window)) or null, so one at most. `setOpenWindow()` tells React of a change
- `party`, `unmarked`, `zoneMapOpen`, `zoneMapCanvas` - The newest `Party` message (null in a training room), who of it has no
  mark on the [zone map](react-app.md#zone-map), whether its window is open, also beside `openWindow`, and its canvas while the page shows it
- `sentSize` - The size that the page got in its address: how much of a map the server sends (see [Camera](#camera-camerajs))

**Key methods:**

| Method | Purpose |
|--------|---------|
| `initGame()` | Binds canvas, sets up input handlers, starts render loop, connects. For the player already open, in whichever [zone](../backend/zones.md) its address names, it changes only the canvas and the callbacks. For another one it first exits the open game, which the browser's Back button leaves open |
| `connect()` | Opens the connection of the game and keeps it (see [Connection](protocol.md#connection)) |
| `closeConnection()` | Closes the connection normally and ends the attempts to get it back |
| `handleMessage()` | Routes incoming messages by type |
| `animate()` | requestAnimationFrame render loop |
| `exitGame()` | Ends the game at once with `cleanupGame()`, and sends `ExitGame` (`leaveOn()`). Its promise settles once the server has answered, after 2 s at the latest |
| `leavePlayer()` | The same for a player that joined, but whose game was never opened |
| `rejoinGame()` | Sends `RejoinGame`, each time the connection opens |
| `handleRejoinGameResponse()` | Takes in which room and zone the player is in, after a rejoin and when its hero has gone into [another zone](protocol.md#into-another-zone) |

**Input handling**:
- `handleKeyDown/Up` - W, A, S and D -> one `Key` WebSocket message per press and per release, without
  auto-repeat. Space -> one roll per press (see Roll below). Space neither scrolls the page nor presses a focused
  button. These presses are ignored once the canvas has left the page, and when they go to a text
  field of the page, such as the room's name in the window of settings, where they are typed (a
  space too) and not sent. The keys of items (see Items below) act without a modifier or a repeat, and unless they go to a
  field
- `handleEscape` - Escape opens and closes the menu (`toggleMenu()`), also on a page whose game has ended, as in the
  [way back](react-app.md#the-way-back). It leaves the key to the browser
  while a modal window is open, which it closes, and for the list of a select, which gives up the focus
- `pressKey/releaseKey` - Press or release a key for one device. The server holds one state per key,
  so a key is sent as pressed by the first device that holds it, and as released once none does
- `handleBlur` - When the window loses focus, releases every key of the keyboard and the guard of the mouse, and loses the pad
  (see Controller below). The key-ups would otherwise be lost, and the server steers by the keys it
  believes are held
- `resendMoveKeys` - After each rejoin, and in each new zone, sends a key-down for each walk key that any device holds, the last
  pressed one last (`WALK_KEYS`). `SPACE` of a controller is not sent again, since it acts when it is pressed, not
  while it is held
- The mouse handlers listen on the whole `document`, not only the canvas, and unlike the key
  handlers do not check that the canvas is on the page.
- `handleCanvasMouseMove` - Stores the mouse position in the window (`mousePosition`) and makes the
  mouse the aim device (`aimWithMouse()`)
- `handleCanvasMouseDown` - A left press sends a `Click` WebSocket message with its position, through
  `attack()`, which the pad calls too. A right press raises the guard (see Guard below). Both only on the canvas
  itself, so a click on a button or in a window of the overlay attacks nobody. The texts of the overlay let the mouse through
  to the canvas. The other buttons do nothing, and the release of the left one sends nothing
- `updatePad`, `sendPadChanges`, `losePad` - Controller input (see Controller below)
- `sendDirection` - Current player's aim -> `ClientState` WebSocket message, called each frame and
  before each attack with X or LB (see Aim below)

**Roll.** Space, or B of a controller, calls `dodge()`, which sends the message `Action` with
`{type: "dodge", direction}` for a living hero. `walkDirection()` gives the direction of the held walk keys, of both
devices, with the last pressed of two opposite ones as on the server. Without any the hero rolls backwards, away
from the newest aim. The server rolls in the direction from the press, also if the roll has to wait
([the roll](../backend/defence.md#the-roll)). As every input it carries its [seen time](protocol.md#message-types).

**Guard.** The right mouse button and LT hold the [guard](../backend/defence.md#the-guard), while either is held
(`pressGuard()`, `releaseGuard()`).

- **Raising.** Only a press on the canvas does it, for a living hero. The newest aim goes out right before the
  message `Action` with `{type: "guard", isDown: true}`. Each press is sent, also while the other device holds the
  guard: after a guard break the server waits for a new one, and else ignores it.
- **Lowering.** The release of the last device sends `isDown: false`, wherever it happens, also over a window
  (`handleMouseUp()`), as do a loss of focus and of the controller.
- **The browser's menu** stays closed on the canvas, and after a press that began there also elsewhere
  (`handleContextMenu()`).
- **After a rejoin** `resendGuard()` sends the press with `isRepeat: true` if it is still held, unless a blow has
  broken the guard since. The server ignores it too after a break of which the page has not heard. A press
  that found no connection goes out as a release and that press, since the server does not know of it.

**Without stamina.** After each press of an attack, a roll or the guard, `warnWithoutStamina()` lets the
[stamina bar](objects.md#individual-game-objects) flash if the living hero has none.

**Zone map.** `toggleZoneMap()`, on M under the same conditions as the keys of items, opens and closes the
[zone map](react-app.md#zone-map), also for a spectator and a dead hero. `animate()` draws it with `drawZoneMap()`.

**Items.** A living hero acts with its items through these, which send the message [`Action`](../backend/items.md#actions):

| Method | By | Sends |
|---|---|---|
| `pickUp()` | E, Y of the controller | `{type: "pickup"}` |
| `nextWeapon()` | Q, RB | `{type: "equip", target}` for the weapon after the current one |
| `equip(id)`, `dropItem(id)` | The buttons of the window | `{type: "equip"/"drop", target: id}` |

`toggleInventory()`, on I, and `toggleHero()`, on K, open and close their window, in place of the one that is open, and send nothing. The keys do nothing for a
spectator, in a text field, or with a modifier. `weaponsOf()` in
[Inventory.js](../../../frontend/public/Inventory.js) has the order of the weapons: the sword, then the held
items by their weapon and their ID, and after the last one the sword again. The server equips only after an
attack, a roll or a stagger, so `nextWeapon()` goes on from the weapon asked for last (`wantedWeapon`) for `WEAPON_WANTED_MS`
(1 s) after that: two presses in an attack go two further. Any other action with items ends that.

**Attributes and skills.** The buttons of the [hero window](react-app.md#hero-window) send the
[actions with attributes](../backend/progression.md#actions-with-attributes), also for a dead hero: `raiseAttribute(id, points)` one `raise` for each point,
but no more than are free, `lowerAttribute(id)` and `resetAttributes()`. `learnSkill(id)`, `unlearnSkill(id)` and `resetSkills()` do so for skills. `heroSheet()` in
[Progression.js](../../../frontend/public/Progression.js) reads what the window shows from `lvl`, `attrs` and `skills` of the hero.

**Controller** ([Gamepad.js](../../../frontend/public/Gamepad.js)). The client sends the same
messages for a controller as for the keyboard and the mouse, so the server does not know of it.
`animate()` runs these each frame:

1. `updatePad()` takes the first connected controller with the standard mapping (`findPad()`), and
   only while the canvas is on the page, the client has a current player and the window has focus.
   `readPad()` (Gamepad.js) compares it with the last frame. The left stick and the triggers are
   pressed at one level and released below a lower one (the `PAD_*` constants), so one that wavers
   sends nothing more. The right stick has a single threshold, `PAD_AIM_PRESS`. The `CONTROLS` table
   in Gamepad.js says what each control does. A does nothing.
2. The aim is updated and sent, at once if the frame presses an attack (see Aim below).
3. `sendPadChanges()` sends the rest of what changed: key releases, then the keys A, D, S, W and `SPACE`,
   the guard of LT, the items, the roll of B, and the click of RT last. An attack therefore follows the direction aimed in the same frame.

A control that is held when the reading starts counts only after it has been released. That covers
the window getting focus back, a reload, and the press that first makes the browser report the
controller.

When the controller disconnects, or the window loses focus, or the canvas leaves the page,
`losePad()` releases the keys and the guard that it holds.

Browsers report a controller only after a button on it has been pressed, and some only on HTTPS and
`localhost`. Without one, or where reading it throws, the keyboard and the mouse work alone.

## GameStateManager ([GameStateManager.js](../../../frontend/public/GameStateManager.js))

Manages game object instances, processes server updates, and renders to canvas.

**Key properties**:
- `gameObjects` - Plain object of objectId -> GameObject instance
- `trainingInfo`, `roomState` - Training mode overlay data: the room's training info, and the state of
  its rules with the kills
- `settings` - The room's settings from the newest full update (see
  [backend/websocket.md](../backend/websocket.md#websocket-protocol)), null without any, as in a
  training room. A full update without `settings` sets it to null, one older than the last full
  update applied and an update that is not full leave it as it is, and `reset()` clears it
- `currentPlayerObjectId` - Player's own object ID
- `pointer` - Where the reticle is in game coordinates, updated each frame: the mouse position, or a
  point along the controller's aim. Null until the player aims and after `reset()`
- `aimAngle` - The angle a controller aims at, null while the mouse aims (see Aim below)
- `aimOrigin` - Where the player was drawn when its aim was last computed
- `animationManager` - AnimationsManager instance
- `blockLayer` - BlockLayer instance (see [Blocks and
  backdrop](rendering.md#blocks-and-backdrop-blocklayerjs))
- `camera`, `worldSizeX`, `worldSizeY` - The part of the world that the canvas shows, and the size of
  the world (see [Camera](#camera-camerajs))
- `gamePxPerOverlayPx` - The [overlay scale](#camera-camerajs) in game pixels, in which everything is drawn
- `impact` - Impact instance, the shake and hit-pause of the last kill (see [Kill
  effects](effects.md#kill-effects-killeffectsjs))
- `killFeed` - KillFeed instance (see [Kill feed](effects.md#kill-feed-killfeedjs))
- `sounds` - SoundPlayer instance (see [Sounds](effects.md#sounds-soundsjs))
- `fullUpdateSeq`, `objectSeqs`, `trainingInfoSeq` - The order of updates, reset by
  `startUpdateOrder()`: the first two are advanced by `recordUpdateOrder()` and read by
  `isOutdated()`, the last one is checked in `handleGameStateUpdate()` (see [Order of
  updates](protocol.md#order-of-updates))

**Key methods:**

| Method | Purpose |
|--------|---------|
| `handleGameStateUpdate()` | Processes full/partial state updates, creates/updates/destroys objects |
| `handleActorHit()`, `handleActorDied()` | Show a blow and a death: the flash or the burst, the kill feed line, the sound, and for a death of or by the player the shake and the hit-pause |
| `leaveZone()` | Drops every object, effect and overlay of a zone, but neither the pointer nor the kill feed. For a hero that goes into another zone, and a part of `reset()` |
| `updatePrediction()` | Tells the [prediction](prediction.md) (`prediction`) of a new state of the player's hero, once the blocks of the update are there |
| `updateCamera()` | Points the camera at the player's object, each frame |
| `render()` | Draws the world, then the overlays and the reticle |
| `renderWorld()` | Draws the world, or the picture held during a hit-pause |
| `drawWorld()` | Draws the cached backdrop and blocks, then objects by `layer` and animations, all moved by the camera and the shake. |
| `handleMouseMove()` | Stores the pointer position and lets the mouse aim |
| `handlePadAim()` | Lets the controller aim, at an angle or at the aim the player has |
| `endPadAim()` | Lets the mouse aim again, called by `aimWithMouse()` when the mouse moves or a button of it is pressed |
| `updateAim()` | Points the current player at the pointer or along the controller's angle, each frame |
| `pointAlongAim()` | The point at a distance from the player along its aim |
| `getAimState()` | Current player's aim, the server's aim for it, and whether it is alive |
| `drawOverlay()` | Draws the HUD, the training info and the kill feed at the overlay scale |
| `drawTrainingInfo()` | Renders training mode overlay (top-right) and returns where it ends, so that the kill feed starts below it |
| `isReticleShown()` | Whether there is a pointer position and a current player to aim |
| `drawReticle()` | Draws the reticle at the pointer, or a plain ring until `quest.png` loads (`drawPlainReticle()`) |

**State update flow** (`handleGameStateUpdate`):
Steps 1 to 3, and the removal by `object_destroyed` in step 6, skip an object that a newer message
has been applied to, and step 7 skips training info older than the one shown (see [Order
of updates](protocol.md#order-of-updates)).

1. For `fullUpdate`: Remove objects not in payload, except those that an `object_destroyed` event of
   the same message names, which step 6 removes
2. Create new `GameObject` instances by `objectType`, of the class that `RENDERERS` has for it (see
   [Renderers](objects.md#renderers-registryjs))
3. Remove objects whose state is null without an `object_destroyed` event: they left the area that
   the player gets updates of. Update the other existing objects with `setServerState()`, and play the sounds of the change. The
   current player's object records `isCurrentPlayer`. An update without `objectStates` instead
   clears all running animations (`AnimationsManager.reset()`), and when it is full removes every
   object
4. For `fullUpdate`, unless it is older than the last full update applied: set the block layer's
   theme from `mapTheme` (`BlockLayer.setTheme()`, see [Blocks and
   backdrop](rendering.md#blocks-and-backdrop-blocklayerjs)), and take `settings`,
   null when the update leaves it out
5. Record the message's `seq` (`recordUpdateOrder()`)
6. Process events: object_created, object_destroyed, actor_hit, actor_defended, actor_died. One that names an object the
   client does not hold is ignored, except that a hit, a met blow and a kill of an unknown actor still get their sound,
   and a kill its line
7. Store training info for overlay

## Camera ([Camera.js](../../../frontend/public/Camera.js))

**The view** is the part of the world that the canvas shows, `canvasSizeX` by `canvasSizeY` game pixels. The canvas fills
the window, and `viewOf()` ([View.js](../../../frontend/public/View.js)) gives the largest view in its shape within
800×450 (`VIEW_MAX_*_PX`) and within `sentSize`: 800×450 in a window of 16:9, 600×450 in one of 4:3. So nothing is
stretched, a larger window shows larger characters and not more of the map, and the server has sent all
that is in it (see [What a player sees](../backend/quest.md#what-a-player-sees)). `updateCanvasScale()` fits the view and the
resolution to the canvas first in each frame, so a resize needs nothing else, and leaves the size of the world alone.

**The place of the view.** `setWorldSize()` takes `mapSizeX` and `mapSizeY` of the rejoin. `Camera.lookAt()` puts a point in
the middle of the view, to a whole device pixel so that nothing trembles, but shows nothing past the edges of the world.
`updateCamera()` points it at the player's object where it is drawn in the frame, which is [predicted](prediction.md), and
for a spectator at the first living object with `isFollowed`, a hero.

**The overlay scale** is how many CSS pixels a pixel of the overlay is wide: 1 up to a window of 1280×720 and then
growing with it, so 1.5 at 1920×1080 (`overlayScaleOf()`). The HUD, "You died", the training info, the kill feed, and the
names and prompts in the world are drawn at it, so they stay readable in a small window. The reticle and the health bars grow
with the world.

Everything in the world is drawn in world coordinates. `toWorld()` converts a click and the pointer
(`toGameCoordinates()`), `toCanvas()` the reticle.

## Aim ([Aim.js](../../../frontend/public/Aim.js))

The current player's aim is an angle in radians, 0 along +x and positive down the screen. With the
mouse it is the angle from where the player is drawn to the pointer. With a controller it is the
angle of the right stick (see Aim device below). `animate()` runs these in order each frame:

1. `updateCanvasScale()` fits the view to the canvas. `updateAim()` (GameModule.js) then stores the pointer, converted from the last mouse position in the
   window to game coordinates (`toGameCoordinates()`), so a resized or moved canvas does not leave
   it off the cursor. While the controller aims it leaves the mouse out.
2. `GameStateManager.updateAim()`, which it then calls, computes the aim from the stored pointer, so
   it stays on the pointer while the player walks under a still mouse. While the controller
   aims, it takes the stick's angle and places the pointer `PAD_RETICLE_DISTANCE_PX` (120) from the
   player along it.
3. `sendDirection()` sends it as `ClientState` when `shouldSendAim()` (Aim.js) allows: the pointer
   position is known, the player exists and is alive, the socket is open, the aim differs from the
   server's by more than `AIM_SEND_TOLERANCE_RAD` the short way round, and `AIM_SEND_INTERVAL_MS`
   has passed since the last send.
4. `render()` draws the frame. `drawReticle()` marks the stored pointer, so
   the reticle shows exactly where the aim points. While it shows, `updateCursor()` hides the system
   cursor over the canvas. Spectators get no reticle and keep the cursor.

Comparing with the `dir` last received, rather than sending on mouse moves, restores the aim after the
server changed it, as when a hero comes back to life.

**Aim device.** The device used last aims. Moving the mouse or pressing one of its buttons makes it
the mouse. Pressing any button or trigger of the controller, or holding its right stick past the
threshold, makes it the controller. `aimAngle` then keeps the last angle when the stick is let go,
also while the player moves. A change to the controller by a button starts at the angle the player
has, or before any aim the one the server has, so the aim does not jump.

**Attacking with a controller.** RT attacks towards a point `PAD_RETICLE_DISTANCE_PX` from the player along
its aim, where the reticle is (`pointAlongAim()`).

**Aim before an attack or a guard.** X and LB of a controller attack where the server has the hero looking, which
can be 50 ms old, and a guard covers what is there. So just before their key-down `animate()`, and just before a
guard `pressGuard()`, sends the newest aim without waiting for the interval. It
skips the send only when the aim
matches both the server's last state and the last aim sent, since that state can be older than the send.

## AnimationsManager ([AnimationsManager.js](../../../frontend/public/AnimationsManager.js))

Holds short effects, as callbacks that draw a frame and return whether they go on. An **effect** is
something drawn or played because of a change in the game, with no influence on it: the server
decides the game, and effects never delay or change what the client sends. The effects that are not
animations are the shake and the hit-pause, which change how the whole world is drawn, and the sounds. The
death burst comes from `createBurstAnimation()` ([Kill effects](effects.md#kill-effects-killeffectsjs)), what a
guard shows from `createDefenceAnimation()` ([Effects of a guard](effects.md#effects-of-a-guard-defenceeffectsjs)),
and a class of an object can return one from `onCreateAnimation()` and `onDestroyAnimation()`.

**Key methods:**

| Method | Purpose |
|--------|---------|
| `registerAnimation()` | Add animation function to active set |
| `reset()` | Drops every running animation, called by `GameStateManager.reset()` and by an update without `objectStates` |
| `render()` | Renders active animations, removes completed ones |

## Constants ([Constants.js](../../../frontend/public/Constants.js))

Game timing and rendering constants:
- The largest view and the window from which the overlay grows (`VIEW_MAX_*_PX`, `OVERLAY_WINDOW_*_PX`)
- Kill effect settings (`KILL_PARTICLE_*`, `SHAKE_*`, `HIT_PAUSE_MS`): particles, shake, hit-pause
- Effects of a guard (`DEFENCE_*`, `PARRY_FLASH_*`): sparks, their colours, the flash of a parry
- Sound settings (`SOUND_*`): volume, volume of other players' sounds, repeat time
- Colour of a player: saturation and lightness (`PLAYER_COLOR_*`), see
  [PlayerColor.js](../../../frontend/public/PlayerColor.js)
- Backdrop colour while the theme is unknown, the size of the ground's picture, and block cell size
  (`BACKDROP_COLOR`, `GROUND_*`, `BLOCK_CELL_PX`)
- Aim sending: `AIM_SEND_INTERVAL_MS = 50`, `AIM_SEND_TOLERANCE_RAD = 0.01`
- Controller settings (`PAD_*`): press and release levels, reticle distance
- Actors: walk frames, swing, bow draw, health bars, names, rolls, guard, stagger (`ACTOR_*`, `HERO_*`, `ENEMY_*`), and the HUD with its bars
- Items: `PICKUP_PX = 40`, mirroring the server's `PickupPx`, the look of an item and its text (`ITEM_*`),
  and `WEAPON_WANTED_MS`
- Training overlay settings (`TRAINING_TEXT_*`)
- Overlay margin and name length (`OVERLAY_MARGIN_PX`, `OVERLAY_NAME_LENGTH`)
- Kill feed settings (`KILL_FEED_*`)
- Plain reticle settings (`RETICLE_*`): size, line and outline widths, colours
