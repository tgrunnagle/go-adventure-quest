import assert from 'node:assert/strict';

import { wrapAngle } from '../public/Aim.js';
import { Camera, project, projectAngle } from '../public/Camera.js';
import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { sprites } from '../public/Sprites.js';
import { fakePad, heroState } from './fake-browser.mjs';

export const PLAYER_ID = 'player-1';

export const playerUpdate = (state) => ({ objectStates: { [PLAYER_ID]: heroState(PLAYER_ID, { dir: 3 * Math.PI / 2, ...state }) } });

// Where the mouse points at an actor at a place of the world, on a canvas at its own size: at the middle of its body
export const overPlace = (x, y, camera = new Camera()) => {
    const shown = project({ x, y });
    return { clientX: shown.x - camera.x, clientY: shown.y - camera.y - Constants.BODY_HEIGHT_PX };
};

export const managerWithPlayer = () => {
    const manager = new GameStateManager();
    manager.setCurrentPlayerObjectId(PLAYER_ID);
    manager.handleGameStateUpdate(playerUpdate());
    return manager;
};

// Imports the game client with fakes for the browser globals it uses, and
// returns it with a socket that records what it is sent. A socket the game opens
// itself records in the same list. The module exports one shared game, so the state
// a test leaves in it is reset here.
export const loadGame = async () => {
    const sent = [];
    globalThis.window = new EventTarget();
    globalThis.document = Object.assign(new EventTarget(), { hasFocus: () => true, querySelector: () => null });
    globalThis.requestAnimationFrame = () => 0;
    globalThis.cancelAnimationFrame = () => {};
    globalThis.WebSocket = class {
        static OPEN = 1;
        static CLOSED = 3;
        readyState = 1;
        sent = sent;
        send(message) { this.sent.push(JSON.parse(message)); }
        close() {}
    };
    const { default: game } = await import('../public/GameModule.js');
    game.gameStateManager = managerWithPlayer();
    game.gameStateManager.render = () => {};
    game.updateCanvasScale = () => {};
    game.canvas = { style: {}, isConnected: true };
    game.isRunning = true;
    game.keysPressed.clear();
    game.walkKeys = [];
    game.guardDevices.clear();
    game.isGuardToRepeat = false;
    game.isGuardPressMissed = false;
    game.isContextMenuBlocked = false;
    game.padState = null;
    game.lastAimSentMs = null;
    game.lastSentAim = null;
    game.simTime = null;
    game.mousePosition = null;
    game.socket = new WebSocket();
    return game;
};

// The game on an 800x600 canvas shown at its own size, listening to the window.
// press and release return whether the browser's own reaction was prevented.
export const loadGameWithInput = async (t) => {
    const game = await loadGame();
    const { sent } = game.socket;
    const page = { hasFocus: true };
    document.hasFocus = () => page.hasFocus;
    t.mock.method(console, 'log', () => {});
    sprites.requested = true; // nothing to load here
    // initGame connects, to a socket that is open at once and sends no events
    game.gameInitialized = false;
    game.socket = null;
    const canvas = Object.assign(new EventTarget(), {
        style: {}, isConnected: true, getContext: () => ({}),
        clientLeft: 0, clientTop: 0, clientWidth: 800, clientHeight: 600,
        getBoundingClientRect: () => ({ left: 0, top: 0 }),
    });
    game.initGame(canvas, 'room-1', 'player-1', 'token', 800, 600);
    t.after(() => {
        delete navigator.getGamepads;
        game.cleanupGame();
    });

    // A target, such as a text field, stands in for the window as the element the key went to
    const keyEvent = (type) => (key, { repeat = false, target, ...modifiers } = {}) => {
        const event = Object.assign(new Event(type, { cancelable: true }), { key, repeat, ...modifiers });
        if (target) Object.defineProperty(event, 'target', { value: target });
        window.dispatchEvent(event);
        return event.defaultPrevented;
    };
    return {
        game,
        canvas,
        press: keyEvent('keydown'),
        release: keyEvent('keyup'),
        // What a mouse does over the place (200, 100) of the world, on an element, the canvas if none is given. Returns
        // whether the browser's own reaction was prevented
        mouse: (type, button, { target = canvas } = {}) => {
            const event = Object.assign(new Event(type, { cancelable: true }), { button, ...overPlace(200, 100) });
            Object.defineProperty(event, 'target', { value: target });
            document.dispatchEvent(event);
            return event.defaultPrevented;
        },
        blur: () => {
            page.hasFocus = false;
            window.dispatchEvent(new Event('blur'));
        },
        focus: () => { page.hasFocus = true; },
        // Draws a frame with this held on the controller (see fakePad), none without it
        padFrame: (held, timestamp = performance.now()) => {
            navigator.getGamepads = () => [held ? fakePad(held) : null];
            game.animate(timestamp);
        },
        sent: () => sent.splice(0).map(rounded),
    };
};

export const HERO = { x: 500, y: 500 };
export const enemyState = (id, state) => ({ ...heroState(id, { kind: 'skeleton', ...state }), objectType: 'enemy' });

