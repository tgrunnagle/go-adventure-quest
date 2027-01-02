import GameStateManager from './GameStateManager.js';
import { Constants } from './Constants.js';
import { shouldSendAim, wrapAngle } from './Aim.js';
import { unprojectAngle } from './Camera.js';
import { findPad, readPad } from './Gamepad.js';
import { itemInReach, weaponsOf } from './Inventory.js';
import { hasManaFor, heroSheet, manaCostOf, SLOT_COUNT, slotsOf, worksWith } from './Progression.js';
import { sprites } from './Sprites.js';
import { npcInReach, readTalk } from './Talk.js';
import { readTravel } from './Travel.js';
import { overlayScaleOf, viewOf } from './View.js';
import { DEFAULT_WEAPON } from './Weapons.js';
import { isWalkKey, turnWalkKeys } from './WalkKeys.js';
import { drawZoneMap, marksOf, unmarkedOf, zoneMapScale, zoneMapSize } from './ZoneMap.js';

const defaultOptions = () => {
  return {
    serverUrl: (window.APP_CONFIG?.BACKEND_WS_URL || 'ws://localhost:4000') + '/ws',
    onConnectionChange: null,
    onGameInfoChange: null,
    onGameMasterChange: null,
    onSpectatorChange: null,
    onSettingsChange: null,
    onInventoryChange: null,
    onHeroSheetChange: null,
    onTalkChange: null,
    onTravelChange: null,
    // Called with the window that is open, MENU, INVENTORY, HERO or TRAVEL, or null without any
    onOpenWindowChange: null,
    onUnmarkedChange: null,
    onZoneMapOpenChange: null,
    onError: null,
    // Called with the reason when the server refuses the rejoin because it does not have the room or the player
    // any more. Without it the page gets the reason as an error
    onGone: null,
    // Called with the reason when only a new sign-in can get the connection back
    onLoginEnded: null,
  };
}

// How long after a connection dropped the client tries to get it back
const RECONNECT_DELAY_MS = 2000;

// The waits before it tries again while the login cannot be checked or renewed. The last one repeats
const LOGIN_RETRY_DELAYS_MS = [2000, 4000, 8000, 16000, 30000];

// How long a game that is left waits for the server's answer to its ExitGame
const EXIT_TIMEOUT_MS = 2000;

// The server's reasons for a refused rejoin that say that the room or the player is gone (handleRejoinGame() in
// backend/pkg/engine/server/message_handlers.go)
const GONE_REASONS = ['Room not found', 'Player not found in room'];

// What can hold a key down. The server holds one state per key, whichever device it is from
const KEYBOARD = 'keyboard';
const PAD = 'pad';
const MOUSE = 'mouse';

// The windows of the page that the game opens and closes, of which one is open at most
const MENU = 'menu';
const INVENTORY = 'inventory';
const HERO = 'hero';
const TRAVEL = 'travel';

// The name of the walking key of a keyboard event, or null if it is another key
const walkKey = (e) => {
  const key = e.key.toUpperCase();
  return isWalkKey(key) ? key : null;
}

// Whether a key press goes to a field that takes text, where it is typed rather than played
const isTextField = (target) => Boolean(target?.closest?.('input, textarea'));

// Whether a key press is a letter or a digit that acts once: not a shortcut such as Cmd+M, nor its repeats, nor a
// key for a field, whose list it can search
const isKeyPress = (e, key) => e.key.toUpperCase() === key && !e.repeat && !e.ctrlKey && !e.metaKey && !e.altKey
  && !e.target?.closest?.('input, select, textarea');

// The button of the mouse that raises the guard
const RIGHT_BUTTON = 2;

class Game {
  constructor(options = {}) {
    this.gameInitialized = false;

    // Options and callbacks
    this.options = {
      ...defaultOptions(),
      ...options
    };

    // Canvas and rendering
    this.canvas = null;
    this.ctx = null;
    // The canvas too, but kept by cleanupGame(), so that Escape opens the menu while the page is there without a game
    this.pageCanvas = null;
    // The view: the size of the canvas in game pixels, which shows a part of the world. CSS decides how large the
    // canvas is shown, and updateCanvasScale() fits the view to that
    this.canvasSizeX = 0;
    this.canvasSizeY = 0;
    // How much of the world the server sends, as [x, y] in game pixels. The view is no larger
    this.sentSize = [0, 0];

    // Game state
    this.playerInfo = null;
    this.roomInfo = null;
    // Who may manage the room's bots, as { id, name, isYou }, or null when the room has none
    this.gameMaster = null;
    // Whether this person spectates, from the newest full update, or null before the first one
    this.isSpectator = null;
    // The room's settings from the newest full update, or null without any, as in a training room
    this.settings = null;
    // What the player's hero has to fight with, as { weapons, canAct } (see weaponsOf in Inventory.js), or
    // null without a hero
    this.inventory = null;
    // Its level, its attributes and its skills (see heroSheet in Progression.js), or null without a hero
    this.heroSheet = null;
    // The line that an NPC says to it and the choices, as { name, text, choices, got, selected } (see readTalk in Talk.js),
    // or null without a conversation. selected is the place of the choice that the controller is at, or null before it is used
    this.talk = null;
    // The state key talk from which that is, and whether the player has left the conversation, of which the server may
    // not know yet
    this.talkState = '';
    this.isTalkLeft = false;
    // The travels that the hero can begin, as { here, fires, isHunted } (see readTravel in Travel.js), or null away from a fire
    this.travel = null;
    // MENU, INVENTORY, HERO, TRAVEL or null. The zone map is apart from them
    this.openWindow = null;
    // The weapon that the player last asked for, as { id, atMs }: the server equips it after an attack, a roll
    // or a stagger
    this.wantedWeapon = null;
    // The newest Party message, or null before the first one, as always in a training room, which has no zone map
    this.party = null;
    // Who is in the party without a mark on the zone map (see unmarkedOf in ZoneMap.js), or null without a party. And
    // whether the window of the map is open, and its canvas while the page shows it
    this.unmarked = null;
    this.zoneMapOpen = false;
    this.zoneMapCanvas = null;
    // The held keys, in the order they were pressed: key -> Set of the devices that hold it
    this.keysPressed = new Map();
    // The walk keys that the server holds for those (see turnWalkKeys())
    this.walkKeys = [];
    // The devices that hold the guard, MOUSE and PAD. And whether to press it again after a lost connection: not if
    // a blow has broken it since the press
    this.guardDevices = new Set();
    this.isGuardToRepeat = false;
    // Whether the hero has gone into another zone, whose first full update has not come yet
    this.awaitsNewZone = false;
    // Whether the last press of the guard found no connection, so that the server does not know of it
    this.isGuardPressMissed = false;
    // Whether the right mouse button was last pressed on the canvas: the menu of the browser stays closed then,
    // also if it is let go somewhere else
    this.isContextMenuBlocked = false;
    // What the controller did in the last frame (see readPad in Gamepad.js), null while it is not read
    this.padState = null;
    this.lastAimSentMs = null;
    this.lastSentAim = null;
    // Last mouse position in the window as {clientX, clientY}, null until the
    // mouse moves. Converted to game coordinates each frame, since the canvas
    // can be resized or moved under a still mouse.
    this.mousePosition = null;
    this.gameStateManager = new GameStateManager();
    // The sim time of the newest update of the room, as { ms, seq, cameAtMs }, or null before the first one
    this.simTime = null;

    // Animation
    this.animationFrame = null;
    this.isRunning = false;

    // WebSocket
    this.wsConnected = false;
    this.socket = null;
    this.reconnectTimeout = null;
    // Settles once the server has answered every ExitGame so far, or the time for that is over
    this.leaving = Promise.resolve();

    // Bind methods
    this.initGame = this.initGame.bind(this);
    this.cleanupGame = this.cleanupGame.bind(this);
    this.connect = this.connect.bind(this);
    this.exitGame = this.exitGame.bind(this);
    this.sendMessage = this.sendMessage.bind(this);
    this.handleMessage = this.handleMessage.bind(this);
    this.handleRejoinGameResponse = this.handleRejoinGameResponse.bind(this);
    this.handleGameStateUpdate = this.handleGameStateUpdate.bind(this);
    this.handleExitGameResponse = this.handleExitGameResponse.bind(this);
    this.handleErrorMessage = this.handleErrorMessage.bind(this);
    this.rejoinGame = this.rejoinGame.bind(this);
    this.handleKeyDown = this.handleKeyDown.bind(this);
    this.handleKeyUp = this.handleKeyUp.bind(this);
    this.handleBlur = this.handleBlur.bind(this);
    this.handleCanvasMouseMove = this.handleCanvasMouseMove.bind(this);
    this.handleCanvasMouseDown = this.handleCanvasMouseDown.bind(this);
    this.handleMouseUp = this.handleMouseUp.bind(this);
    this.handleContextMenu = this.handleContextMenu.bind(this);
    this.animate = this.animate.bind(this);
    this.unlockSounds = this.unlockSounds.bind(this);
    this.handleEscape = this.handleEscape.bind(this);

    // Browsers allow sound from the first click or key on the page, in the lobby
    // too. Never removed: a browser can suspend the sound again.
    document.addEventListener('mousedown', this.unlockSounds);
    window.addEventListener('keydown', this.unlockSounds);
  }

