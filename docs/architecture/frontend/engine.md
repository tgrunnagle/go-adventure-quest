# Game engine and state

> **Covers**: `GameModule`, `GameStateManager`, the camera, the animations manager and the client
> constants.
>
> **Code**: [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js),
> [`frontend/public/GameStateManager.js`](../../../frontend/public/GameStateManager.js),
> [`frontend/public/Camera.js`](../../../frontend/public/Camera.js),
> [`frontend/public/AnimationsManager.js`](../../../frontend/public/AnimationsManager.js),
> [`frontend/public/Constants.js`](../../../frontend/public/Constants.js)
>
> **Related**: [Input and aim](input.md), [Game objects](objects.md), [Rendering: sprites, blocks and render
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
- `keysPressed` - Map of the held keys (`W`, `A`, `S`, `D` and `SPACE`) to the devices that hold each one (keyboard,
  pad), in the order they were pressed
- `walkKeys` - The walk keys that the server holds for those, which are others (see [Walking](input.md#input-handling-gamemodulejs))
- `guardDevices` - The devices that hold the guard (mouse, pad); `isGuardToRepeat` says whether to press it again after a
  rejoin, and `isContextMenuBlocked` whether the browser's menu stays closed (see [Guard](input.md#input-handling-gamemodulejs))
- `padState` - What the controller did in the last frame, null while it is not read
- `simTime` - The sim time of the newest update and when it came, for the [seen time](protocol.md#message-types) of inputs
- `socket`, `wsConnected` - The connection of the open game (null without one), and whether it is
  open
- `playerInfo`, `roomInfo` - Player and room of the open game, with the credentials for `RejoinGame`
- `awaitsNewZone` - Whether the hero has gone into another zone whose first full update has not come yet. Until then the page
  keeps settings, inventory, attributes and skills of the zone before, so its windows stay open
- `gameMaster` - The room's game master as `{id, name, isYou}`, or null
- `isSpectator` - Whether this person watches a training room: the newest full update holds no player of its own.
  Null before the first one
- `settings` - The room's settings from the newest full update, null without any (a training room)
- `inventory`, `heroSheet` - What the player's hero has to fight with, and its level, attributes and skills, null without a hero
- `talk` - The line of the conversation that the hero is in, or null ([talk window](talk-window.md))
- `travel` - The travels that the hero can begin from the fire beside it, as `{here, fires, isHunted}`, or null ([travel window](travel-window.md))
- `openWindow` - The window that is open over the game: `menu` ([menu](react-app.md#overlay-and-menu)), `inventory`
  ([inventory window](react-app.md#inventory-window)), `hero` ([hero window](react-app.md#hero-window)), `travel` or null, so one at most. `setOpenWindow()` tells React of a change
- `party`, `unmarked`, `zoneMapOpen`, `zoneMapCanvas` - The newest `Party` message (null in a training room), who of it has no
  mark on the [zone map](react-app.md#zone-map), whether its window is open, also beside `openWindow`, and its canvas while the page shows it
- `sentSize` - The size that the page got in its address: the limit of the view (see [Camera](#camera-camerajs))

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

Input is in its own file: [Input and aim](input.md).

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
- `pointer` - The place on the ground that the reticle means, updated each frame: that of the mouse, or a
  point along the controller's aim. Null until the player aims and after `reset()`
- `aimAngle` - The angle on the ground a controller aims at, null while the mouse aims (see [Aim](input.md#aim-aimjs))
- `lockedId` - The ID of the [locked target](input.md#aim-aimjs), or null without one. `lockedTarget` is its object
- `animationManager` - AnimationsManager instance
- `blockLayer`, `walls` - BlockLayer and Walls instance (see [Ground](rendering.md#ground-blocklayerjs) and
  [Walls](rendering.md#walls-wallsjs))
- `camera`, `worldSizeX`, `worldSizeY` - The part of the world that the canvas shows, and the size of
  the world (see [Camera](#camera-camerajs))
- `gamePxPerOverlayPx` - The [overlay scale](#camera-camerajs) in game pixels, in which everything is drawn
- `impact` - Impact instance, the shake and hit-pause of the last kill (see [Kill
  effects](effects.md#kill-effects-killeffectsjs))
- `killFeed` - KillFeed instance (see [Kill feed](effects.md#kill-feed-killfeedjs))
- `story` - Story instance (see [The main quest](effects.md#the-main-quest-storyjs))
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
| `leaveZone()` | Drops every object, effect and overlay of a zone, and ends the lock, but drops neither the pointer, nor the kill feed, nor the goal. For a hero that goes into another zone, and a part of `reset()` |
| `updatePrediction()` | Tells the [prediction](prediction.md) (`prediction`) of a new state of the player's hero, once the walls of the update are there |
| `updateCamera()` | Points the camera at the player's object, each frame |
| `render()` | Draws the world, then the overlays and the reticle, at a time of the page and the sim time that it shows |
| `renderWorld()` | Draws the world, or the picture held during a hit-pause |
| `drawWorld()` | Draws the ground, then objects and walls from back to front, and animations, all moved by the camera and the shake (see [Render order](rendering.md#render-order-gamestatemanagerjs)) |
| `handleMouseMove()` | Stores the pointer position and lets the mouse aim |
| `handlePadAim()` | Lets the controller aim, at an angle or at the aim the player has |
| `endPadAim()` | Lets the mouse aim again, called by `aimWithMouse()` when the mouse moves or a button of it is pressed |
| `updateAim()` | Points the current player at `aimedPlace()` or along the controller's angle, each frame. Under a lock that angle only places the pointer |
| `aimedPlace()` | The [place that the mouse aims at](input.md#aim-aimjs): that of the locked target, or that of the living enemy whose figure is under it, with the `height` of the mouse on that, or else the pointer |
| `switchLock()` | Locks the aim on the enemy nearest to the reticle, changes to another one or ends the [lock](input.md#aim-aimjs) |
| `setLock()`, `checkLock()` | Sets the locked target, and ends the lock after an update in which the target or the hero died or went |
| `getAimState()` | Current player's aim, the server's aim for it, and whether it is alive |
| `drawOverlay()` | Draws the HUD, the health of a [boss](objects.md#individual-game-objects) that fights, the [main quest](effects.md#the-main-quest-storyjs), the training info and the kill feed at the overlay scale |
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
   theme from `mapTheme` (`BlockLayer.setTheme()`, see [Ground](rendering.md#ground-blocklayerjs)), and take `settings`,
   null when the update leaves it out
5. Record the message's `seq` (`recordUpdateOrder()`)
6. Process events: object_created, object_destroyed, actor_hit, actor_defended, actor_taunted, exploded, chained, actor_died, actor_spoke. One that names an object the
   client does not hold is ignored, except that a hit, a met blow and a kill of an unknown actor still get their sound,
   and a kill its line
7. Store training info for overlay

## Camera ([Camera.js](../../../frontend/public/Camera.js))

**The projection.** The server knows places on the ground, x to the east and y to the south, and the page shows them from an angle, from the
south-east. `project()` gives where a place is on the screen, in game pixels: `right = 0.7 (x - y)` and `down = 0.35 (x + y)`. So a
cell of 20 px is a diamond 28 px wide and 14 px high, north is up to the right, and a circle on the ground an oval (`groundOval()`).
`unproject()` is the reverse, and `projectAngle()` and `unprojectAngle()` do the same for directions. `projectedLength()` gives how
long a pixel along a direction on the ground looks: 0.99 straight to the side, 0.495 straight up or down. Only these know the
numbers. The server has a copy of them, to send all that a view shows ([what a player
sees](../backend/quest.md#what-a-player-sees)). What stands is drawn upright, up from the projected place.

**The view** is the part of the world that the canvas shows, `canvasSizeX` by `canvasSizeY` game pixels. The canvas fills
the window, and `viewOf()` ([View.js](../../../frontend/public/View.js)) gives the largest view in its shape within
800×450 (`VIEW_MAX_*_PX`) and within `sentSize`: 800×450 in a window of 16:9, 600×450 in one of 4:3. So nothing is
stretched, a larger window shows larger characters and not more of the map, and the server has sent all
that is in it (see [What a player sees](../backend/quest.md#what-a-player-sees)). `updateCanvasScale()` fits the view and the
resolution to the canvas first in each frame, so a resize needs nothing else, and leaves the size of the world alone.

**The place of the view.** `setWorldSize()` takes `mapSizeX` and `mapSizeY` of the rejoin. `Camera.lookAt()` puts a place in
the middle of the view, to a whole device pixel so that nothing trembles. Also at an edge of the world, past which it is
dark (`OUTSIDE_COLOR`).
`updateCamera()` points it at the player's object where it is drawn in the frame, which is [predicted](prediction.md), and
for a spectator at the first living object with `isFollowed`, a hero. Without any it stays where it was, and before
the first one it shows the middle of the world.

**The overlay scale** is how many CSS pixels a pixel of the overlay is wide: 1 up to a window of 1280×720 and then
growing with it, so 1.5 at 1920×1080 (`overlayScaleOf()`). The HUD, "You died", the training info, the kill feed, what the [main quest](effects.md#the-main-quest-storyjs) says, and the
names and prompts in the world are drawn at it, so they stay readable in a small window. The reticle and the health bars grow
with the world.

Everything in the world is drawn where `project()` puts it, and the camera moves that. `toWorld()` gives the place on the ground
that a point of the canvas shows, for the pointer (`toGameCoordinates()`), from which the [aim](input.md#aim-aimjs) and a click take their place, and `toCanvas()` the reverse, for the reticle.

## AnimationsManager ([AnimationsManager.js](../../../frontend/public/AnimationsManager.js))

Holds short effects, as callbacks that draw a frame and return whether they go on. An **effect** is
something drawn or played because of a change in the game, with no influence on it: the server
decides the game, and effects never delay or change what the client sends. The effects that are not
animations are the shake and the hit-pause, which change how the whole world is drawn, and the sounds. The
death burst comes from `createBurstAnimation()` ([Kill effects](effects.md#kill-effects-killeffectsjs)), what a
guard shows from `createDefenceAnimation()` ([Effects of a guard](effects.md#effects-of-a-guard-defenceeffectsjs)), an explosion from
`createExplosionAnimation()` ([Explosions](effects.md#explosions-explosioneffectsjs)), the path of Chain Lightning from `createChainAnimation()`,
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
- Backdrop colour while the theme is unknown, the colour past the edges of the map, the size of the ground's picture, and block
  cell size (`BACKDROP_COLOR`, `OUTSIDE_COLOR`, `GROUND_CELLS`, `BLOCK_CELL_PX`)
- Walls: height, how see-through they get and how fast, shadow, plain colours (`WALL_*`)
- Aim sending: `AIM_SEND_INTERVAL_MS = 50`, `AIM_SEND_TOLERANCE_RAD = 0.01`
- Controller settings (`PAD_*`): press and release levels, reticle distance
- The lock on an enemy (`LOCK_*`): how far from the reticle another one can be for a change to it, and the ring around the locked target
- Actors: the height of the middle of a body (`BODY_HEIGHT_PX`), walk frames, swing, bow draw, health bars, rolls, guard, stagger, taunt, shadows (`ACTOR_*`, `HERO_*`, `ENEMY_*`), bolts (`BOLT_*`), and the HUD with its bars and its active skills (`HUD_*`)
- Explosions: times, colours and sparks (`EXPLOSION_*`)
- The ring of Frost Nova (`NOVA_*`) and the path of Chain Lightning (`CHAIN_*`): times, sizes and colours, and the colours of ice and lightning (`ICE_COLOR`, `LIGHTNING_COLOR`)
- What the main quest says: times, width, font and colours (`GOAL_*`, `NEW_GOAL_*`, `LAST_WORDS_*`, `STORY_*`)
- Texts in the world, which are names and those at items and passages: colour, outline and its width (`WORLD_TEXT_*`)
- Items: `PICKUP_PX = 40`, mirroring the server's `PickupPx`, the look of an item and its text (`ITEM_*`),
  and `WEAPON_WANTED_MS`
- Training overlay settings (`TRAINING_TEXT_*`)
- Overlay margin and name length (`OVERLAY_MARGIN_PX`, `OVERLAY_NAME_LENGTH`)
- Kill feed settings (`KILL_FEED_*`)
- Plain reticle settings (`RETICLE_*`): size, line and outline widths, colours
