import assert from 'node:assert/strict';
import { test } from 'node:test';

import { shouldSendAim, wrapAngle } from '../public/Aim.js';
import { project, unproject } from '../public/Camera.js';
import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { GameObjectWithPosition } from '../public/game_objects/GameObject.js';
import { boltState, heroState, shownAt } from './fake-browser.mjs';
import {
    aimStick, attackMessage, guardMessage, loadGame, loadGameWithInput, managerWithPlayer, overPlace, padAttack, PLAYER_ID, playerUpdate, skillMessage,
} from './fake-game.mjs';

const assertClose = (actual, expected, tolerance = 1e-9) => {
    assert.ok(
        Math.abs(actual - expected) <= tolerance,
        `expected ${actual} to be within ${tolerance} of ${expected}`,
    );
};

// An object drawn at clientDir, enough frames after its last update that its
// direction moves at the interpolated rate (a tenth of the difference a frame)
const interpolatingObject = (clientDir, serverDir) => {
    const object = new GameObjectWithPosition({ x: 0, y: 0, dir: serverDir });
    object.setClientState(clientDir, 'dir');
    object.setClientState(10, 'rendersSinceUpdate');
    return object;
};

test('direction turns the short way across pi', () => {
    const step = (2 * Math.PI - 6.2) / 10; // about 0.0083

    assertClose(interpolatingObject(3.1, -3.1).interpDirection(), 3.1 + step);
    assertClose(interpolatingObject(-3.1, 3.1).interpDirection(), -3.1 - step);
    // No wrap needed
    assertClose(interpolatingObject(1, 2).interpDirection(), 1.1);
});

test('a missing direction keeps the last one', () => {
    const object = new GameObjectWithPosition({ x: 0, y: 0, dir: 1.25 });
    assertClose(object.interpDirection(), 1.25);

    object.setServerState({ x: 0, y: 0 });
    for (let frame = 0; frame < 20; frame++) {
        assertClose(object.interpDirection(), 1.25);
        object.clientState.rendersSinceUpdate++;
    }

    // Never had a direction: the default stays
    const landed = new GameObjectWithPosition({ x: 0, y: 0 });
    assertClose(landed.interpDirection(), 3 * Math.PI / 2);
});

test('a huge direction is wrapped in constant time', () => {
    for (const serverDir of [1e6, -1e6, Number.MAX_VALUE]) {
        const dir = interpolatingObject(0, serverDir).interpDirection();
        assert.ok(Number.isFinite(dir));
        assert.ok(Math.abs(dir) <= Math.PI / 10, `one step moved the angle by ${dir}`);
    }
});

const shownAim = (manager) => manager.gameObjects[PLAYER_ID].interpDirection();

test('aim follows the player when the pointer is still', () => {
    const manager = managerWithPlayer();
    manager.handleMouseMove(200, 100);
    manager.updateAim(performance.now());
    assertClose(shownAim(manager), 0);

    manager.handleGameStateUpdate(playerUpdate({ x: 200, y: 0 }));
    manager.updateAim(performance.now());
    assertClose(shownAim(manager), Math.PI / 2);
});

test('aim starts from where a moving player is drawn', () => {
    const manager = managerWithPlayer();
    manager.handleGameStateUpdate(playerUpdate({ dy: 400 }));
    manager.handleMouseMove(200, 100);

    // 250 ms after the update the player is drawn 100 px below its last position
    const { lastUpdateFromServer } = manager.gameObjects[PLAYER_ID].clientState;
    manager.updateAim(lastUpdateFromServer + 250);
    assertClose(shownAim(manager), -Math.PI / 4);
});

test('aim starts at a pointer that moved before the player appeared', () => {
    const manager = new GameStateManager();
    manager.setCurrentPlayerObjectId(PLAYER_ID);
    manager.handleMouseMove(200, 100);
    manager.updateAim(performance.now());

    manager.handleGameStateUpdate(playerUpdate());
    manager.updateAim(performance.now());
    assertClose(shownAim(manager), 0);
});

test('reset clears the pointer', () => {
    const manager = managerWithPlayer();
    manager.handleMouseMove(200, 100);
    manager.reset();

    manager.setCurrentPlayerObjectId(PLAYER_ID);
    manager.handleGameStateUpdate(playerUpdate());
    manager.updateAim(performance.now());
    assertClose(shownAim(manager), 3 * Math.PI / 2);

    manager.handleMouseMove(200, 100);
    manager.updateAim(performance.now());
    assertClose(shownAim(manager), 0);
});