  // Initialize the game with a canvas element and connect to its room. For the game
  // that is already open, only the canvas and the callbacks change.
  initGame(
    canvasElement,
    roomId,
    playerId,
    playerToken,
    canvasSizeX,
    canvasSizeY,
    callbacks = {}
  ) {
    // The browser's Back button leaves a game without exiting it
    if (this.gameInitialized && !this.isOpenGame(playerId)) this.exitGame();

    // Update canvas reference
    this.canvas = canvasElement;
    this.pageCanvas = canvasElement;
    // The menu has Exit Game, so it opens as long as the page is there, also while that has no game and looks for its
    // way back into the world. Never removed
    window.addEventListener('keydown', this.handleEscape);
    this.ctx = this.canvas.getContext('2d');

    // Set up canvas
    this.sentSize = [canvasSizeX, canvasSizeY];
    this.setView(canvasSizeX, canvasSizeY);

    // Prevent context menu on right click
    this.canvas.addEventListener('contextmenu', e => e.preventDefault());

    // Update callbacks
    if (callbacks.onConnectionChange) {
      this.options.onConnectionChange = callbacks.onConnectionChange;
      this.options.onConnectionChange(this.wsConnected);
    }
    if (callbacks.onGameInfoChange) {
      this.options.onGameInfoChange = callbacks.onGameInfoChange;
      // The address of the page may have a room that the player has left since
      if (this.gameInitialized && 'roomName' in this.roomInfo) this.notifyGameInfo();
    }
    if (callbacks.onGameMasterChange) {
      this.options.onGameMasterChange = callbacks.onGameMasterChange;
      this.options.onGameMasterChange(this.gameMaster);
    }
    if (callbacks.onSpectatorChange) {
      this.options.onSpectatorChange = callbacks.onSpectatorChange;
      this.options.onSpectatorChange(this.isSpectator);
    }
    if (callbacks.onSettingsChange) {
      this.options.onSettingsChange = callbacks.onSettingsChange;
      this.options.onSettingsChange(this.settings);
    }
    if (callbacks.onInventoryChange) {
      this.options.onInventoryChange = callbacks.onInventoryChange;
      this.options.onInventoryChange(this.inventory);
    }
    if (callbacks.onHeroSheetChange) {
      this.options.onHeroSheetChange = callbacks.onHeroSheetChange;
      this.options.onHeroSheetChange(this.heroSheet);
    }
    if (callbacks.onTalkChange) {
      this.options.onTalkChange = callbacks.onTalkChange;
      this.options.onTalkChange(this.talk);
    }
    if (callbacks.onTravelChange) {
      this.options.onTravelChange = callbacks.onTravelChange;
      this.options.onTravelChange(this.travel);
    }
    if (callbacks.onOpenWindowChange) {
      this.options.onOpenWindowChange = callbacks.onOpenWindowChange;
      this.options.onOpenWindowChange(this.openWindow);
    }
    if (callbacks.onUnmarkedChange) {
      this.options.onUnmarkedChange = callbacks.onUnmarkedChange;
      this.options.onUnmarkedChange(this.unmarked);
    }
    if (callbacks.onZoneMapOpenChange) {
      this.options.onZoneMapOpenChange = callbacks.onZoneMapOpenChange;
      this.options.onZoneMapOpenChange(this.zoneMapOpen);
    }
    if (callbacks.onError) this.options.onError = callbacks.onError;
    if (callbacks.onGone) this.options.onGone = callbacks.onGone;
    if (callbacks.onLoginEnded) this.options.onLoginEnded = callbacks.onLoginEnded;

    // Start animation loop if not already running
    if (!this.isRunning) {
      this.isRunning = true;
      this.animationFrame = requestAnimationFrame(this.animate);
    }

    if (this.gameInitialized) return this;

    this.gameInitialized = true;
    console.log("Initializing Game...");
    // Until the server says more
    this.gameStateManager.setWorldSize(canvasSizeX, canvasSizeY);
    sprites.load();

    // Set up keyboard controls
    window.addEventListener('keydown', this.handleKeyDown);
    window.addEventListener('keyup', this.handleKeyUp);
    window.addEventListener('blur', this.handleBlur);
    document.addEventListener('mousemove', this.handleCanvasMouseMove);
    document.addEventListener('mousedown', this.handleCanvasMouseDown);
    document.addEventListener('mouseup', this.handleMouseUp);
    document.addEventListener('contextmenu', this.handleContextMenu);

    this.playerInfo = { playerId, playerToken };
    this.roomInfo = { roomId };
    this.loginRetries = 0;
    this.connect();

    return this; // For chaining
  }

  // Not a game that has given up on its connection, as after a refused rejoin. Its room does not matter, as the
  // player goes from one to another
  isOpenGame(playerId) {
    return Boolean(this.socket || this.reconnectTimeout) && this.playerInfo?.playerId === playerId;
  }

