import assert from 'node:assert/strict';
import { test } from 'node:test';

import { wrapAngle } from '../public/Aim.js';
import { project } from '../public/Camera.js';
import { turnWalkKeys } from '../public/WalkKeys.js';
import { fakePad, heroState } from './fake-browser.mjs';
import {
    aimMessage, aimStick, assertSameAngle, attackMessage, dodgeMessage, enemyState, gameWithEnemies, guardMessage, HERO, keyMessage, loadGameWithInput, managerWithPlayer, overPlace, padAttack, skillMessage, TURNED_KEYS, walkMessages,
    chooseMessage, loadGameWithMaren, MAREN, PLAYER_ID, playerUpdate, talkMessage, talkOf,
} from './fake-game.mjs';

// AC2.4 and AC2.7: Space rolls, and does not strike
test('space is sent as one roll and never as a key', async (t) => {
    const { press, release, sent } = await loadGameWithInput(t);

    assert.equal(press(' '), true, 'does not scroll the page');
    assert.equal(press(' ', { repeat: true }), true, 'nor while it repeats');
    press(' ', { repeat: true });
    // Backwards from straight up, where the hero looks
    assert.deepEqual(sent(), [dodgeMessage(wrapAngle(UP + Math.PI))]);

    assert.equal(release(' '), true, 'does not press a focused button');
    release(' ');
    assert.deepEqual(sent(), []);
    press(' ');
    assert.equal(sent().length, 1, 'a new press counts again');
});

// AC2.4
test('a roll goes where the held keys walk, and without any away from the aim', async (t) => {
    const { game, press, release, padFrame, sent } = await loadGameWithInput(t);
    const [right, down, left, up] = [0, Math.PI / 2, Math.PI, -Math.PI / 2];
    // On the ground, where the hero of the held keys walks on the screen
    const eighth = Math.PI / 4;
    // The direction of the one roll that is sent
    const rolled = (message) => {
        const rolls = sent().filter(({ type }) => type === 'Action');
        assert.equal(rolls.length, 1, message);
        assert.equal(rolls[0].payload.type, 'dodge', message);
        return rolls[0].payload.direction;
    };
    for (const [keys, direction] of [
        ['d', -eighth], ['s', eighth], ['a', 3 * eighth], ['w', -3 * eighth], ['ds', right], ['wa', left],
        ['wd', up], ['sa', down], ['ad', -eighth], ['da', 3 * eighth], ['wsd', right], ['swd', up],
    ]) {
        [...keys].forEach(key => press(key));
        press(' ');
        assertSameAngle(rolled(keys), direction, `with ${keys} held`);
        [...keys].forEach(key => release(key));
        release(' ');
    }

    // The player is at (100, 100). No frame between the move of the mouse and the press
    for (const [x, y, away] of [[200, 100, left], [100, 200, up], [0, 0, Math.PI / 4]]) {
        game.handleCanvasMouseMove(overPlace(x, y));
        press(' ');
        assertSameAngle(rolled('the mouse'), away, `away from (${x}, ${y})`);
    }

    padFrame({});
    padFrame({ axes: { 0: 1, ...aimStick(up) }, buttons: { 1: 1 } });
    assertSameAngle(rolled('B with the stick'), -eighth, 'where the left stick walks');
    padFrame({ axes: aimStick(up) });
    padFrame({ axes: aimStick(up), buttons: { 1: 1 } });
    assertSameAngle(rolled('B without the stick'), down, 'away from the right stick');
});

test('the dead and spectators do not roll', async (t) => {
    const { game, press, padFrame, sent } = await loadGameWithInput(t);
    const tryIt = () => {
        press(' ');
        [{}, { buttons: { 1: 1 } }].forEach(held => padFrame(held));
        return sent().filter(({ type }) => type === 'Action');
    };
    assert.equal(tryIt().length, 2);
    game.gameStateManager.handleGameStateUpdate(playerUpdate({ dead: true }));
    assert.deepEqual(tryIt(), []);
    game.gameStateManager.handleGameStateUpdate(playerUpdate());
    game.gameStateManager.setCurrentPlayerObjectId('spectator-1');
    assert.deepEqual(tryIt(), []);
});

test('the stamina bar flashes when a press finds none', async (t) => {
    const { game, press, padFrame, mouse } = await loadGameWithInput(t);
    const hero = () => game.gameStateManager.gameObjects[PLAYER_ID];
    const presses = {
        'a click': () => game.handleCanvasMouseDown({ ...overPlace(200, 100), button: 0, target: game.canvas }),
        space: () => press(' '),
        'a skill': () => press('1'),
        'a right click': () => ['mousedown', 'mouseup'].forEach(type => mouse(type, 2)),
        ...Object.fromEntries([['B', 1], ['X', 2], ['A', 0], ['LT', 6], ['RT', 7]].map(([name, button]) => (
            [name, () => [{}, { buttons: { [button]: 1 } }, {}].forEach(held => padFrame(held))]))),
    };
    for (const [name, pressIt] of Object.entries(presses)) {
        for (const [state, flashes] of [[{ st: 0 }, true], [{ st: 1 }, false], [{ st: 0, dead: true }, false]]) {
            game.gameStateManager.handleGameStateUpdate(playerUpdate({ skills: 'bash:1', bar: 'bash,,,', ...state }));
            hero().staminaFlashStartMs = null;
            pressIt();
            assert.equal(hero().isStaminaFlashing(performance.now()), flashes, `${name} with ${JSON.stringify(state)}`);
        }
    }
    game.gameStateManager.handleGameStateUpdate(playerUpdate({ st: 0 }));
    hero().staminaFlashStartMs = null;
    press('d');
    assert.equal(hero().isStaminaFlashing(performance.now()), false, 'to walk costs nothing');
});

// AC2.5 of mana
test('the mana bar flashes when there is too little for a spell, which the page sends all the same', async (t) => {
    const { game, press, sent } = await loadGameWithInput(t);
    const hero = () => game.gameStateManager.gameObjects[PLAYER_ID];
    for (const [state, flashes, staminaFlashes] of [
        [{ mp: 11 }, true, false], [{ mp: 12 }, false, false], [{ mp: 11, attrs: 'int:34' }, false, false], [{ mp: 100, st: 0 }, false, false],
        [{ mp: 0, bar: 'bash,,,' }, false, false], [{ mp: 0, st: 0, bar: 'bash,,,' }, false, true],
    ]) {
        game.gameStateManager.handleGameStateUpdate(playerUpdate({ skills: 'firebolt:1,bash:1', bar: 'firebolt,,,', ...state }));
        [hero().manaFlashStartMs, hero().staminaFlashStartMs] = [null, null];
        sent();
        press('1');
        const now = performance.now();
        assert.deepEqual([hero().isManaFlashing(now), hero().isStaminaFlashing(now)], [flashes, staminaFlashes], JSON.stringify(state));
        assert.equal(sent().filter(({ payload }) => payload.type === 'skill').length, 1);
    }
});