// The centres of the circles drawReticle draws, as the plain shape
const reticleCentres = (manager) => {
    const centres = [];
    const noop = () => {};
    manager.drawReticle({
        save: noop, restore: noop, beginPath: noop, moveTo: noop, lineTo: noop, stroke: noop,
        arc: (x, y) => centres.push([x, y]),
    });
    return centres;
};

test('the reticle is drawn where the mouse is, as high over the place it aims at as a body, only for a player', () => {
    const manager = managerWithPlayer();
    assert.deepEqual(reticleCentres(manager), [], 'pointer has not moved');

    manager.handleMouseMove(200, 150);
    const { x, y } = shownAt(manager, 200, 150);
    assert.deepEqual(reticleCentres(manager), [[x, y - Constants.BODY_HEIGHT_PX]]);

    manager.setCurrentPlayerObjectId('spectator-1');
    assert.deepEqual(reticleCentres(manager), [], 'spectator');
});

test('aim sends are limited to one per 50 ms and end on the last aim', () => {
    const frameMs = 1000 / 60;
    const sent = [];
    let aim = 0;
    let serverAim = 3 * Math.PI / 2;
    let lastSentMs = null;
    const frame = (nowMs) => {
        if (shouldSendAim({ aim, serverAim, alive: true }, { socketOpen: true, nowMs, lastSentMs })) {
            lastSentMs = nowMs;
            serverAim = aim;
            sent.push({ nowMs, aim });
        }
    };

    for (let i = 0; i < 60; i++) {
        aim = i * 0.05;
        frame(i * frameMs);
    }
    assert.ok(sent.length > 10 && sent.length <= 20, `${sent.length} sends in 1 s`);

    for (let i = 60; i < 120; i++) frame(i * frameMs);
    assert.equal(sent.at(-1).aim, aim);
    assert.ok(sent.length <= 21, 'a still pointer sends its aim once');
    for (let i = 1; i < sent.length; i++) {
        assert.ok(sent[i].nowMs - sent[i - 1].nowMs >= 50);
    }
});

test('no send when the server aim matches', () => {
    const sends = (aim, serverAim) =>
        shouldSendAim({ aim, serverAim, alive: true }, { socketOpen: true, nowMs: 1000, lastSentMs: null });

    assert.equal(sends(1, 1), false);
    assert.equal(sends(1, 1.009), false);
    assert.equal(sends(3.139, -3.139), false);
    assert.equal(sends(-Math.PI / 2, 3 * Math.PI / 2), false);
    assert.equal(sends(1, 1.011), true);
    assert.equal(sends(3.1, -3.1), true);
});

test('no send without a live player, a pointer and an open socket', async (t) => {
    const game = await loadGame();
    const logs = ['log', 'warn', 'error'].map(method => t.mock.method(console, method, () => {}));
    const manager = game.gameStateManager;
    let nowMs = 0;
    const sentInAFrame = () => {
        game.socket.sent = [];
        game.animate(nowMs += 1000);
        return game.socket.sent;
    };

    // A rejoining player's aim on the server is not the client's default
    manager.handleGameStateUpdate(playerUpdate({ dir: 1 }));
    assert.deepEqual(sentInAFrame(), [], 'pointer has not moved');

    manager.handleMouseMove(200, 100);
    manager.handleGameStateUpdate(playerUpdate({ dead: true }));
    assert.deepEqual(sentInAFrame(), [], 'dead');
    manager.handleGameStateUpdate(playerUpdate());

    manager.setCurrentPlayerObjectId('spectator-1');
    assert.deepEqual(sentInAFrame(), [], 'spectator');
    manager.setCurrentPlayerObjectId(PLAYER_ID);

    game.socket.readyState = WebSocket.CLOSED;
    assert.deepEqual(sentInAFrame(), [], 'socket closed');
    game.socket.readyState = WebSocket.OPEN;

    logs.forEach(log => assert.equal(log.mock.callCount(), 0));

    // With all of them, the aim goes out, and again after a respawn resets it
    assert.deepEqual(sentInAFrame(), [{ type: 'ClientState', payload: { dir: 0 } }]);
    manager.handleGameStateUpdate(playerUpdate({ dir: 0 }));
    assert.deepEqual(sentInAFrame(), []);
    manager.handleGameStateUpdate(playerUpdate());
    assert.deepEqual(sentInAFrame(), [{ type: 'ClientState', payload: { dir: 0 } }]);
});