  // Clean up resources
  cleanupGame() {
    console.log("Cleaning up Game...")
    this.gameInitialized = false;
    this.closeConnection();

    // Remove event listeners
    window.removeEventListener('keydown', this.handleKeyDown);
    window.removeEventListener('keyup', this.handleKeyUp);
    window.removeEventListener('blur', this.handleBlur);
    document.removeEventListener('mousemove', this.handleCanvasMouseMove);
    document.removeEventListener('mousedown', this.handleCanvasMouseDown);
    document.removeEventListener('mouseup', this.handleMouseUp);
    document.removeEventListener('contextmenu', this.handleContextMenu);

    // Reset canvas
    if (this.canvas) this.canvas.style.cursor = '';
    this.canvas = null;
    this.ctx = null;

    // Reset game state
    this.playerInfo = null;
    this.roomInfo = null;
    this.setGameMaster(null);
    this.setIsSpectator(null);
    this.setSettings(null);
    this.setInventory(null);
    this.setHeroSheet(null);
    this.setTalk(null);
    this.isTalkLeft = false;
    this.setTravel(null);
    this.setParty(null);
    this.keysPressed.clear();
    this.walkKeys = [];
    this.guardDevices.clear();
    this.isGuardToRepeat = false;
    this.isGuardPressMissed = false;
    this.awaitsNewZone = false;
    this.isContextMenuBlocked = false;
    this.padState = null;
    this.mousePosition = null;
    this.lastSentAim = null;
    this.simTime = null;
    this.gameStateManager.reset();

    // Reset animation. The next game can start before the requested frame, and requests its own.
    this.isRunning = false;
    cancelAnimationFrame(this.animationFrame);
    this.animationFrame = null;

    // Options. The menu goes on without a game, and the page closes it once it is gone
    const { onOpenWindowChange } = this.options;
    this.options = { ...defaultOptions(), onOpenWindowChange };

    return this; // For chaining
  }

  // WebSocket connection management
  // Opens the connection of the game, whose URL names the room. Its events count only
  // while it is the current one, since a closed connection can still deliver some.
  connect() {
    if (this.socket) {
      return;
    }

    const ws = this.openSocket(this.roomInfo.roomId);
    this.socket = ws;
    const whileCurrent = (handler) => (event) => {
      if (this.socket === ws) handler(event);
    };

    ws.onopen = whileCurrent(() => {
      console.log('WebSocket Connected');
      this.wsConnected = true;
      if (this.options.onConnectionChange) {
        this.options.onConnectionChange(true);
      }
      this.isLoginRenewed = false;
      this.rejoinGame();
    });

    ws.onclose = whileCurrent((event) => {
      console.log(`WebSocket Disconnected: Code ${event.code}, Reason: ${event.reason}`);
      this.socket = null;
      this.wsConnected = false;
      this.gameStateManager.prediction.stop();

      // Notify connection change
      if (this.options.onConnectionChange) {
        this.options.onConnectionChange(false);
      }

      // Only try to reconnect if this wasn't an intentional close or browser navigation
      // 1000: Normal closure, 1001: Going away (page navigation/refresh)
      if (event.code !== 1000 && event.code !== 1001) {
        this.reconnectAfter(RECONNECT_DELAY_MS);
      }
    });

    ws.onerror = whileCurrent((error) => {
      console.error('WebSocket Error:', error);
      if (this.options.onError) {
        this.options.onError('Connection error');
      }
    });

    ws.onmessage = whileCurrent(this.handleMessage);
  }

  reconnectAfter(delayMs) {
    console.log('Scheduling reconnect attempt...');
    this.reconnectTimeout = setTimeout(() => {
      this.reconnectTimeout = null;
      this.connect();
    }, delayMs);
  }

  openSocket(roomId) {
    return new WebSocket(`${this.options.serverUrl}?roomId=${encodeURIComponent(roomId)}`);
  }

  // Closes the connection normally, if there is one, and ends the attempts to get it back
  closeConnection() {
    clearTimeout(this.reconnectTimeout);
    this.reconnectTimeout = null;
    this.wsConnected = false;
    const ws = this.socket;
    this.socket = null;
    ws?.close(1000);
  }

  // Leaves the open game, if there is one. The returned promise settles once the server has taken the player out of
  // its room, so that its name can join again, but after EXIT_TIMEOUT_MS at the latest
  exitGame() {
    if (this.socket && this.playerInfo && this.roomInfo) {
      this.leaveOn(this.socket, this.rejoinPayload());
      // It is not the connection of the game any more, and stays open for the answer
      this.socket = null;
    }
    this.cleanupGame();
    return this.leaving;
  }

  // Takes a player out of its room that has joined, but whose game was never opened. Returns what exitGame() does
  leavePlayer({ roomId, playerId, playerToken }) {
    this.leaveOn(this.openSocket(roomId), { roomId, playerId, playerToken });
    return this.leaving;
  }

  // Sends ExitGame for a player on a connection, waits for the answer and closes the connection. On one that is
  // not open yet the player has to rejoin first
  leaveOn(ws, player) {
    const left = new Promise((resolve) => {
      const done = () => {
        clearTimeout(timeout);
        ws.onopen = ws.onmessage = ws.onerror = ws.onclose = null;
        ws.close(1000);
        resolve();
      };
      const timeout = setTimeout(done, EXIT_TIMEOUT_MS);
      const send = (type, payload) => ws.send(JSON.stringify({ type, payload }));
      const rejoinAndExit = (payload) => {
        if (ws.readyState !== WebSocket.OPEN) return;
        send('RejoinGame', payload);
        send('ExitGame', {});
      };

      ws.onerror = null;
      ws.onclose = done;
      ws.onmessage = ({ data }) => {
        const { type, payload } = JSON.parse(data);
        const isRefused = type === 'RejoinGameResponse' && !payload.success;
        if (type === 'ExitGameResponse' || type === 'ErrorMessage' || isRefused) done();
      };
      if (ws.readyState === WebSocket.OPEN) {
        send('ExitGame', {});
      } else {
        ws.onopen = () => {
          if (!window.gameLogin) rejoinAndExit(player);
          else window.gameLogin.freshToken().then(accessToken => rejoinAndExit({ ...player, accessToken }), done);
        };
      }
    });
    this.leaving = Promise.all([this.leaving, left]);
  }

  // Send a message to the server
  sendMessage(type, payload) {
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN) {
      console.error('Cannot send message, socket not connected', this.socket, this.socket?.readyState);
      return false;
    }

    const message = {
      type,
      payload
    };