// AC2.1 and AC2.2 of the active skills, and AC2.1 of the slots
test('the keys 1 to 4 use the skills in the slots of the hero with the weapon that it has or was asked for', async (t) => {
    const { game, press, sent } = await loadGameWithInput(t);
    const bow = { id: 'bow-1', objectType: 'item', kind: 'bow', x: 0, y: 0, own: PLAYER_ID };
    const update = (state) => {
        const { objectStates } = playerUpdate(state);
        game.gameStateManager.handleGameStateUpdate({ objectStates: { ...objectStates, 'bow-1': bow } });
        sent();
    };
    const used = () => ['1', '2', '3', '4', '5'].flatMap(key => {
        press(key);
        return sent().filter(({ type }) => type === 'Action').map(({ payload }) => `${key} ${payload.type} ${payload.target}`);
    });
    update({});
    assert.deepEqual(used(), [], 'nothing learned');
    const skills = 'edge:1,bash:1,whirl:2,heavy:1,challenge:1';
    update({ skills });
    assert.deepEqual(used(), [], 'nothing in a slot');
    update({ skills, bar: ',heavy,challenge,bash' });
    assert.deepEqual(used(), ['3 skill challenge', '4 skill bash'], 'in other slots');
    update({ skills, wpn: 'bow', eq: 'bow-1', bar: ',heavy,challenge,bash' });
    assert.deepEqual(used(), ['2 skill heavy', '3 skill challenge'], 'with a bow');
    const bar = 'bash,whirl,heavy,';
    update({ skills, bar });
    assert.deepEqual(used(), ['1 skill bash', '2 skill whirl']);
    update({ skills, bar, cd: 'bash:99999999999999' });
    assert.deepEqual(used(), ['1 skill bash', '2 skill whirl'], 'the server decides in a cooldown');
    update({ skills, bar, dead: true });
    assert.deepEqual(used(), []);

    // Held down, with a modifier, and in a field
    update({ skills, bar });
    press('1', { repeat: true });
    press('1', { ctrlKey: true });
    press('1', { metaKey: true });
    press('1', { target: { closest: () => ({}) } });
    assert.deepEqual(sent(), []);

    // Right after a change of weapon, before the server has answered, and after it has
    press('q');
    assert.deepEqual(sent().map(({ payload }) => payload), [{ type: 'equip', target: 'bow-1' }]);
    assert.deepEqual(used(), ['3 skill heavy']);
    update({ skills, bar, wpn: 'bow', eq: 'bow-1' });
    assert.deepEqual(used(), ['3 skill heavy']);

    // The newest aim goes first
    update({ skills, bar });
    game.wantedWeapon = null;
    game.handleCanvasMouseMove(overPlace(200, 100));
    press('1');
    assert.deepEqual(sent(), [aimMessage(0), skillMessage('bash')]);
});

test('movement keys are sent in either case, and no other key is', async (t) => {
    const { press, release, sent } = await loadGameWithInput(t);

    assert.equal(press('d'), false);
    press('d', { repeat: true });
    release('D');
    press('Enter');
    release('Enter');
    assert.deepEqual(sent(), [...walkMessages('D', true), ...walkMessages('D', false)]);
});

test('losing focus releases the held keys', async (t) => {
    const { press, release, blur, sent } = await loadGameWithInput(t);
    press('d');
    press('w');
    sent();

    blur();
    assert.deepEqual(sent(), walkMessages('DW', false));

    release('d');
    release('w');
    blur();
    assert.deepEqual(sent(), []);

    press('d');
    assert.deepEqual(sent(), [...walkMessages('D', true)], 'a new press counts again');
});

test('keys belong to the page once the canvas is gone', async (t) => {
    const { canvas, press, sent } = await loadGameWithInput(t);
    canvas.isConnected = false;
    assert.equal(press(' '), false);
    press('d');
    assert.deepEqual(sent(), []);
});

test('keys typed into a text field of the game page are not sent, and space is typed', async (t) => {
    const { press, release, sent } = await loadGameWithInput(t);
    // A text field matches the selector of fields that take text, another control does not
    const textField = { closest: (selector) => (selector === 'input, textarea' ? {} : null) };
    const button = { closest: () => null };

    assert.equal(press(' ', { target: textField }), false, 'the space is typed');
    press('d', { target: textField });
    release('d', { target: textField });
    release(' ', { target: textField });
    assert.deepEqual(sent(), []);

    press('d', { target: button });
    assert.deepEqual(sent(), [...walkMessages('D', true)], 'a button does not take the key');
});

// The server accepts the player again, as after a dropped connection
const receiveRejoin = (game) => game.handleMessage({
    data: JSON.stringify({ type: 'RejoinGameResponse', payload: { success: true, playerId: PLAYER_ID } }),
});

test('a rejoin presses the held move keys again', async (t) => {
    const { game, press, release, sent } = await loadGameWithInput(t);
    const rejoin = () => {
        receiveRejoin(game);
        return sent();
    };

    ['d', 's', ' '].forEach(key => press(key));
    sent();
    assert.deepEqual(rejoin(), walkMessages('DS', true), 'Space acts when pressed');
    ['w', 'a'].forEach(key => press(key));
    release('s');
    sent();
    assert.deepEqual(rejoin(), walkMessages('AW', true), 'of two opposite ones the last pressed');
    release('d');
    press('d');
    sent();
    assert.deepEqual(rejoin(), walkMessages('DW', true));

    ['w', 'a', 'd'].forEach(key => release(key));
    sent();
    assert.deepEqual(rejoin(), [], 'Space alone sends nothing');
});

const receive = (game, payload) => game.handleMessage({ data: JSON.stringify({ type: 'GameState', payload }) });

test('a key held on both devices is released once', async (t) => {
    const { press, release, padFrame, sent } = await loadGameWithInput(t);
    const held = { axes: { 0: 1 } };
    padFrame({});

    press('d');
    padFrame(held);
    assert.deepEqual(sent(), [...walkMessages('D', true)], 'pressed once');
    release('d');
    assert.deepEqual(sent(), []);
    padFrame({});
    assert.deepEqual(sent(), [...walkMessages('D', false)]);

    padFrame(held);
    press('d');
    padFrame({});
    assert.deepEqual(sent(), [...walkMessages('D', true)]);
    release('d');
    assert.deepEqual(sent(), [...walkMessages('D', false)]);
});

test('a pad attack with a key sends the direction or the newest aim first', async (t) => {
    const { padFrame, sent } = await loadGameWithInput(t);
    padFrame({}, 1000);

    padFrame({ axes: { 0: 1 }, buttons: { 2: 1 } }, 1010);
    assert.deepEqual(sent(), [...walkMessages('D', true), keyMessage('SPACE', true)]);
    padFrame({}, 1020);
    sent();

    padFrame({ axes: { 1: -1 }, buttons: { 2: 1 } }, 1030);
    assert.deepEqual(sent(), [...walkMessages('W', true), keyMessage('SPACE', true)], 'the stick up');
    padFrame({}, 1040);
    sent();

    padFrame({ axes: aimStick(0) }, 1100);
    assert.deepEqual(sent(), [aimMessage(0)]);
    // Sooner after that than the aim is sent without an attack
    padFrame({ axes: aimStick(Math.PI / 2) }, 1110);
    assert.deepEqual(sent(), []);
    padFrame({ axes: aimStick(Math.PI), buttons: { 2: 1 } }, 1120);
    assert.deepEqual(sent(), [aimMessage(Math.PI), keyMessage('SPACE', true)]);
    padFrame({ axes: aimStick(0), buttons: { 2: 1 } }, 1130);
    assert.deepEqual(sent(), [], 'only the press of an attack skips the wait');

    // The server's last state predates the last aim sent: it still shows straight up
    padFrame({}, 1130);
    sent();
    padFrame({ axes: aimStick(UP), buttons: { 2: 1 } }, 1140);
    const [aim, attack] = sent();
    assertSameAngle(aim.payload.dir, UP, 'the aim');
    assert.deepEqual(attack, keyMessage('SPACE', true));
});