test('the game client waits 50 ms between sends', async () => {
    const game = await loadGame();
    game.gameStateManager.handleMouseMove(200, 100);

    // The server has not answered yet, so its aim stays different
    const startMs = 100_000;
    const sentCounts = [0, 20, 49, 50, 70, 100].map((offsetMs) => {
        game.animate(startMs + offsetMs);
        return game.socket.sent.length;
    });
    assert.deepEqual(sentCounts, [1, 1, 1, 2, 2, 3]);
});

test('aim stays on a still mouse when the canvas is resized, and cleanup forgets the mouse', async () => {
    const game = await loadGame();
    let nowMs = 0;
    const frame = () => {
        game.animate(nowMs += 1000);
        return shownAim(game.gameStateManager);
    };
    const canvasAt = (left, top, clientWidth, clientHeight) => ({
        style: {}, clientLeft: 0, clientTop: 0, clientWidth, clientHeight,
        getBoundingClientRect: () => ({ left, top }),
    });
    game.canvasSizeX = 800;
    game.canvasSizeY = 600;

    // The player is at (100, 100) in game coordinates
    game.canvas = canvasAt(0, 0, 800, 600);
    const mouse = overPlace(200, 100);
    game.handleCanvasMouseMove(mouse);
    assertClose(frame(), 0);

    // At twice the size it is over another place of the world, and again on a canvas that has moved
    const at = overPlace(100, 200);
    game.canvas = canvasAt(mouse.clientX - 2 * at.clientX, mouse.clientY - 2 * at.clientY, 1600, 1200);
    assertClose(frame(), Math.PI / 2);
    const left = overPlace(50, 100);
    game.canvas = canvasAt(mouse.clientX - 2 * left.clientX, mouse.clientY - 2 * left.clientY, 1600, 1200);
    assertClose(Math.abs(frame()), Math.PI);

    game.cleanupGame();
    const manager = managerWithPlayer();
    manager.render = () => {};
    game.gameStateManager = manager;
    game.isRunning = true;
    game.canvas = canvasAt(0, 0, 800, 600);
    assertClose(frame(), 3 * Math.PI / 2);
});

test('the system cursor is hidden over the canvas only while the reticle shows', async () => {
    const game = await loadGame();
    const { canvas, gameStateManager: manager } = game;
    let nowMs = 0;
    const cursorAfterFrame = () => {
        game.animate(nowMs += 1000);
        return canvas.style.cursor ?? '';
    };
    assert.equal(cursorAfterFrame(), '', 'pointer has not moved');

    manager.handleMouseMove(200, 100);
    assert.equal(cursorAfterFrame(), 'none');

    manager.setCurrentPlayerObjectId('spectator-1');
    assert.equal(cursorAfterFrame(), '', 'spectator');

    manager.setCurrentPlayerObjectId(PLAYER_ID);
    assert.equal(cursorAfterFrame(), 'none');
    game.cleanupGame();
    assert.equal(canvas.style.cursor, '', 'left the game');
});

// Pointing at a figure aims at where it stands. The browser test is that of AC1.1 in isometric.spec.js

const HERO = { x: 500, y: 500 };
const enemyState = (id, state) => ({ ...heroState(id, { kind: 'skeleton', ...state }), objectType: 'enemy' });

