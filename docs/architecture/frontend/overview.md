# Frontend overview, directory tree and quick reference

> **Covers**: The tech stack, the source tree of `frontend/`, the hybrid React and canvas design,
> key code locations and extension points.
>
> **Code**: [`frontend/`](../../../frontend/)
>
> **Related**: [Game engine and state](engine.md), [React application](react-app.md), [API client
> and WebSocket communication](protocol.md), [Architecture index](../README.md)

Hybrid web client combining React for UI/routing with a vanilla JavaScript game engine for real-time
canvas rendering and WebSocket communication.

## Tech Stack

- **React 19** with functional components and hooks
- **React Router 7** for client-side routing
- **Axios** for HTTP API calls
- **Canvas 2D API** for game rendering
- **Create React App + Craco** for build tooling

## Directory Structure

```
frontend/
├── public/                         # Game engine (vanilla JS)
│   ├── index.html                  # Entry HTML, loads config + game module
│   ├── config.js                   # Generated from .env (backend URLs, login)
│   ├── GameModule.js               # WebSocket, input handling, animation loop
│   ├── GameStateManager.js         # Object lifecycle, canvas rendering
│   ├── Camera.js                   # The projection of the ground to the screen, and where the view is
│   ├── View.js                     # The size of the view and the scale of the overlay, by the window
│   ├── Weapons.js                  # The look, name and numbers of each weapon
│   ├── Progression.js              # How experience gives levels, and what attributes and skills give
│   ├── Inventory.js                # What a hero holds, and the item in its reach
│   ├── Talk.js                     # The NPC in reach of a hero, and the line of its conversation
│   ├── Animation.js                # How far the clip of what an actor does is
│   ├── Clips.js                    # The clips of a hero: how many frames and directions, and which frame shows when
│   ├── Equipment.js                # What a hero is drawn with: the layer of each thing it holds or wears
│   ├── ActorFrames.js              # Where each frame of an actor sheet is, written by scripts/generate-actor-art.js
│   ├── Travel.js                   # The fires between which a hero can travel
│   ├── AnimationsManager.js        # Short-lived visual effects
│   ├── DefenceEffects.js           # Sparks of a blow that met a guard, and the flash of a parry
│   ├── ChainEffects.js             # The path of Chain Lightning
│   ├── NovaEffects.js              # The ring of Frost Nova
│   ├── ExplosionEffects.js         # The fire of a spell that explodes
│   ├── KillEffects.js              # A kill's particles, shake and hit-pause, reduced motion
│   ├── KillFeed.js                 # Who killed whom, at the top right
│   ├── Story.js                    # The goal of the main quest, and the last words of a boss
│   ├── PlayerColor.js              # The colour of a player, from its ID
│   ├── PlayerName.js               # Cuts a name for the kill feed and the zone map
│   ├── ZoneMap.js                  # Draws the zone map: walls, players and their names
│   ├── Sounds.js                   # Sounds made with the Web Audio API, mute
│   ├── Constants.js                # Game timing/rendering constants
│   ├── Prediction.js               # Shows the own hero's moves before the server answers
│   ├── Movement.js                 # Moves a circle among walls, as the server does
│   ├── Aim.js                      # Angle wrapping, when to send the aim
│   ├── WalkKeys.js                 # The walk keys for the server, from the held ones
│   ├── Gamepad.js                  # Turns an Xbox controller's state into held controls
│   ├── Sprites.js                  # Sprite sheets: frame names, loading, drawing, tinting
│   ├── RoomThemes.js               # The room themes and a plain colour for each
│   ├── BlockLayer.js               # Cached ground of the room, in its theme, and the walls' shadows
│   ├── Walls.js                    # Blocks as walls that stand up, see-through in front of something
│   ├── sprites/                    # Sprite sheets
│   │   ├── tiles.png               # Tiles of the walls, a row per room theme (generated)
│   │   ├── quest.png               # Hero, enemies, NPCs, weapons, bolt, fires, guard, stars and reticle (generated)
│   │   └── backdrop-<theme>.png    # Backdrop of each room theme (generated)
│   └── game_objects/
│       ├── registry.js             # RENDERERS: the class of each objectType
│       ├── GameObject.js           # Base class with state management
│       ├── ActorGameObject.js      # Heroes and enemies, health bars, HUD
│       ├── CheckpointGameObject.js # The fires of checkpoints
│       ├── PassageGameObject.js    # The passages to other zones
│       ├── GateGameObject.js       # The gates and their levers
│       ├── NpcGameObject.js        # Who stands on the map and talks
│       ├── BoltGameObject.js       # What archers, bows and spells shoot
│       ├── ItemGameObject.js       # A weapon on the ground
│       └── BlockGameObject.js      # Static walls
│
├── src/                            # React application
│   ├── index.js                    # React mount point
│   ├── index.css                   # The dark theme both pages share, with all colours of texts and surfaces
│   ├── App.js                      # Router (/, /game, /signed-in routes)
│   ├── App.css
│   ├── Api.js                      # Axios HTTP client
│   ├── login.js                    # Sign-in, access tokens and accounts
│   ├── play.js                     # Create and join, for the lobby and the way back
│   ├── worlds.js                   # The list of worlds in localStorage
│   ├── useMaps.js                  # The maps of the server, with the names of their fires
│   ├── useMaps.test.js
│   ├── useWayBack.js               # Brings the game page back into its world
│   ├── botNames.js                 # nextBotName(): the name of the next bot
│   ├── click.js                    # The click of a button that gives up the focus
│   ├── setupTests.js               # Runs before each file of React tests
│   ├── useWayBack.test.js          # Tests of the way back (task fe:test:react, not shipped)
│   ├── assets/                     # The pages' images: buttons, panels, the city behind the lobby (drawn by scripts/generate-art.js)
│   ├── components/
│   │   ├── GameControls.js         # The text on the controls
│   │   ├── SignInCard.js           # What the lobby shows without a login
│   │   ├── WorldList.js            # Continue and the list of worlds in the lobby
│   │   ├── BotsPanel.js            # The "Bots" section of the game page
│   │   ├── BotsPanel.test.js       # Tests of the "Bots" section, as above
│   │   ├── RoomSettingsDialog.js   # The window of settings on the game page: the sound switch and the room's name
│   │   ├── RoomSettingsDialog.css
│   │   ├── GameMenu.js             # The menu over the game
│   │   ├── GameMenu.css
│   │   ├── InventoryWindow.js      # The window with the weapons of the player's hero
│   │   ├── HeroWindow.js           # The window with the level, the attributes and the skill trees of the player's hero
│   │   ├── HeroWindows.css         # The style of the inventory, hero, talk and travel windows
│   │   ├── TalkWindow.js           # The window with what an NPC says, and the choices
│   │   ├── TalkWindow.test.js
│   │   ├── TalkWindow.css
│   │   ├── TravelWindow.js         # The window with the fires to which the player's hero can travel
│   │   ├── TravelWindow.test.js
│   │   ├── ZoneMapWindow.js        # The window with the map of the zone
│   │   ├── ZoneMapWindow.css
│   │   └── GameWrapper.js          # Canvas, overlay and game engine bridge
│   └── pages/
│       ├── LandingPage.js          # The lobby: title, menu, create and join forms
│       ├── LandingPage.css
│       ├── LandingPage.test.js     # Tests of its menu and forms, as above
│       ├── SignedInPage.js         # Where the login provider returns to
│       └── GamePage.js             # Game container, URL param extraction
│
├── tests/                          # Game engine unit tests (task fe:test:unit), not shipped
│   ├── fake-game.mjs               # The shared game with a player and a socket that records
│   ├── fake-browser.mjs            # Canvas, Web Audio and other browser stand-ins, clock
│   ├── png.mjs                     # Reads the sprites, and says how bright a colour is
│   ├── aim.test.mjs
│   ├── actor-frames.mjs            # Says which frame of a hero a test saw
│   ├── animation.test.mjs
│   ├── bot-names.test.mjs
│   ├── connection.test.mjs
│   ├── figures.test.mjs
│   ├── game-module.test.mjs
│   ├── game-object.test.mjs
│   ├── game-state-manager.test.mjs
│   ├── gamepad.test.mjs
│   ├── index-html.test.mjs
│   ├── input.test.mjs
│   ├── isometric.test.mjs
│   ├── kill-effects.test.mjs
│   ├── kill-feed.test.mjs
│   ├── movement.test.mjs
│   ├── prediction.test.mjs
│   ├── quest.test.mjs
│   ├── sounds.test.mjs
│   ├── sprites.test.mjs
│   ├── story.test.mjs
│   ├── view.test.mjs
│   └── zone-map.test.mjs
│
├── scripts/
│   ├── generate-config.js          # .env -> public/config.js generator
│   ├── generate-art.js             # Draws the pages' images in src/assets/, run by hand
│   ├── generate-room-art.js        # Draws tiles.png and the backdrops, run by hand
│   ├── generate-quest-art.js       # Draws quest.png, run by hand
│   ├── generate-actor-art.js       # Draws the sheets in sprites/actors/ and writes ActorFrames.js, run by hand
│   ├── clip-preview.js             # A page that shows each clip at its speed, for generate-actor-art.js
│   ├── poses.js                    # The joints of a hero, and its pose in each frame of each clip
│   ├── hero.js                     # The body of a hero and what it can hold or wear, as solid models on the joints
│   ├── figures.js                  # The enemies and NPCs as solid models, seen from each direction
│   ├── solids.js                   # Draws solid models
│   ├── room-tiles.js               # The tiles of each room theme, drawn by rules
│   └── pixel-art.js                # What the art scripts share
├── Dockerfile                      # Builds with Node, serves the build with nginx
├── nginx.conf                      # Serves the build: .js uncached, .png revalidated
├── craco.config.js                 # Path alias (@/ -> src/), and what Jest does not find by itself
├── jsconfig.json                   # The same alias for editors (@/* -> src/*)
└── package.json                    # Dependencies and scripts
```