test('the changes of one frame go out in order', async (t) => {
    const { padFrame, sent } = await loadGameWithInput(t);
    padFrame({}, 1000);
    padFrame({ axes: { 0: -1 } }, 1010);
    sent();

    padFrame({ axes: { 0: 1, 1: 1, ...aimStick(0) }, buttons: { 2: 1, 7: 1, 12: 1 } }, 1020);
    assert.deepEqual(sent(), [
        // From the left to the right and, of the stick down and the D-pad up, the later one in the order of the keys, up
        aimMessage(0), keyMessage('A', false), keyMessage('S', false), keyMessage('W', true), keyMessage('SPACE', true), padAttack(0),
    ]);
});

test('a rejoin presses the held pad direction again', async (t) => {
    const { game, press, padFrame, sent } = await loadGameWithInput(t);
    const rejoin = () => {
        receiveRejoin(game);
        return sent();
    };
    padFrame({});
    padFrame({ axes: { 0: 1, 1: 1 }, buttons: { 2: 1 } });
    sent();
    assert.deepEqual(rejoin(), walkMessages('DS', true), 'SPACE acts when pressed, not while held');

    press('d');
    assert.deepEqual(rejoin(), walkMessages('DS', true), 'once for both devices');
});

test('a pad without a player or canvas sends nothing', async (t) => {
    const { game, canvas, padFrame, sent } = await loadGameWithInput(t);
    const everything = { axes: { 0: 1, 1: 1, 2: 1 }, buttons: { 0: 1, 2: 1, 6: 1, 7: 1 } };
    const sentByPad = () => {
        [{}, everything, {}].forEach(held => padFrame(held));
        return sent();
    };
    sent();

    game.gameStateManager.setCurrentPlayerObjectId('spectator-1');
    assert.deepEqual(sentByPad(), [], 'spectator');
    game.gameStateManager.setCurrentPlayerObjectId(PLAYER_ID);
    canvas.isConnected = false;
    assert.deepEqual(sentByPad(), [], "after the browser's Back button");

    canvas.isConnected = true;
    assert.notDeepEqual(sentByPad(), [], 'in the game');
    padFrame({ axes: { 0: 1 } });
    sent();
    canvas.isConnected = false;
    padFrame({ axes: { 0: 1 } });
    assert.deepEqual(sent(), [...walkMessages('D', false)], 'leaving the page stops a walk, as a key-up does');

    game.cleanupGame();
    assert.deepEqual(sentByPad(), [], 'lobby');
});

test('a pad held as a game ends does nothing in the next one', async (t) => {
    const { game, canvas, padFrame, sent } = await loadGameWithInput(t);
    const held = { axes: aimStick(1), buttons: { 7: 1 } };
    padFrame({});
    padFrame(held);
    game.cleanupGame();
    sent();

    game.initGame(canvas, 'room-2', PLAYER_ID, 'token', 800, 600);
    padFrame(held);
    assert.deepEqual(sent(), [], 'before the player exists');
    const { gameObjects } = managerWithPlayer();
    game.gameStateManager.gameObjects = gameObjects;
    game.gameStateManager.setCurrentPlayerObjectId(PLAYER_ID);
    padFrame(held);
    padFrame({}, performance.now() + 1000); // not held back by the limit on aim sends
    assert.deepEqual(sent(), [], 'no aim, click or key of the last game');
});

test('a pad attack goes along the aim, wherever the player is', async (t) => {
    const { game, padFrame, sent } = await loadGameWithInput(t);
    padFrame({});

    for (const position of [{ x: 100, y: 100 }, { x: 0, y: 0 }, { x: 799, y: 599 }]) {
        game.gameStateManager.handleGameStateUpdate(playerUpdate(position));
        for (const aim of [0, 1, Math.PI / 2, -2.5]) {
            padFrame({ axes: aimStick(aim), buttons: { 7: 1 } });
            const [{ payload }] = sent().filter(({ type }) => type === 'Click');
            const expected = padAttack(aim, position).payload;
            assert.ok(Math.hypot(payload.x - expected.x, payload.y - expected.y) < 1e-6, JSON.stringify({ position, aim, payload }));
            padFrame({ axes: aimStick(aim) });
            assert.deepEqual(sent().filter(({ type }) => type === 'Click'), [], 'the release does nothing');
        }
    }
});

test('the last device used aims', async (t) => {
    const { game, padFrame } = await loadGameWithInput(t);
    const moveMouse = (x, y) => game.handleCanvasMouseMove(overPlace(x, y));
    const assertAim = (expected, message) =>
        assertSameAngle(game.gameStateManager.gameObjects[PLAYER_ID].interpDirection(), expected, message);
    const tap = (held) => {
        padFrame(held);
        padFrame({});
    };

    // A player that rejoined, so the server does not aim it straight up
    game.gameStateManager.handleGameStateUpdate(playerUpdate({ dir: 2 }));
    padFrame({});
    tap({ buttons: { 0: 1 } });
    assertAim(2, 'a button before any aim keeps the aim the server has');

    moveMouse(200, 100);
    padFrame({});
    assertAim(0, 'mouse moved');
    tap({ axes: aimStick(1) });
    assertAim(1, 'right stick');
    moveMouse(200, 100);
    padFrame({});
    assertAim(1, 'an event without a movement');
    moveMouse(100, 200);
    padFrame({});
    assertAim(Math.PI / 2, 'mouse moved again');

    // The player leaves the mouse's line, so only the mouse would turn the aim
    for (const buttons of [{ 0: 1 }, { 3: 1 }, { 7: 1 }]) {
        moveMouse(100, 201);
        moveMouse(100, 200);
        padFrame({});
        tap({ buttons });
        game.gameStateManager.handleGameStateUpdate(playerUpdate({ x: 300 }));
        padFrame({});
        assertAim(Math.PI / 2, 'a button does not turn the aim');
        game.gameStateManager.handleGameStateUpdate(playerUpdate());
    }

    game.handleCanvasMouseDown({ ...overPlace(100, 0), button: 0, target: game.canvas });
    padFrame({});
    assertAim(-Math.PI / 2, 'mouse button');
    tap({ axes: { 0: 1 } });
    moveMouse(0, 100);
    tap({ axes: { 0: 1 } });
    assertAim(Math.PI, 'walking with the pad leaves the aim to the mouse');
});