// A game whose hero is at HERO, and in which the mouse is moved by its place on the screen that project() gives
const gameWithEnemies = async (t) => {
    const { game, canvas, padFrame, sent, press } = await loadGameWithInput(t);
    const manager = game.gameStateManager;
    manager.render = () => {};
    const at = ({ x, y }) => ({ clientX: x - manager.camera.x, clientY: y - manager.camera.y });
    return {
        game, manager, padFrame, sent, press,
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

const wayTo = ({ x, y }) => Math.atan2(y - HERO.y, x - HERO.x);
// The place on the ground that a mouse there means by itself
const groundBelow = ({ x, y }) => unproject({ x, y: y + 18 });

// The middle of a box, and the points this far inside of its corners
const pointsIn = ({ left, top, right, bottom }, inset = 0.5) => [
    { x: (left + right) / 2, y: (top + bottom) / 2 },
    ...[left + inset, right - inset].flatMap(x => [top + inset, bottom - inset].map(y => ({ x, y }))),
];

test('AC1.2: the mouse anywhere on the figure of an enemy aims at where that is drawn, and so does a click', async (t) => {
    const { update, boxOf, point, aim, click } = await gameWithEnemies(t);
    for (const kind of ['skeleton', 'brute', 'warden']) for (let i = 0; i < 8; i++) for (const distance of [50, 100, 200, 300]) {
        const dir = i * Math.PI / 4;
        const place = { x: HERO.x + distance * Math.cos(dir), y: HERO.y + distance * Math.sin(dir) };
        update({}, enemyState('bones', { ...place, kind }));
        for (const mouse of pointsIn(boxOf('bones'))) {
            const message = `${kind} ${i} at ${distance}, the mouse at ${JSON.stringify(mouse)}`;
            point(mouse);
            assert.ok(Math.abs(wrapAngle(aim() - dir)) < 0.01, message);
            const { payload } = click(mouse);
            assert.ok(Math.abs(wrapAngle(wayTo(payload) - dir)) < 0.01, `a click on ${message}`);
            assert.ok(Math.abs(payload.height - (project(place).y - mouse.y)) < 1e-6, `the height of ${message}`);
        }
    }
});

test('an enemy that walks is aimed at where it is drawn, ahead of its last update', async (t) => {
    const { manager, update, point, game } = await gameWithEnemies(t);
    update({}, enemyState('bones', { x: 600, y: 400, dx: 100 }));
    const { lastUpdateFromServer } = manager.gameObjects.bones.clientState;
    const drawn = { x: 620, y: 400 };
    const { x, y } = project(drawn);
    point({ x, y: y - 32 });
    game.updateAim(lastUpdateFromServer + 200);
    assertClose(manager.getAimState().aim, wayTo(drawn));
});

test('AC1.3: of two figures under the mouse the one that is drawn over the other is aimed at', async (t) => {
    const { update, boxOf, point, aim, click } = await gameWithEnemies(t);
    const [back, front] = [{ x: 640, y: 420 }, { x: 650, y: 430 }];
    for (const isFrontFirst of [true, false]) {
        const states = [enemyState('back', back), enemyState('front', front)];
        update({}, ...(isFrontFirst ? states.reverse() : states));
        const [behind, before] = [boxOf('back'), boxOf('front')];
        // In both, and then where only the one behind shows
        const both = { x: (before.left + before.right) / 2, y: before.top + 2 };
        assert.ok(both.y < behind.bottom && both.y > behind.top && both.x > behind.left && both.x < behind.right);
        point(both);
        assertClose(aim(), wayTo(front));
        assertClose(wayTo(click(both).payload), wayTo(front));
        point({ x: both.x, y: before.top - 2 });
        assertClose(aim(), wayTo(back));
    }
});

test('AC1.4: beside a figure, or on a hero, a dead enemy or an item, the aim is the ground below the mouse', async (t) => {
    const { update, boxOf, point, aim, click } = await gameWithEnemies(t);
    const place = { x: 620, y: 420 };
    const assertGround = (mouse, message) => {
        const ground = groundBelow(mouse);
        point(mouse);
        assertClose(aim(), wayTo(ground));
        assert.deepEqual(click(mouse), attackMessage(ground), message);
    };
    update({}, enemyState('bones', place));
    const box = boxOf('bones');
    const [x, y] = [(box.left + box.right) / 2, (box.top + box.bottom) / 2];
    for (const mouse of [{ x: box.left - 1, y }, { x: box.right + 1, y }, { x, y: box.top - 1 }, { x, y: box.bottom + 1 }]) {
        assertGround(mouse, `beside it at ${JSON.stringify(mouse)}`);
    }
    const head = { x, y: box.top + 2 };
    const item = { id: 'bow-1', objectType: 'item', kind: 'bow', ...place, own: '' };
    for (const other of [heroState('ben', place), enemyState('bones', { ...place, dead: true, h: 0 }), item, boltState('bolt-1', place)]) {
        update({}, other);
        for (const mouse of [head, { x, y }, { x, y: box.bottom - 2 }]) assertGround(mouse, `on ${other.id}`);
    }
});

test('AC1.4: a controller aims, strikes and uses skills as before, also with its reticle on an enemy', async (t) => {
    const { manager, update, boxOf, point, aim, padFrame, sent } = await gameWithEnemies(t);
    const dir = 0.3;
    const learned = { wpn: 'bow', eq: 'bow-1', skills: 'heavy:1', bar: 'heavy,,,' };
    const bow = { id: 'bow-1', objectType: 'item', kind: 'bow', ...HERO, own: PLAYER_ID };
    // Its reticle is on the figure, beside the middle
    update(learned, bow, enemyState('bones', { x: HERO.x + 120 * Math.cos(dir) + 4, y: HERO.y + 120 * Math.sin(dir) - 8 }));
    point(pointsIn(boxOf('bones'))[1]);
    aim();
    padFrame({});
    sent();
    padFrame({ axes: aimStick(dir), buttons: { 7: 1 } });
    assertClose(manager.getAimState().aim, dir);
    assert.deepEqual(sent().filter(({ type }) => type === 'Click'), [padAttack(dir, HERO)]);
    padFrame({ axes: aimStick(dir), buttons: { 0: 1 } });
    assert.deepEqual(sent().filter(({ type }) => type === 'Action'), [skillMessage('heavy')]);
});

test('AC1.5: the aim follows an enemy that walks under a still mouse, at most every 50 ms, and the reticle stays', async (t) => {
    const { game, manager, update, point, sent } = await gameWithEnemies(t);
    // Straight to the right on the screen, through the mouse
    update({}, enemyState('bones', { x: 600, y: 400, dx: 70, dy: -70 }));
    const { lastUpdateFromServer: startMs } = manager.gameObjects.bones.clientState;
    const start = project({ x: 600, y: 400 });
    const mouse = { x: start.x + 10, y: start.y - 30 };
    point(mouse);
    sent();
    const sends = [];
    const frames = { on: 0, off: 0 };
    for (let ms = 0; ms <= 600; ms += 10) {
        game.animate(startMs + ms);
        const drawn = { x: 600 + 0.07 * ms, y: 400 - 0.07 * ms };
        const isOn = Math.abs(project(drawn).x - mouse.x) <= 16;
        frames[isOn ? 'on' : 'off']++;
        const aim = wayTo(isOn ? drawn : groundBelow(mouse));
        assertClose(manager.getAimState().aim, aim);
        const [[x, y]] = reticleCentres(manager);
        assertClose(x, mouse.x - manager.camera.x);
        assertClose(y, mouse.y - manager.camera.y);
        for (const { type, payload } of sent()) {
            assert.equal(type, 'ClientState');
            assertClose(payload.dir, aim);
            sends.push(ms);
        }
    }
    assert.ok(frames.on > 20 && frames.off > 10, JSON.stringify(frames));
    assert.ok(sends.length > 5);
    sends.slice(1).forEach((ms, i) => assert.ok(ms - sends[i] >= 50, `sent at ${sends}`));
});

test('a roll without keys and the guard take the aim at an enemy under the mouse', async (t) => {
    const { update, boxOf, point, press, raiseGuard, sent } = await gameWithEnemies(t);
    const place = { x: 620, y: 420 };
    update({}, enemyState('bones', place));
    const { left, right, top } = boxOf('bones');
    const head = { x: (left + right) / 2, y: top + 2 };
    assert.ok(Math.abs(wrapAngle(wayTo(groundBelow(head)) - wayTo(place))) > 0.05, 'the ground below the mouse is another way');
    point(head);
    sent();
    press(' ');
    const [roll] = sent().filter(({ type }) => type === 'Action');
    assert.equal(roll.payload.type, 'dodge');
    assertClose(wrapAngle(roll.payload.direction - wayTo(place) - Math.PI), 0);
    raiseGuard(head);
    const [aim, guard] = sent();
    assert.equal(aim.type, 'ClientState');
    assertClose(aim.payload.dir, wayTo(place));
    assert.deepEqual(guard, guardMessage(true));
});

// The page sends the height of the mouse as it is, and the server limits it
test('a skill goes out with the height of the mouse on an enemy, and without one beside it', async (t) => {
    const { update, boxOf, point, press, sent } = await gameWithEnemies(t);
    const bow = { id: 'bow-1', objectType: 'item', kind: 'bow', ...HERO, own: PLAYER_ID };
    const place = { x: 620, y: 420 };
    update({ wpn: 'bow', eq: 'bow-1', skills: 'heavy:1,volley:1', bar: 'heavy,volley,,' }, bow, enemyState('bones', place));
    const { left, right, top, bottom } = boxOf('bones');
    const x = (left + right) / 2;
    const used = (key) => {
        sent();
        press(key);
        return sent().filter(({ type }) => type === 'Action');
    };
    sent();
    press('1');
    assert.deepEqual(sent().filter(({ type }) => type === 'Action'), [skillMessage('heavy')], 'before the mouse has moved');
    point({ x, y: bottom - 30 });
    assert.deepEqual(used('1'), [skillMessage('heavy', 30)]);
    point({ x, y: bottom - 3 });
    assert.deepEqual(used('2'), [skillMessage('volley', 3)]);
    point({ x, y: top - 1 });
    assert.deepEqual(used('1'), [skillMessage('heavy')]);
});