    try {
      this.socket.send(JSON.stringify(message));
      return true;
    } catch (error) {
      console.error('Error sending message:', error);
      return false;
    }
  }

  // Sends an input of the player with its seen time, seenMs: the sim time that the page shows now. The server
  // counts a roll or a guard from then
  sendInput(type, payload) {
    const seenMs = this.seenMs();
    return this.sendMessage(type, seenMs === null ? payload : { ...payload, seenMs });
  }

  // The sim time that the page shows now, or null before the first update
  seenMs() {
    return this.simTime && this.simTime.ms + Math.round(performance.now() - this.simTime.cameAtMs);
  }

  // Sends an input that moves the hero, with its number n if the page predicts what it does. move is what that is
  // (see note() in Prediction.js)
  sendMove(type, payload, move) {
    const { prediction } = this.gameStateManager;
    const n = prediction.nextNumber();
    if (n === null) return this.sendInput(type, payload);
    const isSent = this.sendInput(type, { ...payload, n });
    if (isSent) prediction.note({ ...move, n, atMs: performance.now(), seenMs: this.seenMs() });
    return isSent;
  }

  sendKey(key, isDown) {
    const move = isWalkKey(key) ? { type: 'key', key, isDown } : { type: isDown ? 'attack' : null };
    return this.sendMove('Key', { key, isDown }, move);
  }

  sendGuard(isDown, extra = {}) {
    return this.sendMove('Action', { type: 'guard', isDown, ...extra }, { type: 'guard', isDown });
  }

  // Handle incoming WebSocket messages
  handleMessage(event) {
    try {
      const message = JSON.parse(event.data);
      switch (message.type) {
        case 'RejoinGameResponse':
          this.handleRejoinGameResponse(message.payload);
          break;
        case 'GameState':
          this.handleGameStateUpdate(message.payload);
          break;
        case 'Party':
          this.handleParty(message.payload);
          break;
        case 'ExitGameResponse':
          this.handleExitGameResponse(message.payload);
          break;
        case 'ErrorMessage':
          this.handleErrorMessage(message.payload);
          break;
        default:
          console.log('Unhandled message type:', message.type);
      }
    } catch (error) {
      console.error('Error parsing message:', error);
    }
  }

  // The answer to a RejoinGame. The server also sends one unasked when the hero has gone into another zone of its
  // world, which is another room. An old server names neither the room nor its zone
  handleRejoinGameResponse(payload) {
    if (!payload.success && payload.reason === 'login_required') {
      this.handleLoginRefused();
      return;
    }
    if (!payload.success && payload.reason === 'login_unavailable') {
      this.retryLogin(payload.error);
      return;
    }
    if (!payload.success) {
      // Another attempt would be refused too. The page is not told of the close, or it would say it is connecting.
      this.closeConnection();
      if (this.options.onGone && GONE_REASONS.includes(payload.error)) {
        this.options.onGone(payload.error);
      } else if (this.options.onError) {
        this.options.onError(payload.error || 'Failed to rejoin game');
      }
      return;
    }

    console.log('Successfully rejoined game');
    this.loginRetries = 0;

    const roomId = payload.roomId ?? this.roomInfo?.roomId;
    const { prediction } = this.gameStateManager;
    let lastNumber = 0;
    if (roomId !== this.roomInfo?.roomId) {
      lastNumber = prediction.lastNumber;
      this.gameStateManager.leaveZone();
      this.awaitsNewZone = true;
    }

    this.gameStateManager.setLock(null);
    // The server may have missed that the player has left a conversation
    this.isTalkLeft = false;

    // The updates that follow are numbered by this room, which may be another one
    this.gameStateManager.startUpdateOrder();
    this.simTime = null;
    prediction.start(payload.moves, lastNumber);

    // Update room info
    this.roomInfo = {
      ...(this.roomInfo || {}),
      roomId,
      zoneName: payload.zoneName ?? null,
      roomName: payload.roomName,
      roomCode: payload.roomCode,
      roomPassword: payload.roomPassword
    };
    this.playerInfo = {
      ...(this.playerInfo || {}),
      playerName: payload.playerName,
      playerId: payload.playerId,
    };

    this.gameStateManager.setCurrentPlayerObjectId(payload.playerId);
    this.gameStateManager.blockLayer.setTheme(payload.mapTheme);
    this.gameStateManager.setWorldSize(payload.mapSizeX ?? this.sentSize[0], payload.mapSizeY ?? this.sentSize[1]);

    // After a dropped connection, the error is over. After that and in a new zone the server holds no key and no guard
    if (this.options.onError) {
      this.options.onError(null);
    }
    this.resendMoveKeys();
    this.resendGuard();

    this.updateUnmarked();
    this.notifyGameInfo();
  }

  // Tells the page of the room and of the player
  notifyGameInfo() {
    this.options.onGameInfoChange?.({ ...this.roomInfo, ...this.playerInfo });
  }

  handleGameStateUpdate(payload) {
    if (payload.simTimeMs != null && !(payload.seq < this.simTime?.seq)) {
      this.simTime = { ms: payload.simTimeMs, seq: payload.seq, cameAtMs: performance.now() };
    }
    // Only a full update says who the game master is and holds every player, and one older than the
    // last full update applied may be out of date
    const isNewestFullUpdate = payload.fullUpdate && !(payload.seq < this.gameStateManager.fullUpdateSeq);
    this.gameStateManager.handleGameStateUpdate(payload);
    const isBroken = payload.events?.some(({ type, data }) => type === 'actor_defended' && data.how === 'break'
      && data.objectID === this.playerInfo?.playerId);
    if (isBroken) this.isGuardToRepeat = false;
    if (isNewestFullUpdate) {
      const id = payload.gameMasterId;
      this.setGameMaster(id ? { id, name: payload.gameMasterName ?? '', isYou: id === this.playerInfo?.playerId } : null);
      this.setIsSpectator(!(this.playerInfo?.playerId in (payload.objectStates ?? {})));
      this.awaitsNewZone = false;
    }
    // No conversation goes on in another zone
    this.updateTalk();
    // Nor does the hero stay beside its fire
    const { gameObjects } = this.gameStateManager;
    this.setTravel(readTravel(gameObjects, this.ownHero() && gameObjects[this.playerInfo.playerId]));
    // Until then the page keeps the settings and the items of the zone before, and its windows stay open
    if (this.awaitsNewZone) return;
    this.setSettings(this.gameStateManager.settings);
    this.setInventory(this.readInventory());
    const hero = this.ownHero();
    this.setHeroSheet(hero && heroSheet(hero));
  }

  // The state of the hero of this player on the server, or null without one
  ownHero() {
    if (!this.gameStateManager.hasCurrentPlayer()) return null;
    return this.gameStateManager.gameObjects[this.playerInfo?.playerId]?.serverState ?? null;
  }

  readInventory() {
    const hero = this.ownHero();
    return hero && { weapons: weaponsOf(this.gameStateManager.gameObjects, hero), canAct: !hero.dead };
  }

  // Sets what the hero has, and tells the page if that changed. Without a hero its windows close
  setInventory(inventory) {
    if (!inventory) {
      this.wantedWeapon = null;
      if ([INVENTORY, HERO].includes(this.openWindow)) this.setOpenWindow(null);
    }
    if (JSON.stringify(inventory) === JSON.stringify(this.inventory)) return;
    this.inventory = inventory;
    if (this.options.onInventoryChange) this.options.onInventoryChange(inventory);
  }

  // Sets the level, the attributes and the skills of the hero, and tells the page if they changed
  setHeroSheet(sheet) {
    if (JSON.stringify(sheet) === JSON.stringify(this.heroSheet)) return;
    this.heroSheet = sheet;
    if (this.options.onHeroSheetChange) this.options.onHeroSheetChange(sheet);
  }

  // Takes over the line that the hero has on the server
  updateTalk() {
    const state = this.ownHero()?.talk ?? '';
    if (!state) this.isTalkLeft = false;
    if (!state || this.isTalkLeft) {
      this.setTalk(null);
    } else if (!this.talk || state !== this.talkState) {
      this.talkState = state;
      const talk = readTalk(this.gameStateManager.gameObjects, state);
      this.setTalk({ ...talk, selected: this.gameStateManager.isPadUsed ? 0 : null });
    }
  }

  // Sets the line of the conversation, and tells the page if it changed
  setTalk(talk) {
    if (talk === this.talk) return;
    this.talk = talk;
    this.gameStateManager.isTalking = Boolean(talk);
    if (this.options.onTalkChange) this.options.onTalkChange(talk);
  }

  // Picks the choice at a place of the line, if there is one. Its ID names the line, so the server drops a second press
  choose(index) {
    const choice = this.talk?.choices[index];
    if (choice) this.sendInput('Action', { type: 'choose', target: choice.id });
  }

  // Ends the conversation, for the page at once. Returns whether there was one
  leaveTalk() {
    if (!this.talk) return false;
    this.sendInput('Action', { type: 'talk' });
    this.isTalkLeft = true;
    this.setTalk(null);
    return true;
  }

  // Moves the controller by some choices, from the last one on to the first
  selectChoice(step) {
    const count = this.talk?.choices.length;
    if (!count) return;
    const { selected } = this.talk;
    this.setTalk({ ...this.talk, selected: selected === null ? 0 : (selected + step + count) % count });
  }

  // Picks the choice that the controller is at, or ends a conversation without any. Before it is at one, it goes to the first
  pickChoice() {
    if (!this.talk) return;
    if (this.talk.choices.length === 0) this.leaveTalk();
    else if (this.talk.selected === null) this.selectChoice(0);
    else this.choose(this.talk.selected);
  }

  // Sets the travels that the hero can begin, and tells the page if they changed. Without any, and at another fire, their
  // window closes
  setTravel(travel) {
    if (this.openWindow === TRAVEL && travel?.here !== this.travel?.here) this.setOpenWindow(null);
    if (JSON.stringify(travel) === JSON.stringify(this.travel)) return;
    this.travel = travel;
    if (this.options.onTravelChange) this.options.onTravelChange(travel);
  }

  // Opens MENU, INVENTORY, HERO or TRAVEL in place of the window that is open, or with null closes that
  setOpenWindow(name) {
    if (name === this.openWindow) return;
    this.openWindow = name;
    if (this.options.onOpenWindowChange) this.options.onOpenWindowChange(name);
  }

  // Only the player of a hero has its windows to open
  toggleHeroWindow(name) {
    if (this.openWindow === name) this.setOpenWindow(null);
    else if (this.ownHero()) this.setOpenWindow(name);
  }

  toggleInventory() {
    this.toggleHeroWindow(INVENTORY);
  }

  toggleHero() {
    this.toggleHeroWindow(HERO);
  }

  // Opens the window with the fires, beside one from which the hero can travel, or closes it
  toggleTravel() {
    if (this.openWindow === TRAVEL) this.setOpenWindow(null);
    else if (this.travel) this.setOpenWindow(TRAVEL);
  }

  // Lets the hero travel to a fire that it has touched. The window closes once it is there
  travelTo(id) {
    this.sendInput('Action', { type: 'travel', target: id });
  }

  // Spends points on an attribute, as many as asked for or as there are. Unlike actions with items, those with
  // attributes and skills also work for the dead, and each counts
  raiseAttribute(id, points) {
    const count = Math.min(points, this.heroSheet?.free ?? 0);
    for (let i = 0; i < count; i++) this.sendInput('Action', { type: 'raise', target: id });
  }

  // Takes a point back from an attribute
  lowerAttribute(id) {
    this.sendInput('Action', { type: 'lower', target: id });
  }

  resetAttributes() {
    this.sendInput('Action', { type: 'resetAttributes' });
  }

  // Learns a rank of a skill
  learnSkill(id) {
    this.sendInput('Action', { type: 'learn', target: id });
  }

  // Takes a rank of a skill back
  unlearnSkill(id) {
    this.sendInput('Action', { type: 'unlearn', target: id });
  }

  resetSkills() {
    this.sendInput('Action', { type: 'resetSkills' });
  }

  // Puts an active skill in a slot, from 1 on, or empties the slot for null
  assignSlot(id, slot) {
    this.sendInput('Action', { type: 'assign', target: id ?? '', slot });
  }

  toggleMenu() {
    this.setOpenWindow(this.openWindow === MENU ? null : MENU);
  }

  // Two can come in the wrong order. Their numbers go on from zone to zone
  handleParty(payload) {
    if (payload.seq < this.party?.seq) return;
    this.setParty(payload);
  }

  // Without a party the window of the zone map closes
  setParty(party) {
    this.party = party;
    if (!party) this.setZoneMapOpen(false);
    this.updateUnmarked();
  }

  // Works out who has no mark on the zone map, and tells the page if that changed
  updateUnmarked() {
    const unmarked = this.party && unmarkedOf(this.party.players, this.roomInfo?.zoneName, this.playerInfo?.playerId);
    if (JSON.stringify(unmarked) === JSON.stringify(this.unmarked)) return;
    this.unmarked = unmarked;
    this.options.onUnmarkedChange?.(unmarked);
  }

  setZoneMapOpen(isOpen) {
    if (isOpen === this.zoneMapOpen) return;
    this.zoneMapOpen = isOpen;
    this.options.onZoneMapOpenChange?.(isOpen);
  }

  toggleZoneMap() {
    this.setZoneMapOpen(!this.zoneMapOpen && Boolean(this.party));
  }

  // The canvas of the window of the zone map, or null once that is closed
  setZoneMapCanvas(canvas) {
    this.zoneMapCanvas = canvas;
  }

  // Sends an action with items, which the server ignores from the dead. The server keeps only the newest
  // one that waits for the end of an attack, a roll or a stagger, so whatever was wanted before is no more
  sendItemAction(action) {
    this.wantedWeapon = null;
    this.gameStateManager.prediction.wantWeapon(null, performance.now());
    const hero = this.ownHero();
    if (!hero || hero.dead) return false;
    return this.sendInput('Action', action);
  }

  // What E and Y do: pick up the item in reach, or without one talk to the NPC in reach
  interact() {
    const { gameObjects } = this.gameStateManager;
    const hero = gameObjects[this.playerInfo?.playerId];
    const npc = npcInReach(gameObjects, hero);
    if (!npc || itemInReach(gameObjects, hero)) {
      this.pickUp();
    } else if (!this.talk) {
      this.isTalkLeft = false;
      this.sendInput('Action', { type: 'talk', target: npc.serverState.id });
    }
  }

  // Picks up the nearest item in reach
  pickUp() {
    this.sendItemAction({ type: 'pickup' });
  }

  // Equips a held item, or the sword for ''
  equip(id) {
    if (!this.sendItemAction({ type: 'equip', target: id })) return;
    this.wantedWeapon = { id, atMs: performance.now() };
    const { gameObjects, prediction } = this.gameStateManager;
    prediction.wantWeapon(id ? gameObjects[id]?.serverState.kind : DEFAULT_WEAPON, this.wantedWeapon.atMs);
  }

  // Drops a held item. Without the one in its hands the hero has the sword
  dropItem(id) {
    if (!this.sendItemAction({ type: 'drop', target: id })) return;
    if (this.ownHero().eq === id) this.gameStateManager.prediction.wantWeapon(DEFAULT_WEAPON, performance.now());
  }

  // Equips the weapon after the one that the hero has, or that the player asked for just before, as in an
  // attack, for whose end the server waits. After the last one comes the sword
  nextWeapon() {
    const weapons = this.readInventory()?.weapons ?? [];
    if (weapons.length < 2) return;
    this.equip(weapons[(this.currentWeapon(weapons) + 1) % weapons.length].id);
  }

  // The place in weapons of the one that the hero has, or that the player asked for just before
  currentWeapon(weapons) {
    const isRecent = this.wantedWeapon && performance.now() - this.wantedWeapon.atMs < Constants.WEAPON_WANTED_MS;
    const wanted = isRecent ? weapons.findIndex(({ id }) => id === this.wantedWeapon.id) : -1;
    return wanted >= 0 ? wanted : weapons.findIndex(({ isEquipped }) => isEquipped);
  }

  // Sets the room's settings, and tells the page if they changed
  setSettings(settings) {
    if (JSON.stringify(settings) === JSON.stringify(this.settings)) return;
    this.settings = settings;
    if (this.options.onSettingsChange) this.options.onSettingsChange(settings);
  }

  // Sets who the game master is, and tells the page if that changed
  setGameMaster(gameMaster) {
    const same = gameMaster === this.gameMaster || (gameMaster && this.gameMaster
      && gameMaster.id === this.gameMaster.id && gameMaster.name === this.gameMaster.name && gameMaster.isYou === this.gameMaster.isYou);
    if (same) return;
    this.gameMaster = gameMaster;
    if (this.options.onGameMasterChange) this.options.onGameMasterChange(gameMaster);
  }

  // Sets whether this person spectates, and tells the page if that changed
  setIsSpectator(isSpectator) {
    if (isSpectator === this.isSpectator) return;
    this.isSpectator = isSpectator;
    if (this.options.onSpectatorChange) this.options.onSpectatorChange(isSpectator);
  }

  handleExitGameResponse(payload) {
    console.log("Exit game response:", payload);
  }

  handleErrorMessage(payload) {
    console.error('Server error:', payload);

    if (this.options.onError) {
      this.options.onError(payload.message || 'Server error');
    }
  }

  // Joins the connection to the room as the player of the game
  rejoinGame() {
    if (window.gameLogin) this.rejoinWithLogin(window.gameLogin.freshToken());
    else this.sendMessage('RejoinGame', this.rejoinPayload());
  }

  // Joins with an access token that is on its way. By the time it comes the connection may not be the current one
  async rejoinWithLogin(token) {
    const ws = this.socket;
    try {
      const accessToken = await token;
      if (this.socket === ws) this.sendMessage('RejoinGame', { ...this.rejoinPayload(), accessToken });
    } catch (error) {
      if (this.socket !== ws) return;
      if (error.isTemporary) this.retryLogin(error.message);
      else this.handleLoginEnded(error.message);
    }
  }

  // The server refused the access token. A new one is tried once on each connection
  async handleLoginRefused() {
    if (!this.isLoginRenewed) {
      this.isLoginRenewed = true;
      this.rejoinWithLogin(window.gameLogin.renew());
      return;
    }
    const ws = this.socket;
    const { message } = await window.gameLogin.endLogin();
    if (this.socket === ws) this.handleLoginEnded(message);
  }

  handleLoginEnded(reason) {
    this.closeConnection();
    this.options.onLoginEnded?.(reason);
  }

  // Tries again later, on a new connection: the server closes one that has no player for long
  retryLogin(reason) {
    this.closeConnection();
    this.options.onConnectionChange?.(false);
    this.options.onError?.(reason);
    this.reconnectAfter(LOGIN_RETRY_DELAYS_MS[Math.min(this.loginRetries, LOGIN_RETRY_DELAYS_MS.length - 1)]);
    this.loginRetries += 1;
  }

  rejoinPayload() {
    return {
      roomId: this.roomInfo.roomId,
      playerId: this.playerInfo.playerId,
      playerToken: this.playerInfo.playerToken
    };
  }

  // Sound
  unlockSounds() {
    this.gameStateManager.sounds.unlock();
  }

  isMuted() {
    return this.gameStateManager.sounds.muted;
  }

  // At once, and for the next page too
  setMuted(isMuted) {
    this.gameStateManager.sounds.setMuted(isMuted);
  }

  // Input handling
  handleKeyDown(e) {
    if (this.canvas?.isConnected) {
      if (isKeyPress(e, 'E')) this.interact();
      if (isKeyPress(e, 'Q')) this.nextWeapon();
      if (isKeyPress(e, 'I')) this.toggleInventory();
      if (isKeyPress(e, 'K')) this.toggleHero();
      if (isKeyPress(e, 'T')) this.toggleTravel();
      if (isKeyPress(e, 'M')) this.toggleZoneMap();
      if (isKeyPress(e, 'Z')) this.switchLock();
      for (let slot = 1; slot <= SLOT_COUNT; slot++) {
        if (!isKeyPress(e, String(slot))) continue;
        if (this.talk) this.choose(slot - 1);
        else this.useSlot(slot);
      }
    }

    // The browser's Back button leaves the game without a cleanup, and the keys
    // then belong to the lobby's text fields. The keys typed into a text field of
    // the game page, such as the room's name, are not the game's either
    if (!this.canvas?.isConnected || isTextField(e.target)) return;

    if (e.key === ' ') {
      // Space would scroll the page, also while it repeats
      e.preventDefault();
      if (!e.repeat) this.dodge();
    }
    const key = walkKey(e);
    if (key && !e.repeat) this.changeKeys(KEYBOARD, [], [key]);
  }

  // Ends a conversation, or else opens and closes the menu, unless the browser closes something else with the key: a modal window, such as that of
  // the settings, or the list of a select, which then gives up the focus so that the next press is the menu's
  handleEscape(e) {
    if (e.key !== 'Escape' || e.repeat || !this.pageCanvas?.isConnected) return;
    if (document.querySelector('dialog:modal')) return;
    if (e.target?.closest?.('select')) e.target.blur();
    else if (this.openWindow === MENU || !this.leaveTalk()) this.toggleMenu();
  }

  handleKeyUp(e) {
    // Space would press a focused button
    if (e.key === ' ' && this.canvas?.isConnected && !isTextField(e.target)) e.preventDefault();

    // One released when the window lost focus has had its key-up already
    this.changeKeys(KEYBOARD, [walkKey(e)], []);
  }

  // Without focus the window gets no key-ups, and the server would go on
  // steering by the keys it believes are held
  handleBlur() {
    this.releaseKeys(KEYBOARD);
    this.releaseGuard(MOUSE);
    this.losePad();
  }

  // Takes in which keys a device lets go of and presses at once, and sends what that changes. A key stays down
  // while another device holds it
  changeKeys(device, released, pressed) {
    const wasAttacking = this.keysPressed.has('SPACE');
    released.forEach((key) => {
      const devices = this.keysPressed.get(key);
      if (devices?.delete(device) && devices.size === 0) this.keysPressed.delete(key);
    });
    pressed.forEach(key => this.keysPressed.set(key, (this.keysPressed.get(key) ?? new Set()).add(device)));

    // An attack goes last, so that it follows the direction of the same moment
    this.sendWalkKeys();
    const isAttacking = this.keysPressed.has('SPACE');
    if (isAttacking === wasAttacking) return;
    this.sendKey('SPACE', isAttacking);
    if (isAttacking) this.warnWithoutStamina();
  }

  releaseKeys(device) {
    this.changeKeys(device, [...this.keysPressed.keys()], []);
  }

  // Sends how the keys that the server holds change with the held ones, which mean ways on the screen. Releases go
  // first, so that it never holds two opposite keys
  sendWalkKeys() {
    const before = this.walkKeys;
    this.walkKeys = turnWalkKeys([...this.keysPressed.keys()]);
    before.filter(key => !this.walkKeys.includes(key)).forEach(key => this.sendKey(key, false));
    this.walkKeys.filter(key => !before.includes(key)).forEach(key => this.sendKey(key, true));
  }

  // The server forgets the held keys when a player rejoins. Only the keys to walk are
  // pressed again: the others act when they are pressed, not while they are held.
  resendMoveKeys() {
    this.walkKeys.forEach(key => this.sendKey(key, true));
  }

  // Holds the guard for a device. The newest aim goes first, since the guard covers where the hero looks. Each press
  // is sent, also while another device holds it: after a break the server waits for a new one, and else ignores it
  pressGuard(device) {
    this.guardDevices.add(device);
    const hero = this.ownHero();
    if (!hero || hero.dead) return;
    const nowMs = performance.now();
    this.updateAim(nowMs);
    this.sendDirection(nowMs, { immediately: true });
    this.isGuardPressMissed = !this.sendGuard(true);
    // Also if there is no connection now
    this.isGuardToRepeat = true;
    this.warnWithoutStamina();
  }

  // Lets go of the guard for a device. It stays up while another device holds it
  releaseGuard(device) {
    if (!this.guardDevices.delete(device) || this.guardDevices.size > 0) return;
    this.isGuardToRepeat = false;
    this.sendGuard(false);
  }

  // After a rejoin: the player has not pressed it now, so it does not parry. The server ignores this if a blow has
  // broken the guard since the last press that it knows of, so one that it missed goes out as a new one: after a
  // release
  resendGuard() {
    if (this.guardDevices.size === 0 || !this.isGuardToRepeat) return;
    if (this.isGuardPressMissed) this.sendGuard(false);
    this.isGuardPressMissed = false;
    this.sendGuard(true, { isRepeat: true });
  }

  // The place on the ground that a mouse position in the window ({clientX, clientY}, such as a mouse event) means. The
  // mouse counts as half a body over the ground, so that pointing at the middle of an actor means its place
  toGameCoordinates(e) {
    const rect = this.canvas.getBoundingClientRect();
    return this.gameStateManager.camera.toWorld({
      x: (e.clientX - rect.left - this.canvas.clientLeft) * this.canvasSizeX / this.canvas.clientWidth,
      y: (e.clientY - rect.top - this.canvas.clientTop) * this.canvasSizeY / this.canvas.clientHeight + Constants.BODY_HEIGHT_PX,
    });
  }

  handleCanvasMouseMove(e) {
    // Browsers also send this event when the page moves under a still mouse
    const { clientX, clientY } = this.mousePosition ?? {};
    if (e.clientX !== clientX || e.clientY !== clientY) this.aimWithMouse(e);
  }

  aimWithMouse({ clientX, clientY }) {
    this.mousePosition = { clientX, clientY };
    this.gameStateManager.endPadAim();
  }

  handleCanvasMouseDown(e) {
    // Not on a button or a window over the canvas. The texts there let the mouse through
    const isOnCanvas = Boolean(e.target) && e.target === this.canvas;
    if (e.button === RIGHT_BUTTON) this.isContextMenuBlocked = isOnCanvas;
    if (!isOnCanvas) return;
    this.aimWithMouse(e);

    // The left button attacks and the right one raises the guard, the other ones do nothing
    // https://developer.mozilla.org/en-US/docs/Web/API/MouseEvent/button
    if (e.button === 0) {
      const nowMs = performance.now();
      this.updateAim(nowMs);
      this.attack(this.gameStateManager.aimedPlace(nowMs));
    }
    if (e.button === RIGHT_BUTTON) this.pressGuard(MOUSE);
  }

  // Wherever the button is let go, also over a window
  handleMouseUp(e) {
    if (e.button === RIGHT_BUTTON) this.releaseGuard(MOUSE);
  }

  // Comes with the press of the right button or with its release, by the system
  handleContextMenu(e) {
    if (this.isContextMenuBlocked) e.preventDefault();
    this.isContextMenuBlocked = false;
  }

  // Attacks towards a place, with the height of the mouse on the enemy there, if it has one (see aimedPlace() in
  // GameStateManager.js). The server does not need the release
  attack({ x, y, height }) {
    this.sendMove('Click', { x, y, height, isDown: true, button: 0 }, { type: 'attack' });
    this.warnWithoutStamina();
  }

  // Uses the active skill in a slot, from 1 on, where the player aims now, if there is one and the hero has a weapon for
  // it, or the player has just asked for one. In a cooldown the server lets the press wait or drops it
  useSlot(slot) {
    const hero = this.ownHero();
    const skill = hero && slotsOf(hero)[slot - 1];
    if (!skill || hero.dead) return;
    const { weapons } = this.readInventory();
    if (!worksWith(skill, weapons[this.currentWeapon(weapons)]?.attackSet)) return;
    const nowMs = performance.now();
    this.updateAim(nowMs);
    this.sendDirection(nowMs, { immediately: true });
    const { height } = this.gameStateManager.pointer ? this.gameStateManager.aimedPlace(nowMs) : {};
    this.sendMove('Action', { type: 'skill', target: skill, height }, { type: 'skill', skill });
    this.warnWithoutCost(skill);
  }

  // Rolls to where the held keys lead, or without any backwards, away from the aim. The direction is that of
  // the press, also if the server lets the roll wait
  dodge() {
    const hero = this.ownHero();
    if (!hero || hero.dead) return;
    this.updateAim(performance.now());
    const { dir } = this.gameStateManager.getCurrentPlayerClientState();
    const direction = this.walkDirection() ?? wrapAngle((dir ?? hero.dir) + Math.PI);
    this.sendMove('Action', { type: 'dodge', direction }, { type: 'roll', direction });
    this.warnWithoutStamina();
  }

  // The direction on the ground in radians in which the held keys walk, or null without any
  walkDirection() {
    const holds = (key) => Number(this.walkKeys.includes(key));
    const [x, y] = [holds('D') - holds('A'), holds('S') - holds('W')];
    return x || y ? Math.atan2(y, x) : null;
  }

  // Lets the bar flash of what an active skill that the player has just pressed costs, if there is too little of it
  warnWithoutCost(skill) {
    const hero = this.ownHero();
    const mana = manaCostOf(hero.attrs, skill);
    if (mana === null) this.warnWithoutStamina();
    else if (!hasManaFor(hero.mp, mana)) this.gameStateManager.gameObjects[this.playerInfo.playerId].flashMana(performance.now());
  }

  // Lets the stamina bar flash if there is none for what the player has just pressed
  warnWithoutStamina() {
    const hero = this.ownHero();
    if (hero && !hero.dead && hero.st === 0) {
      this.gameStateManager.gameObjects[this.playerInfo.playerId].flashStamina(performance.now());
    }
  }

  // Only for a player whose game is on the page, and not while another window has the focus
  isPadRead() {
    return Boolean(this.canvas?.isConnected) && this.gameStateManager.hasCurrentPlayer() && document.hasFocus();
  }

  // Reads the controller into padState, lets go of what a lost one held, and lets it aim.
  // Returns what it did in the last frame and does now as { before, now }, or null without
  // a controller and when the reading starts.
  updatePad() {
    const pad = this.isPadRead() ? findPad() : null;
    if (!pad || pad.index !== this.padState?.index) this.losePad();
    if (!pad) return null;

    const before = this.padState;
    const now = readPad(pad, before, Boolean(this.talk));
    this.padState = now;
    if (now.isButtonPressed) this.unlockSounds();
    if (now.isButtonPressed || now.aimAngle != null) {
      // The stick points somewhere on the screen
      this.gameStateManager.handlePadAim(now.aimAngle == null ? null : unprojectAngle(now.aimAngle));
    }
    return before && { before, now };
  }

  // Sends what changed on the controller, except the aim
  sendPadChanges({ before, now }) {
    this.changeKeys(PAD, before.keys.filter(key => !now.keys.includes(key)), now.keys.filter(key => !before.keys.includes(key)));

    if (before.isGuardHeld && !now.isGuardHeld) this.releaseGuard(PAD);
    if (now.isGuardHeld && !before.isGuardHeld) this.pressGuard(PAD);
    if (now.choiceStep) this.selectChoice(now.choiceStep);
    if (now.isChoicePicked) this.pickChoice();
    if (now.isInteractPressed) this.interact();
    if (now.isNextWeaponPressed) this.nextWeapon();
    if (now.isDodgePressed) this.dodge();
    now.slotsPressed.forEach(slot => this.useSlot(slot));
    if (now.isAttackPressed) this.attack(this.gameStateManager.aimedPlace(performance.now()));
  }

  // Lets go of everything the controller holds when it can no longer be read
  losePad() {
    this.releaseKeys(PAD);
    this.releaseGuard(PAD);
    this.padState = null;
  }

  // Points the current player at the locked target or the mouse, or where the controller aims if that was used last
  updateAim(timestamp) {
    if (this.mousePosition && this.gameStateManager.aimAngle == null) {
      const { x, y } = this.toGameCoordinates(this.mousePosition);
      this.gameStateManager.handleMouseMove(x, y);
    }
    this.gameStateManager.updateAim(timestamp);
  }

  // Locks the aim on an enemy, changes to another one or ends the lock, by where the mouse is now
  switchLock() {
    const nowMs = performance.now();
    this.updateAim(nowMs);
    this.gameStateManager.switchLock(nowMs);
  }

  // Sends the player's aim when the server's differs, at a limited rate unless
  // it has to go out immediately
  sendDirection(timestamp, { immediately = false } = {}) {
    const aimState = this.gameStateManager.getAimState();
    const shouldSend = shouldSendAim(aimState, {
      socketOpen: this.socket?.readyState === WebSocket.OPEN,
      nowMs: timestamp,
      lastSentMs: immediately ? null : this.lastAimSentMs,
      // The server's last state may be older than the last aim sent
      lastSentAim: immediately ? this.lastSentAim : null,
    });
    if (!shouldSend) return;

    this.lastAimSentMs = timestamp;
    this.lastSentAim = aimState.aim;
    this.sendInput('ClientState', { dir: aimState.aim });
  }

  // Rendering
  setView(sizeX, sizeY) {
    this.canvasSizeX = sizeX;
    this.canvasSizeY = sizeY;
    this.gameStateManager.setCanvasSize(sizeX, sizeY);
  }

  // Matches the canvas resolution to its displayed size, so that scaling it up
  // stays sharp, and the view to its shape, and scales drawing from game coordinates to that resolution
  updateCanvasScale() {
    const pixelRatio = window.devicePixelRatio || 1;
    const width = Math.round(this.canvas.clientWidth * pixelRatio);
    const height = Math.round(this.canvas.clientHeight * pixelRatio);
    // Setting the size clears the canvas, so only do it on a change
    if (this.canvas.width !== width) this.canvas.width = width;
    if (this.canvas.height !== height) this.canvas.height = height;
    // A canvas that is off the page, as after the browser's Back button, has no size
    if (width && height) {
      this.setView(...viewOf([width, height], this.sentSize));
      const overlayPx = overlayScaleOf(this.canvas.clientWidth, this.canvas.clientHeight) * pixelRatio;
      this.gameStateManager.gamePxPerOverlayPx = overlayPx * this.canvasSizeX / width;
    }
    this.ctx.setTransform(width / this.canvasSizeX, 0, 0, height / this.canvasSizeY, 0, 0);
  }

  // Draws the zone map, if it is open, as large as it fits over the canvas of the game now
  drawZoneMap(timestamp) {
    const canvas = this.zoneMapCanvas;
    if (!canvas || !this.party) return;
    const { worldSizeX, worldSizeY, gameObjects } = this.gameStateManager;
    const scale = zoneMapScale(worldSizeX, worldSizeY, this.canvas.clientWidth, this.canvas.clientHeight);
    // The page has no size after the browser's Back button
    if (!(scale > 0)) return;

    const pixelRatio = window.devicePixelRatio || 1;
    const [width, height] = zoneMapSize(worldSizeX, worldSizeY);
    for (const [side, mapSize] of [['width', width], ['height', height]]) {
      const shown = `${Math.round(mapSize * scale)}px`;
      const size = Math.round(mapSize * scale * pixelRatio);
      if (canvas.style[side] !== shown) canvas.style[side] = shown;
      if (canvas[side] !== size) canvas[side] = size;
    }

    const ownId = this.playerInfo?.playerId;
    const marks = marksOf(this.party.players, this.roomInfo?.zoneName, ownId);
    const own = gameObjects[ownId];
    if (own) {
      marks.push({ id: ownId, ...own.place(timestamp), dead: own.serverState.dead, isOwn: true });
    }
    drawZoneMap(canvas.getContext('2d'), { worldSizeX, worldSizeY, walls: this.gameStateManager.wallPolygons(), marks, scale });
  }

  // Hides the system cursor over the canvas while the reticle stands in for it
  updateCursor() {
    const cursor = this.gameStateManager.isReticleShown() ? 'none' : '';
    if (this.canvas.style.cursor !== cursor) this.canvas.style.cursor = cursor;
  }

  animate(timestamp) {
    if (!this.isRunning) return;

    // First, as the place of the mouse in the world depends on the view
    this.updateCanvasScale();
    const padChanges = this.updatePad();
    this.updateAim(timestamp);
    // An attack with a key follows the aim, so the server needs the newest before it
    const isPadAttack = padChanges?.now.keys.includes('SPACE') && !padChanges.before.keys.includes('SPACE');
    this.sendDirection(timestamp, { immediately: isPadAttack });
    if (padChanges) this.sendPadChanges(padChanges);
    this.updateCursor();
    this.gameStateManager.render(this.ctx, timestamp, this.seenMs());
    this.drawZoneMap(timestamp);
    this.animationFrame = requestAnimationFrame(this.animate);
  }
}

// Create a singleton instance
const gameInstance = new Game();
console.log("Game instance created");
window.gameInstance = gameInstance;

export default gameInstance;