test('a pad aim keeps the send rules', async (t) => {
    const { game, padFrame, sent } = await loadGameWithInput(t);
    const startMs = 1000;
    padFrame({}, startMs - 100);
    const sentAt = [0, 20, 49, 50, 70, 100].filter((offsetMs, i) => {
        padFrame({ axes: aimStick(i * 0.1) }, startMs + offsetMs);
        return sent().length > 0;
    });
    assert.deepEqual(sentAt, [0, 50, 100]);

    game.gameStateManager.handleGameStateUpdate(playerUpdate({ dir: 0.5 }));
    padFrame({}, startMs + 200);
    assert.deepEqual(sent(), [], 'the server has it');
    game.gameStateManager.handleGameStateUpdate(playerUpdate({ dead: true }));
    padFrame({}, startMs + 300);
    assert.deepEqual(sent(), [], 'dead');
    game.gameStateManager.handleGameStateUpdate(playerUpdate());
    padFrame({}, startMs + 400);
    assert.deepEqual(sent(), [aimMessage(0.5)], 'a respawn resets it');
});

const walkAndAttack = { axes: { 0: 1, 1: 1 }, buttons: { 7: 1 } };
const lostWhileWalking = walkMessages('DS', false);
const UP = 3 * Math.PI / 2; // where the server aims the player

test('a lost pad releases its keys', async (t) => {
    const { padFrame, sent } = await loadGameWithInput(t);
    const losses = [
        null,
        { ...walkAndAttack, connected: false },
        { ...walkAndAttack, index: 1 }, // another pad is the first one now
    ];
    for (const loss of losses) {
        padFrame({});
        padFrame(walkAndAttack);
        assert.deepEqual(sent(), [...walkMessages('DS', true), padAttack(UP)]);
        padFrame(loss);
        assert.deepEqual(sent(), lostWhileWalking);
        padFrame(loss);
        padFrame(null);
        assert.deepEqual(sent(), []);
    }
});

test('a pad is ignored without focus', async (t) => {
    const { blur, focus, padFrame, sent } = await loadGameWithInput(t);
    padFrame({});
    padFrame(walkAndAttack);
    sent();

    blur();
    assert.deepEqual(sent(), lostWhileWalking);
    [walkAndAttack, {}, { axes: { 0: -1, 2: 1 }, buttons: { 2: 1, 7: 1 } }, {}].forEach(held => padFrame(held));
    assert.deepEqual(sent(), []);

    focus();
    padFrame({});
    padFrame({ buttons: { 12: 1 } });
    assert.deepEqual(sent(), [...walkMessages('W', true)]);
});

test('a held control counts after its release', async (t) => {
    const { blur, focus, padFrame, sent } = await loadGameWithInput(t);
    const held = { axes: { 0: 1, ...aimStick(0) }, buttons: { 7: 1, 12: 1 } };
    const interruptions = {
        'the press that makes the browser report the pad': () => {},
        'focus lost': () => {
            blur();
            padFrame(held);
            focus();
        },
        'pad lost': () => padFrame(null),
    };
    for (const [name, interrupt] of Object.entries(interruptions)) {
        interrupt();
        sent();
        padFrame(held);
        padFrame(held);
        assert.deepEqual(sent(), [], name);
        padFrame({});
        assert.deepEqual(sent(), [], `${name}, released`);
        padFrame(held);
        assert.deepEqual(sent().filter(({ type }) => type !== 'ClientState'),
            [...walkMessages('DW', true), padAttack(0)], `${name}, pressed again`);
    }
});

test('no usable pad changes nothing', async (t) => {
    const { game, press, release, padFrame, sent } = await loadGameWithInput(t);
    const withoutStandardMapping = (pressed) => fakePad({ mapping: '', buttons: { 12: pressed } });
    let frame = 0;
    const browsers = {
        'no Gamepad API': undefined,
        'reading throws': () => { throw new DOMException('not allowed', 'SecurityError'); },
        'no pad': () => [null, null, null, null],
        'no standard mapping': () => [withoutStandardMapping(frame % 2)],
    };
    for (const [name, getGamepads] of Object.entries(browsers)) {
        // The server has the aim of the last browser still
        game.gameStateManager.handleGameStateUpdate(playerUpdate());
        game.lastAimSentMs = null;
        navigator.getGamepads = getGamepads;
        const animate = () => game.animate(++frame * 1000);
        animate();
        animate();
        sent();

        game.handleCanvasMouseMove(overPlace(100, 200 + frame));
        animate();
        press('d');
        game.handleCanvasMouseDown({ ...overPlace(200, 100), button: 0, target: game.canvas });
        game.handleCanvasMouseDown({ ...overPlace(200, 100), button: 2, target: {} });
        release('d');
        assert.deepEqual(sent(), [
            aimMessage(Math.PI / 2), ...walkMessages('D', true),
            attackMessage({ x: 200, y: 100 }), ...walkMessages('D', false),
        ], name);
    }

    // One without the standard mapping does not hide a usable one behind it
    const usable = (buttons) => () => [withoutStandardMapping(1), fakePad({ index: 1, buttons })];
    navigator.getGamepads = usable({});
    game.animate(100_000);
    sent();
    navigator.getGamepads = usable({ 12: 1 });
    game.animate(101_000);
    assert.deepEqual(sent().filter(({ type }) => type === 'Key'), [...walkMessages('W', true)]);
    padFrame(null);
});

test('a pad press unlocks the sound', async (t) => {
    const { game, padFrame } = await loadGameWithInput(t);
    const unlock = t.mock.method(game.gameStateManager.sounds, 'unlock', () => {});
    padFrame({});
    padFrame({ axes: { 0: 1 } });
    assert.equal(unlock.mock.callCount(), 0, 'browsers do not count a stick');
    padFrame({ buttons: { 3: 1 } });
    padFrame({ buttons: { 3: 1 } });
    assert.equal(unlock.mock.callCount(), 1);
});

// AC1.7 of the guard
test('the right mouse button and LT hold the guard, while either is held', async (t) => {
    const { mouse, padFrame, sent } = await loadGameWithInput(t);
    const LT = { buttons: { 6: 1 } };
    padFrame({});
    sent();

    // Straight to the right of the hero, without a frame between the move and the press
    mouse('mousedown', 2);
    assert.deepEqual(sent(), [aimMessage(0), guardMessage(true)], 'the newest aim goes first');
    mouse('mouseup', 0);
    mouse('mouseup', 1);
    assert.deepEqual(sent(), [], 'another button');
    mouse('mouseup', 2, { target: null });
    assert.deepEqual(sent(), [guardMessage(false)], 'let go somewhere else');
    mouse('mouseup', 2);
    assert.deepEqual(sent(), []);

    for (const [first, second, letGoFirst, letGoSecond] of [
        [() => mouse('mousedown', 2), () => padFrame(LT), () => mouse('mouseup', 2), () => padFrame({})],
        [() => padFrame(LT), () => mouse('mousedown', 2), () => padFrame({}), () => mouse('mouseup', 2)],
    ]) {
        const guards = () => sent().filter(({ type }) => type === 'Action');
        first();
        assert.deepEqual(guards(), [guardMessage(true)]);
        second();
        // The server ignores it, unless a blow has broken the guard
        assert.deepEqual(guards(), [guardMessage(true)]);
        letGoFirst();
        assert.deepEqual(guards(), [], 'the other one still holds it');
        letGoSecond();
        assert.deepEqual(guards(), [guardMessage(false)]);
    }

    padFrame({ axes: aimStick(1), buttons: { 6: 1 } });
    assert.deepEqual(sent(), [aimMessage(1), guardMessage(true)], 'where the stick has just been pushed');
});