// A game whose hero is at HERO, and in which the mouse is moved by its place on the screen that project() gives
export const gameWithEnemies = async (t) => {
    const { game, canvas, ...input } = await loadGameWithInput(t);
    const { sent } = input;
    const manager = game.gameStateManager;
    manager.render = () => {};
    const at = ({ x, y }) => ({ clientX: x - manager.camera.x, clientY: y - manager.camera.y });
    return {
        ...input, game, manager,
        // Replaces everything in the game but the hero
        update: (hero, ...others) => {
            manager.handleGameStateUpdate({
                fullUpdate: true, events: [],
                objectStates: { ...playerUpdate({ ...HERO, ...hero }).objectStates, ...Object.fromEntries(others.map(state => [state.id, state])) },
            });
            manager.updateCamera(performance.now(), 1);
        },
        boxOf: (id) => manager.gameObjects[id].bodyBox(performance.now()),
        point: (place) => game.handleCanvasMouseMove(at(place)),
        // The aim with the mouse where it is
        aim: () => {
            game.updateAim(performance.now());
            return manager.getAimState().aim;
        },
        raiseGuard: (place) => game.handleCanvasMouseDown({ ...at(place), button: 2, target: canvas }),
        // The message of a click there
        click: (place) => {
            sent();
            game.handleCanvasMouseDown({ ...at(place), button: 0, target: canvas });
            const clicks = sent().filter(({ type }) => type === 'Click');
            assert.equal(clicks.length, 1);
            return clicks[0];
        },
    };
};

// Throws unless two angles in radians are the same direction
export const assertSameAngle = (actual, expected, message) => {
    assert.ok(Math.abs(wrapAngle(actual - expected)) < 1e-9, `${message}: ${actual} is not ${expected}`);
};

// The right stick pushed so that it aims at an angle on the ground, as axes for fakePad
export const aimStick = (dir, length = 1) => {
    const angle = projectAngle(dir);
    return { 2: length * Math.cos(angle), 3: length * Math.sin(angle) };
};

// A message without the last digits of its numbers, which depend on how a place was worked out
const rounded = (message) => JSON.parse(JSON.stringify(message),
    (_, value) => (typeof value === 'number' ? Number(value.toFixed(9)) + 0 : value));

export const keyMessage = (key, isDown) => ({ type: 'Key', payload: { key, isDown } });
// The keys that the server gets for the held ones, which mean ways on the screen: the table of the issue
export const TURNED_KEYS = { '': '', W: 'AW', D: 'DW', S: 'DS', A: 'AS', DW: 'W', DS: 'D', AS: 'S', AW: 'A' };
// The messages that press or release the keys which the server gets for held ones, such as 'D' or 'DS'
export const walkMessages = (held, isDown) => [...TURNED_KEYS[held]].map(key => keyMessage(key, isDown));
export const aimMessage = (dir) => rounded({ type: 'ClientState', payload: { dir } });
export const dodgeMessage = (direction) => rounded({ type: 'Action', payload: { type: 'dodge', direction } });
export const skillMessage = (target, height) => rounded({ type: 'Action', payload: { type: 'skill', target, height } });
export const guardMessage = (isDown, extra = {}) => ({ type: 'Action', payload: { type: 'guard', isDown, ...extra } });
export const attackMessage = ({ x, y, height }) => rounded({ type: 'Click', payload: { x, y, height, isDown: true, button: 0 } });
// What a controller sends to attack: a point 120 px from the player, which is at (100, 100), at an angle
export const padAttack = (angle, { x, y } = { x: 100, y: 100 }) =>
    attackMessage({ x: x + 120 * Math.cos(angle), y: y + 120 * Math.sin(angle) });

// A conversation as the server sends it, in the state key talk of a hero
export const talkOf = (line, ...choices) => JSON.stringify({
    npc: 'npc-maren', text: `The line ${line}.`, choices: choices.map((text, i) => ({ id: `npc-maren.${line}.${i + 1}`, text })),
});
export const MAREN = { id: 'npc-maren', objectType: 'npc', name: 'Maren', look: 'maren', x: 100, y: 160 };
export const talkMessage = (target) => ({ type: 'Action', payload: target ? { type: 'talk', target } : { type: 'talk' } });
export const chooseMessage = (target) => ({ type: 'Action', payload: { type: 'choose', target } });

// The game with Maren 60 px from the hero. update gives the hero a state, and adds other objects or with null takes them
// away. actions returns the actions sent since, and heard the lines that the page was told of
export const loadGameWithMaren = async (t) => {
    const loaded = await loadGameWithInput(t);
    const { game, sent } = loaded;
    const heard = [];
    game.options.onTalkChange = (talk) => heard.push(talk);
    const update = (state = {}, others = {}) => game.handleGameStateUpdate({
        objectStates: { ...playerUpdate({ x: 100, y: 100, ...state }).objectStates, [MAREN.id]: MAREN, ...others },
    });
    update();
    sent();
    return { ...loaded, update, heard: () => heard.splice(0), actions: () => sent().filter(({ type }) => type === 'Action') };
};