The browser tests, which drive the lobby and games (fights, bots, the gamepad, items, skills)
against a `task compose` deployment, are in `test/e2e/` at the repository root (`task fe:test:e2e`), and those of the [login](login.md) in
`test/e2e/login/` (`task fe:test:e2e:login`).

## Core Architecture

### Hybrid Design

React handles static UI (lobby, forms, routing) while vanilla JS handles real-time game rendering.
On the game page the canvas fills the window, and React's texts, buttons and windows lie over it ([overlay and
menu](react-app.md#overlay-and-menu)). They connect via a global singleton:

```
┌─────────────────────────────────────────────────────────────────┐
│  React App (src/)                                               │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐      │
│  │ LandingPage  │───>│   GamePage   │───>│ GameWrapper  │      │
│  │ (lobby UI)   │    │ (container)  │    │ (canvas ref) │      │
│  └──────────────┘    └──────────────┘    └──────┬───────┘      │
│         │                                        │              │
│         v                                        v              │
│  ┌──────────────┐                    window.gameInstance        │
│  │   Api.js     │                    ┌──────────────────┐      │
│  │  (REST API)  │                    │ initGame(canvas) │      │
│  └──────────────┘                    └────────┬─────────┘      │
├────────────────────────────────────────────────┼────────────────┤
│  Game Engine (public/)                         │                │
│  ┌─────────────────────────────────────────────v───────────────┐│
│  │                     GameModule.js                           ││
│  │  - WebSocket connection to backend /ws                      ││
│  │  - Keyboard (WASD, Space, MEQI, Escape), mouse, Xbox pad    ││
│  │  - requestAnimationFrame render loop                        ││
│  └─────────────────────────────────────────────┬───────────────┘│
│  ┌─────────────────────────────────────────────v───────────────┐│
│  │                  GameStateManager.js                        ││
│  │  - Manages gameObjects (heroes, enemies, bolts, blocks)     ││
│  │  - Processes server state updates (full + partial)          ││
│  │  - Renders all objects to canvas each frame                 ││
│  └─────────────────────────────────────────────────────────────┘│
└─────────────────────────────────────────────────────────────────┘
         │                              │
         v                              v
    HTTP REST API                 WebSocket /ws
    (createGame, joinGame)        (e.g. GameState, Key, Click,
                                   ClientState; see protocol.md)
```

## Quick Reference

### Key Code Locations

| Area | File | Symbols |
|------|------|---------|
| Game singleton | [GameModule.js](../../../frontend/public/GameModule.js) | `Game` constructor, properties |
| WebSocket connect | [GameModule.js](../../../frontend/public/GameModule.js) | `connect()`: one connection per game, with reconnect |
| Message routing | [GameModule.js](../../../frontend/public/GameModule.js) | `handleMessage()` switch |
| State updates | [GameStateManager.js](../../../frontend/public/GameStateManager.js) | `handleGameStateUpdate()` |
| Canvas rendering | [GameStateManager.js](../../../frontend/public/GameStateManager.js) | `render()`, `renderWorld()`, `drawWorld()` |
| Effects of a guard | [DefenceEffects.js](../../../frontend/public/DefenceEffects.js) | `createDefenceAnimation` |
| Explosions | [ExplosionEffects.js](../../../frontend/public/ExplosionEffects.js) | `createExplosionAnimation` |
| Ring of ice, path of lightning | [NovaEffects.js](../../../frontend/public/NovaEffects.js), [ChainEffects.js](../../../frontend/public/ChainEffects.js) | `drawNova`, `createChainAnimation` |
| Kill effects | [KillEffects.js](../../../frontend/public/KillEffects.js) | `createBurstAnimation`, `Impact` |
| Kill feed | [KillFeed.js](../../../frontend/public/KillFeed.js) | `KillFeed` |
| Main quest | [Story.js](../../../frontend/public/Story.js) | `Story` |
| Sounds and mute | [Sounds.js](../../../frontend/public/Sounds.js) | `SOUNDS`, `OWN_ONLY_SOUNDS`, `SoundPlayer` |
| Sprite frames and drawing | [Sprites.js](../../../frontend/public/Sprites.js) | `SHEETS`, `FRAMES`, `sprites` |
| Pictures of a hero, by clip and layer | [Clips.js](../../../frontend/public/Clips.js), [Equipment.js](../../../frontend/public/Equipment.js) | `CLIPS`, `EQUIPMENT`, `HeroGameObject.pictureAt()` |
| Size of the view, scale of the overlay | [View.js](../../../frontend/public/View.js) | `viewOf()`, `overlayScaleOf()` |
| Projection of the ground to the screen, camera | [Camera.js](../../../frontend/public/Camera.js) | `project()`, `unproject()`, `Camera` |
| Ground | [BlockLayer.js](../../../frontend/public/BlockLayer.js) | `BlockLayer` |
| Walls | [Walls.js](../../../frontend/public/Walls.js) | `Walls`, `WallCell` |
| Walk keys for the server | [WalkKeys.js](../../../frontend/public/WalkKeys.js) | `turnWalkKeys()` |
| Place and pose of the own hero | [Prediction.js](../../../frontend/public/Prediction.js) | `Prediction`, `HeroGameObject.interpPosition()` |
| Drawn position of all others: snap to the server's, then extrapolate | [GameObject.js](../../../frontend/public/game_objects/GameObject.js) | `interpPosition()` |
| Drawn direction: the own aim for the current player, else the server's | [GameObject.js](../../../frontend/public/game_objects/GameObject.js) | `interpDirection()` |
| Frames of an attack, a roll and a walk: how far each clip is | [Animation.js](../../../frontend/public/Animation.js) | `Animation`, `ActorGameObject.animate()` |
| Aim send decision | [Aim.js](../../../frontend/public/Aim.js) | `shouldSendAim()` |
| React-game bridge | [GameWrapper.js](../../../frontend/src/components/GameWrapper.js) | `GameWrapper`, the `useEffect` that calls `initGame()` |
| Create game form | [LandingPage.js](../../../frontend/src/pages/LandingPage.js) | `handleCreateGame()` |
| Join game form | [LandingPage.js](../../../frontend/src/pages/LandingPage.js) | `handleJoinGame()` |
| Continue and Play | [WorldList.js](../../../frontend/src/components/WorldList.js) | `handlePlay()` |
| URL param extraction | [GamePage.js](../../../frontend/src/pages/GamePage.js) | `GamePage`, query params parsing |

### Extension Points

| To add... | Modify |
|-----------|--------|
| New game object type | Create class in `public/game_objects/`, and add it with its `objectType` to `RENDERERS` (public/game_objects/registry.js) |
| New WebSocket message | Add a case to the `switch` in `handleMessage()` (GameModule.js), add handler method |
| New REST endpoint | Add function to src/Api.js |
| New page/route | Add component to src/pages/, add a `Route` in `App` (App.js) |
| Game constants | Update public/Constants.js |
| New animation type | Add method to AnimationsManager.js |
| New sound | Add its layers to `SOUNDS` (Sounds.js), and play it by that name: from `changeSounds()` for a change of an object's state, or with `playSoundOf()` if a player causes it. Add it to `OWN_ONLY_SOUNDS` if only the player who causes it should hear it |
| Sprite art | Change the drawing in scripts/generate-quest-art.js, or the model of an enemy or NPC in scripts/figures.js, not `quest.png`, and run `node scripts/generate-quest-art.js` from `frontend/`. No pixel may be partly transparent, and things face right. At least a quarter of the opaque pixels of a frame are 130 bright or more, or it would not stand out from the ground (see [Brightness](rendering.md#sprites-spritesjs)) |
| A pose, clip or layer of a hero | Change scripts/poses.js or scripts/hero.js, and run `node scripts/generate-actor-art.js` from `frontend/` (see [Figures](figures.md)). After a change of the shapes of a weapon run `node scripts/generate-quest-art.js` too, which draws it on the ground |
| Something a hero wears | See [Add something worn](figures.md#add-something-worn) |
| Room art | Change a theme's tiles in scripts/room-tiles.js or its backdrop in scripts/generate-room-art.js, not the PNG files, and run `node scripts/generate-room-art.js` from `frontend/`. No colour of the ground may be brighter than 90, for the same reason |
| New room theme | Add it at the end of `ROOM_THEMES` (public/RoomThemes.js), its tiles to `TILE_ART` (scripts/room-tiles.js) and a function that draws its backdrop to `BACKDROPS` (scripts/generate-room-art.js), run that script, and name the theme in a map's JSON file (see [backend/maps.md](../backend/maps.md#maps)) |
| Picture of the lobby | Change `drawLandingScene()` in scripts/generate-art.js, not `city.png`, and run `node scripts/generate-art.js` from `frontend/`. test/e2e/landing.spec.js checks that it covers the window and that the title can be read on it |
| Colour of a text or surface of the pages | Add it to the custom properties in src/index.css, and that of a frame to scripts/generate-art.js too. test/e2e/theme.spec.js checks that the texts have a contrast of 4.5:1 or more, and test/e2e/login/ those that only a deployment with login shows |
| New weapon | See [Add a weapon](figures.md#add-a-weapon). See [backend/items.md](../backend/items.md#weapons-and-attack-sets) for the server |
| New sprite frame | Draw it in a free area of `quest.png` in scripts/generate-quest-art.js (or enlarge the sheet), name its rectangle in `FRAMES` (Sprites.js), and draw it with `sprites.draw()`. `task fe:test:unit` checks that it fits the sheet and is used |