test('the guard goes up only on the canvas, and down without focus or a controller', async (t) => {
    const { game, mouse, padFrame, blur, focus, sent } = await loadGameWithInput(t);
    const guards = () => sent().filter(({ type }) => type === 'Action');
    mouse('mousedown', 2, { target: { closest: (selector) => (selector === 'dialog' ? {} : null) } });
    mouse('mousedown', 2, { target: {} });
    mouse('mouseup', 2);
    assert.deepEqual(guards(), []);

    mouse('mousedown', 2);
    blur();
    assert.deepEqual(guards(), [guardMessage(true), guardMessage(false)]);
    mouse('mouseup', 2);
    assert.deepEqual(guards(), []);
    focus();

    padFrame({});
    padFrame({ buttons: { 6: 1 } });
    padFrame(null);
    assert.deepEqual(guards(), [guardMessage(true), guardMessage(false)]);

    // Without a living hero there is nothing to raise
    game.gameStateManager.handleGameStateUpdate(playerUpdate({ dead: true }));
    mouse('mousedown', 2);
    assert.deepEqual(guards(), []);
});

test('the menu of the browser stays closed after a press on the canvas, wherever the button is let go', async (t) => {
    const { mouse } = await loadGameWithInput(t);
    const page = { target: {} };
    mouse('mousedown', 2);
    // A click while the guard is up
    mouse('mousedown', 0);
    mouse('mouseup', 2, page);
    assert.equal(mouse('contextmenu', 2, page), true);
    assert.equal(mouse('contextmenu', 2, page), false, 'opened by a key later');
    mouse('mousedown', 2);
    mouse('mousedown', 2, page);
    assert.equal(mouse('contextmenu', 2, page), false, 'a press on the page');
});

test('AC4.1: only a press on the canvas attacks or raises the guard, and the release of a click sends nothing', async (t) => {
    const { mouse, sent } = await loadGameWithInput(t);
    sent();
    // Such as a button or a window over the game
    for (const button of [0, 1, 2]) {
        mouse('mousedown', button, { target: {} });
        mouse('mouseup', button, { target: {} });
    }
    assert.deepEqual(sent(), []);

    mouse('mousedown', 0);
    mouse('mouseup', 0);
    assert.deepEqual(sent(), [attackMessage({ x: 200, y: 100 })]);
});

test('AC3.2: Escape opens and closes the menu, and of the menu and the inventory one is open at most', async (t) => {
    const { game, press, sent } = await loadGameWithInput(t);
    const heard = [];
    game.options.onOpenWindowChange = (name) => heard.push(name);
    const after = (act) => {
        act();
        return heard.splice(0);
    };
    assert.deepEqual(after(() => press('Escape')), ['menu']);
    assert.deepEqual(after(() => press('Escape', { repeat: true })), [], 'a repeat of the key');
    assert.deepEqual(after(() => press('i')), ['inventory']);
    assert.deepEqual(after(() => press('Escape')), ['menu']);
    assert.deepEqual(after(() => press('Escape')), [null]);
    assert.deepEqual(after(() => { press('i'); press('i'); }), ['inventory', null]);

    // The list of a select is closed first, by the browser
    let blurred = 0;
    const select = { closest: (selector) => (selector === 'select' ? {} : null), blur: () => { blurred++; } };
    press('Escape');
    assert.deepEqual(after(() => press('Escape', { target: select })), ['menu']);
    assert.equal(blurred, 1);

    // In a modal window the key is that window's
    document.querySelector = (selector) => (selector === 'dialog:modal' ? {} : null);
    assert.deepEqual(after(() => press('Escape')), []);
    document.querySelector = () => null;

    // On the way back into the world the page has no game, but still its menu, with Exit Game
    const { canvas } = game;
    press('i');
    assert.deepEqual(after(() => game.exitGame()), ['inventory', null], 'the inventory goes with the hero');
    assert.deepEqual(after(() => press('Escape')), ['menu']);
    assert.deepEqual(after(() => game.cleanupGame()), [], 'stays open at the next try');
    canvas.isConnected = false;
    assert.deepEqual(after(() => press('Escape')), [], 'in the lobby');
    assert.deepEqual(sent().filter(({ type }) => type !== 'ExitGame'), []);
});

test('each input carries the sim time that the page shows, and none before the first update', async (t) => {
    const { game, press, release, mouse, sent } = await loadGameWithInput(t);
    const seen = () => {
        const messages = sent();
        assert.ok(messages.length > 0);
        return messages.map(({ type, payload }) => [type, payload.seenMs]);
    };
    press('d');
    assert.deepEqual(seen(), [['Key', undefined], ['Key', undefined]]);

    let nowMs = 1000;
    t.mock.method(performance, 'now', () => nowMs);
    const update = (seq, simTimeMs) => game.handleGameStateUpdate({ ...playerUpdate(), seq, simTimeMs });
    update(5, 70_000);
    nowMs += 12.4;
    release('d');
    assert.deepEqual(seen(), [['Key', 70_012], ['Key', 70_012]]);
    // An older update that comes late changes nothing
    update(4, 69_980);
    nowMs += 10;
    mouse('mousedown', 2);
    press(' ');
    mouse('mousedown', 0);
    // The guard sends the aim first
    assert.deepEqual(seen(), [['ClientState', 70_022], ['Action', 70_022], ['Action', 70_022], ['Click', 70_022]]);
    update(6, 70_020);
    game.pickUp();
    assert.deepEqual(seen(), [['Action', 70_020]]);

    // Another connection starts anew, and so does the numbering of its updates
    game.handleRejoinGameResponse({ success: true, playerId: PLAYER_ID });
    assert.deepEqual(seen(), [['Action', undefined]]);
    update(1, 90_000);
    press('d');
    assert.deepEqual(seen(), [['Key', 90_000], ['Key', 90_000]]);
});

// The server's side of the walk keys: what it holds after the messages, and never two opposite ones
const serverKeys = () => {
    const held = new Set();
    return {
        held,
        take: (messages) => {
            for (const { payload: { key, isDown } } of messages.filter(({ type }) => type === 'Key')) {
                if (isDown) held.add(key);
                else held.delete(key);
                for (const [one, other] of ['AD', 'WS']) assert.ok(!(held.has(one) && held.has(other)), `it holds ${[...held]}`);
            }
            return [...held].sort().join('');
        },
    };
};

const SETS = Array.from({ length: 16 }, (_, bits) => ['W', 'A', 'S', 'D'].filter((_, i) => bits & (1 << i)));
const ordersOf = (keys) => (keys.length < 2 ? [keys] : keys.flatMap((key, i) => ordersOf(keys.toSpliced(i, 1)).map(rest => [key, ...rest])));
// What the table says for keys in the order they were pressed, of which of two opposite ones the last counts
const turned = (pressed) => {
    const last = (pair) => pressed.findLast(key => pair.includes(key)) ?? '';
    return TURNED_KEYS[[last('AD'), last('WS')].join('')];
};

