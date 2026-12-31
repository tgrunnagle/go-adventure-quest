import assert from 'node:assert/strict';

import { wrapAngle } from '../public/Aim.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { sprites } from '../public/Sprites.js';
import { fakePad, heroState } from './fake-browser.mjs';

export const PLAYER_ID = 'player-1';

export const playerUpdate = (state) => ({ objectStates: { [PLAYER_ID]: heroState(PLAYER_ID, { dir: 3 * Math.PI / 2, ...state }) } });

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
        // What a mouse does at a place on an element, the canvas if none is given. Returns whether the browser's own
        // reaction was prevented
        mouse: (type, button, { target = canvas, clientX = 200, clientY = 100 } = {}) => {
            const event = Object.assign(new Event(type, { cancelable: true }), { button, clientX, clientY });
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
        sent: () => sent.splice(0),
    };
};

// Throws unless two angles in radians are the same direction
export const assertSameAngle = (actual, expected, message) => {
    assert.ok(Math.abs(wrapAngle(actual - expected)) < 1e-9, `${message}: ${actual} is not ${expected}`);
};

// The right stick pushed at an angle, as axes for fakePad
export const aimStick = (angle, length = 1) => ({ 2: length * Math.cos(angle), 3: length * Math.sin(angle) });

export const keyMessage = (key, isDown) => ({ type: 'Key', payload: { key, isDown } });
export const aimMessage = (dir) => ({ type: 'ClientState', payload: { dir } });
export const dodgeMessage = (direction) => ({ type: 'Action', payload: { type: 'dodge', direction } });
export const guardMessage = (isDown, extra = {}) => ({ type: 'Action', payload: { type: 'guard', isDown, ...extra } });
export const attackMessage = ({ x, y }) => ({ type: 'Click', payload: { x, y, isDown: true, button: 0 } });
// What a controller sends to attack: a point 120 px from the player, which is at (100, 100), at an angle
export const padAttack = (angle, { x, y } = { x: 100, y: 100 }) =>
    attackMessage({ x: x + 120 * Math.cos(angle), y: y + 120 * Math.sin(angle) });
