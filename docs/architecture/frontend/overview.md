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
│   ├── config.js                   # Generated from .env (backend URLs, DEV_MODE)
│   ├── DevMode.js                  # Reads DEV_MODE from config.js
│   ├── GameModule.js               # WebSocket, input handling, animation loop
│   ├── GameStateManager.js         # Object lifecycle, canvas rendering
│   ├── Camera.js                   # Which part of a large world the canvas shows
│   ├── Games.js                    # What differs between the games in the client's input
│   ├── Weapons.js                  # The look, name and numbers of each weapon of the quest
│   ├── Inventory.js                # What a hero holds, and the item in its reach
│   ├── AnimationsManager.js        # Short-lived visual effects
│   ├── KillEffects.js              # A kill's particles, shake and hit-pause, reduced motion
│   ├── KillFeed.js                 # Who killed whom, at the top right
│   ├── KillCalls.js                # Which kills the kill feed calls out: revenge, double kill
│   ├── PlayerName.js               # Cuts a name for the kill feed
│   ├── Sounds.js                   # Sounds made with the Web Audio API, mute
│   ├── Constants.js                # Game timing/rendering constants
│   ├── Aim.js                      # Angle wrapping, when to send the aim
│   ├── Gamepad.js                  # Turns an Xbox controller's state into held controls
│   ├── Sprites.js                  # Sprite sheets: frame names, loading, drawing, tinting
│   ├── PlayerPose.js               # What a player's sprite shows, from its state
│   ├── RoomThemes.js               # The room themes and a plain colour for each
│   ├── BlockLayer.js               # Cached backdrop and tiled blocks, in the room's theme
│   ├── MapPreview.js               # Draws a whole map from its layout, for the lobby (window.drawMapPreview)
│   ├── sprites/                    # Sprite sheets
│   │   ├── player.png              # Legs, head and torso, tinted hood and tunic
│   │   ├── archery.png             # Bow, arrow, arrow icon, marker, reticle
│   │   ├── tiles.png               # Tiles and decorations, a row per room theme (generated)
│   │   ├── quest.png               # Hero, enemies, weapons, bolt and fires of the quest (generated)
│   │   ├── cues.png                # Shot and catch cues: glint, break puff, ready pip, catch corners (generated)
│   │   └── backdrop-<theme>.png    # Backdrop of each room theme (generated)
│   └── game_objects/
│       ├── registry.js             # RENDERERS: the class of each objectType
│       ├── GameObject.js           # Base class with state management
│       ├── PlayerGameObject.js     # Player rendering, cues, dash trail
│       ├── ArrowGameObject.js      # Collectable arrows
│       ├── ActorGameObject.js      # Heroes and enemies of the quest, health bars, HUD
│       ├── CheckpointGameObject.js # The fires of the quest
│       ├── BoltGameObject.js       # What archers and heroes with a bow shoot
│       ├── ItemGameObject.js       # A weapon of the quest on the ground
│       └── BlockGameObject.js      # Static platforms
│
├── src/                            # React application
│   ├── index.js                    # React mount point
│   ├── index.css                   # The castle theme both pages share
│   ├── App.js                      # Router (/, /game routes)
│   ├── App.css
│   ├── Api.js                      # Axios HTTP client
│   ├── botNames.js                 # nextBotName(): the name of the next bot
│   ├── assets/                     # The pages' images: buttons, panels, banner, backdrops (drawn by scripts/generate-art.js)
│   ├── components/
│   │   ├── MapPreview.js           # The lobby's picture of the chosen map, drawn by public/MapPreview.js
│   │   ├── GameControls.js         # The text on the controls of each game
│   │   ├── BotsPanel.js            # The "Bots" section of the game page
│   │   ├── RoomSettingsDialog.js   # The window of settings on the game page, with the room's name
│   │   ├── RoomSettingsDialog.css
│   │   ├── InventoryWindow.js      # The window with the weapons of the player's hero
│   │   ├── InventoryWindow.css
│   │   └── GameWrapper.js          # Canvas element + game engine bridge
│   └── pages/
│       ├── LandingPage.js          # Create/join game lobby
│       ├── LandingPage.css
│       └── GamePage.js             # Game container, URL param extraction
│
├── tests/                          # Game engine unit tests (task fe:test:unit), not shipped
│   ├── fake-game.mjs               # The shared game with a player and a socket that records
│   ├── fake-browser.mjs            # Canvas, Web Audio and other browser stand-ins, clock
│   ├── aim.test.mjs
│   ├── bot-names.test.mjs
│   ├── catch.test.mjs
│   ├── connection.test.mjs
│   ├── death-animation.test.mjs
│   ├── game-module.test.mjs
│   ├── game-object.test.mjs
│   ├── game-state-manager.test.mjs
│   ├── gamepad.test.mjs
│   ├── index-html.test.mjs
│   ├── input.test.mjs
│   ├── kill-effects.test.mjs
│   ├── kill-feed.test.mjs
│   ├── map-preview.test.mjs
│   ├── player-game-object.test.mjs
│   ├── quest.test.mjs
│   ├── sounds.test.mjs
│   └── sprites.test.mjs
│
├── scripts/
│   ├── generate-config.js          # .env -> public/config.js generator
│   ├── generate-art.js             # Draws the pages' images in src/assets/ and cues.png, run by hand
│   ├── generate-room-art.js        # Draws tiles.png and the backdrops, run by hand
│   ├── generate-quest-art.js       # Draws quest.png, run by hand
│   ├── room-tiles.js               # The tiles of each room theme, as text
│   └── pixel-art.js                # What the art scripts share
├── Dockerfile                      # Builds with Node, serves the build with nginx
├── nginx.conf                      # Serves the build: .js uncached, .png revalidated
├── craco.config.js                 # Path alias configuration (@/ -> src/)
├── jsconfig.json                   # The same alias for editors (@/* -> src/*)
└── package.json                    # Dependencies and scripts
```

The browser tests, which drive the lobby and games (fights, bots, the gamepad, items)
against a `task compose` deployment, are in `test/e2e/` at the repository root (`task fe:test:e2e`).

## Core Architecture

### Hybrid Design

React handles static UI (lobby, forms, routing) while vanilla JS handles real-time game rendering.
They connect via a global singleton:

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
│  │  - Keyboard (WASD, Space, M, E, Q, I), mouse, Xbox pad      ││
│  │  - requestAnimationFrame render loop                        ││
│  └─────────────────────────────────────────────┬───────────────┘│
│  ┌─────────────────────────────────────────────v───────────────┐│
│  │                  GameStateManager.js                        ││
│  │  - Manages gameObjects (players, arrows, blocks)            ││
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
| Kill effects | [KillEffects.js](../../../frontend/public/KillEffects.js) | `createBurstAnimation`, `Impact` |
| Kill feed | [KillFeed.js](../../../frontend/public/KillFeed.js) | `KillFeed` |
| Kill feed calls | [KillCalls.js](../../../frontend/public/KillCalls.js) | `REVENGE`, `DOUBLE_KILL`, `KillCalls` |
| Sounds and mute | [Sounds.js](../../../frontend/public/Sounds.js) | `SOUNDS`, `OWN_ONLY_SOUNDS`, `SoundPlayer` |
| Sprite frames and drawing | [Sprites.js](../../../frontend/public/Sprites.js) | `SHOT_CUES`, `CATCH_CUES`, `FRAMES`, `sprites` |
| Player pose rule | [PlayerPose.js](../../../frontend/public/PlayerPose.js) | `nextPose()` |
| Backdrop and blocks | [BlockLayer.js](../../../frontend/public/BlockLayer.js) | `BlockLayer` |
| Drawn position: snap to the server's, then extrapolate | [GameObject.js](../../../frontend/public/game_objects/GameObject.js) | `interpPosition()` |
| Drawn direction: the own aim for the current player, else the server's | [GameObject.js](../../../frontend/public/game_objects/GameObject.js) | `interpDirection()` |
| Aim send decision | [Aim.js](../../../frontend/public/Aim.js) | `shouldSendAim()` |
| React-game bridge | [GameWrapper.js](../../../frontend/src/components/GameWrapper.js) | `GameWrapper`, the `useEffect` that calls `initGame()` |
| Create game form | [LandingPage.js](../../../frontend/src/pages/LandingPage.js) | `handleCreateGame()` |
| Join game form | [LandingPage.js](../../../frontend/src/pages/LandingPage.js) | `handleJoinGame()` |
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
| New sound | Add its layers to `SOUNDS` (Sounds.js), and play it by that name: from `changeSounds()` for a change of an object's state, or with `playSoundOf()` if a player causes it, or `playSound()` for one the client times itself. Add it to `OWN_ONLY_SOUNDS` if only the player who causes it should hear it |
| Sprite art | Edit `player.png` or `archery.png` in `public/sprites/` with a pixel-art tool. Keep one image pixel per art pixel, with no partly transparent pixels, and draw things facing right |
| Room art | Change a theme's tiles in scripts/room-tiles.js or its backdrop in scripts/generate-room-art.js, not the PNG files, and run `node scripts/generate-room-art.js` from `frontend/` |
| New room theme | Add it at the end of `ROOM_THEMES` (public/RoomThemes.js), its tiles to `TILE_ART` (scripts/room-tiles.js) and a function that draws its backdrop to `BACKDROPS` (scripts/generate-room-art.js), run that script, and name the theme in a map's JSON file (see [backend/maps.md](../backend/maps.md#maps)) |
| New weapon of the quest | Add it to `WEAPONS` (public/Weapons.js), draw it in scripts/generate-quest-art.js and name its frames in `FRAMES`. See [backend/items.md](../backend/items.md#weapons-and-attack-sets) for the server |
| New sprite frame | Draw it in a free area of `player.png` or `archery.png` (or enlarge the sheet), name its rectangle in `FRAMES` (Sprites.js), and draw it with `sprites.draw()`. `task fe:test:unit` checks that it fits the sheet |