test('AC2.3: from each set of held keys to each other in any order, the server ends with exactly the keys of the table', async (t) => {
    const { press, release, sent } = await loadGameWithInput(t);
    const server = serverKeys();
    let pressed = [];
    const change = (key, isDown) => {
        pressed = pressed.filter(other => other !== key);
        if (isDown) pressed.push(key);
        (isDown ? press : release)(key.toLowerCase());
        assert.equal(server.take(sent()), turned(pressed), `with ${pressed} held`);
    };
    for (const from of SETS) for (const to of SETS) {
        const changes = [...from.filter(key => !to.includes(key)), ...to.filter(key => !from.includes(key))];
        for (const order of ordersOf(changes)) {
            from.forEach(key => change(key, true));
            order.forEach(key => change(key, to.includes(key)));
            assert.deepEqual([...pressed].sort(), [...to].sort());
            to.forEach(key => change(key, false));
            assert.equal(server.held.size, 0, 'all let go');
        }
    }
});

test('AC2.3: a controller that changes several keys in a frame leads to the same, with the keyboard beside it', async (t) => {
    const { press, release, padFrame, sent } = await loadGameWithInput(t);
    const server = serverKeys();
    const pad = (keys) => padFrame({ buttons: Object.fromEntries(keys.map(key => [{ W: 12, S: 13, A: 14, D: 15 }[key], 1])) });
    const single = SETS.filter(keys => !(keys.includes('A') && keys.includes('D')) && !(keys.includes('W') && keys.includes('S')));
    pad([]);
    for (const from of single) for (const to of single) {
        pad(from);
        assert.equal(server.take(sent()), turned(from));
        pad(to);
        assert.equal(server.take(sent()), turned(to), `from ${from} to ${to}`);
        // The keyboard holds a key too, and goes on doing so
        press('d');
        const both = server.take(sent());
        assert.equal(both, turned([...to.filter(key => key !== 'D'), 'D']));
        pad([]);
        assert.equal(server.take(sent()), turned(['D']));
        release('d');
        assert.equal(server.take(sent()), '');
    }
});

test('AC2.3: after a loss of focus the server holds none, and after a rejoin those that are still held', async (t) => {
    const { game, press, release, blur, sent } = await loadGameWithInput(t);
    for (const keys of SETS) {
        const server = serverKeys();
        keys.forEach(key => press(key.toLowerCase()));
        assert.equal(server.take(sent()), turned(keys));
        // The server forgets them, and one is let go while there is no connection
        const [gone, ...left] = keys;
        if (gone) release(gone.toLowerCase());
        sent();
        server.held.clear();
        receiveRejoin(game);
        assert.equal(server.take(sent()), turned(left), `${left} still held`);
        blur();
        assert.equal(server.take(sent()), '', `${left} at the loss of focus`);
        left.forEach(key => release(key.toLowerCase()));
        assert.deepEqual(sent(), []);
    }
});

test('AC2.1: each row of the table moves a hero that way on the screen', () => {
    const ways = { W: [0, -1], D: [1, 0], S: [0, 1], A: [-1, 0], DW: [1, -1], DS: [1, 1], AS: [-1, 1], AW: [-1, -1] };
    const STEPS = { W: [0, -1], A: [-1, 0], S: [0, 1], D: [1, 0] };
    for (const [held, [right, down]] of Object.entries(ways)) {
        const keys = turnWalkKeys([...held]);
        assert.equal([...keys].sort().join(''), [...TURNED_KEYS[held]].sort().join(''), held);
        // Where the server moves the hero for these keys
        const [x, y] = [0, 1].map(axis => keys.reduce((sum, key) => sum + STEPS[key][axis], 0));
        const way = project({ x, y });
        assert.deepEqual([way.x, way.y].map(Math.sign).map(sign => sign + 0), [right, down], `${held} on the screen`);
    }
});

test('AC2.4: the left stick walks, the right one aims and B rolls where they point on the screen', async (t) => {
    const { padFrame, sent } = await loadGameWithInput(t);
    const server = serverKeys();
    // Where the hero goes on the screen for a way on the ground, as the angle of a stick, 0 to the right and positive down
    const shown = ({ x, y }) => {
        const way = project({ x, y });
        return Math.atan2(way.y, way.x);
    };
    // The sticks as a player holds them, right, down, left and up, and two ways between
    const ways = [[1, 0], [0, 1], [-1, 0], [0, -1], [0.8, 0.6], [-0.6, -0.8]];
    let nowMs = 1000;
    const frame = (held) => padFrame(held, nowMs += 100);
    frame({});
    for (const [right, down] of ways) {
        const angle = Math.atan2(down, right);
        frame({ axes: { 2: right, 3: down } });
        const aims = sent().filter(({ type }) => type === 'ClientState');
        assert.equal(aims.length, 1);
        assertSameAngle(shown({ x: Math.cos(aims[0].payload.dir), y: Math.sin(aims[0].payload.dir) }), angle, `the aim at ${right}, ${down}`);
        frame({});
        sent();
    }
    for (const [right, down] of ways.slice(0, 4)) {
        const angle = Math.atan2(down, right);
        // The aim is a quarter turn away, so that it cannot stand in for the walk
        const aimAway = { 2: -down, 3: right };
        frame({ axes: { 0: right, 1: down, ...aimAway }, buttons: { 1: 1 } });
        const messages = sent();
        server.take(messages);
        const [walkX, walkY] = ['AD', 'WS'].map(([back, on]) => server.held.has(on) - server.held.has(back));
        assertSameAngle(shown({ x: walkX, y: walkY }), angle, `the walk at ${right}, ${down}`);
        const rolls = messages.filter(({ type, payload }) => type === 'Action' && payload.type === 'dodge');
        assert.equal(rolls.length, 1);
        assertSameAngle(shown({ x: Math.cos(rolls[0].payload.direction), y: Math.sin(rolls[0].payload.direction) }), angle, `the roll at ${right}, ${down}`);
        frame({});
        server.take(sent());
    }
});

test('AC2.2: a click on the middle of the body of an enemy means its place, from each of four sides', async (t) => {
    const { game, canvas, sent } = await loadGameWithInput(t);
    const { gameStateManager: manager } = game;
    manager.setCanvasSize(800, 600);
    for (const [offX, offY] of [[40, 0], [0, 40], [-40, 0], [0, -40]]) {
        const enemy = { ...heroState('bones', { x: 100 + offX, y: 100 + offY, kind: 'skeleton' }), objectType: 'enemy' };
        manager.handleGameStateUpdate({ objectStates: { bones: enemy } });
        manager.updateCamera(performance.now(), 1);
        const { left, top, right, bottom } = manager.gameObjects.bones.bodyBox(performance.now());
        const at = { clientX: (left + right) / 2 - manager.camera.x, clientY: (top + bottom) / 2 - manager.camera.y };
        sent();
        game.handleCanvasMouseDown({ ...at, button: 0, target: canvas });
        assert.deepEqual(sent().filter(({ type }) => type === 'Click'), [attackMessage({ ...enemy, height: 18 })], `${offX}, ${offY}`);
        game.updateAim(performance.now());
        assertSameAngle(manager.getAimState().aim, Math.atan2(offY, offX), 'and the hero turns to it');
    }
});

// The lock on an enemy

// A skeleton down to the right of the hero, and a mouse to its left
const BONES = enemyState('bones', { x: HERO.x + 100, y: HERO.y + 40 });
const AWAY = { x: project(HERO).x - 150, y: project(HERO).y - 20 };

test('AC1.4 of the lock: Z does nothing while it is held, with a modifier, in a text field, for the dead and for spectators', async (t) => {
    const { manager, update, point, press } = await gameWithEnemies(t);
    update({}, BONES);
    point(AWAY);
    const field = { closest: (selector) => (selector.includes('input') ? {} : null) };
    const ignored = [{ repeat: true }, { ctrlKey: true }, { metaKey: true }, { altKey: true }, { target: field }];
    const lockAfter = (key, options) => {
        press(key, options);
        return manager.lockedTarget?.serverState.id ?? null;
    };
    for (const options of ignored) assert.equal(lockAfter('z', options), null, JSON.stringify(options));
    assert.equal(lockAfter('z'), 'bones');
    for (const options of ignored) assert.equal(lockAfter('z', options), 'bones', `does not end it: ${JSON.stringify(options)}`);
    assert.equal(lockAfter('Z'), null, 'with Caps Lock too');

    update({ dead: true, h: 0 }, BONES);
    assert.equal(lockAfter('z'), null, 'a dead hero');
    update({}, BONES);
    manager.setCurrentPlayerObjectId('spectator-1');
    assert.equal(lockAfter('z'), null, 'a spectator');
    manager.setCurrentPlayerObjectId(PLAYER_ID);
    assert.equal(lockAfter('z'), 'bones');
});

test('AC2.3 of the lock: Space without a walk key rolls straight away from the target, and with one where it walks', async (t) => {
    const { update, point, press, sent } = await gameWithEnemies(t);
    const rolled = () => {
        sent();
        press(' ');
        const rolls = sent().filter(({ payload }) => payload.type === 'dodge');
        assert.equal(rolls.length, 1);
        return rolls[0].payload.direction;
    };
    for (const [offX, offY] of [[100, 40], [-80, 30], [0, -120]]) {
        update({}, enemyState('bones', { x: HERO.x + offX, y: HERO.y + offY }));
        point(AWAY);
        press('z');
        assertSameAngle(rolled(), Math.atan2(-offY, -offX), `away from ${offX}, ${offY}`);
        press('z');
    }
    update({}, BONES);
    press('z');
    press('d');
    assertSameAngle(rolled(), -Math.PI / 4, 'where D walks');
});

test('AC2.4 of the lock: nothing that the page sends names the target or the lock', async (t) => {
    const { game, manager, update, point, press, release, click, raiseGuard, mouse, padFrame, sent } = await gameWithEnemies(t);
    const all = [];
    const take = () => all.push(...sent());
    update({ skills: 'bash:1', bar: 'bash,,,' }, { ...BONES, name: 'Bony' });
    point(AWAY);
    game.animate(performance.now() + 1000);
    sent();

    press('z');
    take();
    assert.deepEqual(all, [], 'the key itself sends nothing');
    assert.equal(manager.lockedTarget?.serverState.id, 'bones');
    game.animate(performance.now() + 2000);
    all.push(...sent(), click(AWAY));
    for (const act of [
        () => press('1'), () => press(' '), () => press('d'), () => release('d'), () => press('e'),
        () => raiseGuard(AWAY), () => mouse('mouseup', 2), () => padFrame({}), () => padFrame({ buttons: { 7: 1 } }), () => padFrame(null),
    ]) {
        act();
        take();
        assert.equal(manager.lockedTarget?.serverState.id, 'bones', `after ${act}`);
    }
    press('z');
    assert.equal(manager.lockedTarget, null);
    game.animate(performance.now() + 3000);
    take();
    // The fields that each kind of message has without a lock too
    const FIELDS = { ClientState: ['dir'], Click: ['x', 'y', 'isDown', 'button'], Key: ['key', 'isDown'] };
    const ACTIONS = { skill: ['type', 'target'], dodge: ['type', 'direction'], pickup: ['type'], guard: ['type', 'isDown'] };
    for (const { type, payload } of all) {
        assert.deepEqual(Object.keys(payload).sort(), [...(FIELDS[type] ?? ACTIONS[payload.type])].sort(), type);
        assert.doesNotMatch(JSON.stringify(payload), /bones|bony|lock/i);
    }
    assert.deepEqual(all.filter(({ payload }) => payload.target).map(({ payload }) => payload.target), ['bash'], 'the only target is the skill');
    assert.deepEqual([...new Set(all.map(({ type, payload }) => payload.type ?? type))].sort(), ['Click', 'ClientState', 'Key', 'dodge', 'guard', 'pickup', 'skill']);
});

const SKILLS = { skills: 'bash:1,whirl:1', bar: 'bash,whirl,,' };
const pickup = { type: 'Action', payload: { type: 'pickup' } };

// AC2.2 of the NPCs
test('in a conversation the keys 1 to 4 pick a choice, and after it they use the skills again', async (t) => {
    const { press, release, update, actions, sent, heard } = await loadGameWithMaren(t);
    const keys = () => ['1', '2', '3', '4'].forEach(key => press(key));
    update(SKILLS);
    press('1');
    assert.deepEqual(actions(), [skillMessage('bash')]);
    assert.deepEqual(heard(), []);

    update({ ...SKILLS, talk: talkOf('hello', 'Who are you?', 'Goodbye.') });
    assert.deepEqual(heard(), [{
        name: 'Maren', text: 'The line hello.', got: null, selected: null,
        choices: [{ id: 'npc-maren.hello.1', text: 'Who are you?' }, { id: 'npc-maren.hello.2', text: 'Goodbye.' }],
    }]);
    keys();
    assert.deepEqual(actions(), [chooseMessage('npc-maren.hello.1'), chooseMessage('npc-maren.hello.2')], 'no skill, also for a key without a choice');
    press('1', { repeat: true });
    assert.deepEqual(actions(), []);

    // The same line in another update is no news
    update({ ...SKILLS, y: 101, talk: talkOf('hello', 'Who are you?', 'Goodbye.') });
    assert.deepEqual(heard(), []);
    update({ ...SKILLS, talk: talkOf('who', 'Goodbye.') });
    assert.deepEqual(heard().map(({ text }) => text), ['The line who.']);
    press('1');
    assert.deepEqual(actions(), [chooseMessage('npc-maren.who.1')]);

    // To walk, to roll and to guard work as always
    press('d');
    assert.deepEqual(sent(), walkMessages('D', true));
    press(' ');
    assert.deepEqual(actions().map(({ payload }) => payload.type), ['dodge']);
    release('d');

    update({ ...SKILLS, talk: '' });
    assert.deepEqual(heard(), [null]);
    press('1');
    assert.deepEqual(actions(), [skillMessage('bash')]);
});

test('the page is told what the hero got, with the name of the weapon', async (t) => {
    const { update, heard } = await loadGameWithMaren(t);
    const withGot = (line, got) => update({ talk: JSON.stringify({ ...JSON.parse(talkOf(line, 'Goodbye.')), got }) });
    withGot('a', { xp: 150, weapon: 'longsword' });
    withGot('b', { xp: 20 });
    withGot('c', { weapon: 'bow' });
    withGot('d');
    assert.deepEqual(heard().map(({ got }) => got), [
        { xp: 150, weapon: 'Longsword' }, { xp: 20, weapon: null }, { xp: 0, weapon: 'Bow' }, null,
    ]);
});

// AC2.2 of the NPCs
test('Escape ends the conversation, and only the next one opens the menu', async (t) => {
    const { game, press, update, actions, heard } = await loadGameWithMaren(t);
    game.setOpenWindow(null);
    const talking = { talk: talkOf('hello', 'Goodbye.') };
    update(talking);
    heard();
    press('Escape');
    assert.deepEqual([heard(), actions(), game.openWindow], [[null], [talkMessage()], null]);

    // An update from before the server heard of it does not bring the window back
    update({ ...talking, y: 101 });
    assert.deepEqual(heard(), []);
    press('Escape');
    assert.deepEqual([actions(), game.openWindow], [[], 'menu']);
    press('Escape');
    assert.equal(game.openWindow, null);

    // A new conversation at the same line shows again, also if no update had the end
    press('e');
    assert.deepEqual(actions(), [talkMessage(MAREN.id)]);
    update(talking);
    assert.deepEqual(heard().map(({ text }) => text), ['The line hello.']);

    // The menu that lies over the conversation closes first
    game.toggleMenu();
    press('Escape');
    assert.deepEqual([game.openWindow, heard()], [null, []]);

    // The server has missed the end while there was no connection
    const { socket } = game;
    game.socket = null;
    t.mock.method(console, 'error', () => {});
    press('Escape');
    assert.deepEqual(heard(), [null]);
    game.socket = socket;
    game.handleRejoinGameResponse({ success: true, playerId: PLAYER_ID, roomId: 'room-1' });
    update(talking);
    assert.equal(heard().length, 1);
});

// AC2.3 of the NPCs
test('with an item and an NPC in reach E picks the item up, and then talks', async (t) => {
    const { game, press, update, actions } = await loadGameWithMaren(t);
    const item = { id: 'item-1', objectType: 'item', kind: 'bow', x: 100, y: 110, own: '' };
    const pressE = () => {
        press('e');
        return actions();
    };
    update({}, { 'item-1': item });
    assert.deepEqual(pressE(), [pickup]);
    update({}, { 'item-1': { ...item, own: PLAYER_ID } });
    assert.deepEqual(pressE(), [talkMessage(MAREN.id)]);

    // To the nearest one, and only in reach
    const tobb = { ...MAREN, id: 'npc-tobb', name: 'Tobb', y: 150 };
    update({}, { 'npc-tobb': tobb });
    assert.deepEqual(pressE(), [talkMessage('npc-tobb')]);
    update({ y: 99 }, { 'npc-tobb': { ...tobb, y: 400 } });
    assert.deepEqual(pressE(), [pickup], '61 px away');
    update({ dead: true });
    assert.deepEqual(pressE(), []);

    // Not again to somebody it talks with
    update({ talk: talkOf('hello', 'Goodbye.') });
    assert.deepEqual(pressE(), []);
    update({ talk: talkOf('hello', 'Goodbye.') }, { 'item-1': item });
    assert.deepEqual(pressE(), [pickup]);

    game.exitGame();
    assert.equal(game.talk, null);
});

// The travel between fires

// The game with a hero 36 px from the fire of the camp, which has touched that of the hall too. travels returns what the page
// was told since
const loadGameAtFire = async (t) => {
    const loaded = await loadGameWithInput(t);
    const { game, sent } = loaded;
    const camp = { id: 'camp', objectType: 'checkpoint', x: 100, y: 136 };
    const told = [];
    game.options.onTravelChange = travel => told.push(travel);
    const update = (state = {}, others = {}) => game.handleGameStateUpdate({
        objectStates: { ...playerUpdate({ x: 100, y: 100, fires: 'camp,hall', hunted: false, ...state }).objectStates, camp, ...others },
    });
    update();
    sent();
    return { ...loaded, update, travels: () => told.splice(0), actions: () => sent().filter(({ type }) => type === 'Action') };
};

test('AC2.2 of the travel: T does nothing away from a fire, in a text field and with Ctrl', async (t) => {
    const { game, press, update, actions } = await loadGameAtFire(t);
    const windowAfter = (options) => {
        press('t', options);
        return game.openWindow;
    };
    const field = { closest: (selector) => (selector.includes('input') ? {} : null) };
    const ignored = [{ repeat: true }, { ctrlKey: true }, { metaKey: true }, { altKey: true }, { target: field }];
    for (const options of ignored) assert.equal(windowAfter(options), null, JSON.stringify(options));
    for (const [why, state] of Object.entries({
        '37 px away': { y: 99 }, 'without another fire': { fires: 'camp' }, 'without any': { fires: '' }, dead: { dead: true },
    })) {
        update(state);
        assert.equal(windowAfter(), null, why);
    }
    update();
    assert.equal(windowAfter(), 'travel');
    for (const options of ignored) assert.equal(windowAfter(options), 'travel', `does not close it: ${JSON.stringify(options)}`);
    assert.equal(windowAfter(), null);
    press('i');
    assert.equal(windowAfter(), 'travel', 'in place of another window');
    assert.deepEqual(actions(), [], 'the window alone sends nothing');
});

test('the page hears of the fires, and the window closes as the hero leaves the fire, travels, dies or goes', async (t) => {
    const { game, press, update, travels, actions } = await loadGameAtFire(t);
    const atCamp = { here: 'camp', fires: ['camp', 'hall'], isHunted: false };
    update({ y: 101 });
    assert.deepEqual([game.travel, travels()], [atCamp, [atCamp]]);
    update({ hunted: true });
    update({ hunted: true, fires: 'camp,hall,gate' });
    assert.deepEqual(travels(), [{ ...atCamp, isHunted: true }, { ...atCamp, isHunted: true, fires: ['camp', 'hall', 'gate'] }]);

    const hall = { id: 'hall', objectType: 'checkpoint', x: 500, y: 500 };
    for (const [why, state] of Object.entries({
        'leaves the fire': { y: 90 }, 'travels in its zone': { x: 500, y: 490 }, dies: { dead: true },
    })) {
        update({}, { hall });
        press('t');
        update({ y: 101 }, { hall });
        assert.equal(game.openWindow, 'travel', `before it ${why}`);
        update(state, { hall });
        assert.equal(game.openWindow, null, why);
    }
    // Another window stays open
    update();
    press('i');
    update({ y: 90 });
    assert.equal(game.openWindow, 'inventory');

    update();
    press('t');
    game.travelTo('hall');
    assert.deepEqual(actions(), [{ type: 'Action', payload: { type: 'travel', target: 'hall' } }]);
    assert.equal(game.openWindow, 'travel', 'until the hero is there');
    game.handleMessage({ data: JSON.stringify({ type: 'RejoinGameResponse', payload: { success: true, playerId: PLAYER_ID, roomId: 'the-moor' } }) });
    game.handleGameStateUpdate({ objectStates: {} });
    assert.deepEqual([game.openWindow, game.travel], [null, null], 'in another zone');
});
