import assert from 'node:assert/strict';
import { test } from 'node:test';

import { wrapAngle } from '../public/Aim.js';
import { project } from '../public/Camera.js';
import { readPad } from '../public/Gamepad.js';
import { fakePad } from './fake-browser.mjs';
import {
    aimMessage, aimStick, assertSameAngle, chooseMessage, dodgeMessage, guardMessage, keyMessage, loadGameWithInput, loadGameWithMaren, MAREN, padAttack, PLAYER_ID, playerUpdate, skillMessage, talkMessage, talkOf, walkMessages,
} from './fake-game.mjs';

// Reads a pad that was at rest, frame by frame
const readFrames = (...frames) => {
    let previous = readPad(fakePad());
    return frames.map(held => (previous = readPad(fakePad(held), previous)));
};

const STRAIGHT_UP = 3 * Math.PI / 2;
const key = (name) => [[keyMessage(name, true)], [keyMessage(name, false)]];
// To walk, two keys of the server each
const walk = (name) => [walkMessages(name, true), walkMessages(name, false)];

const CONTROLS = [
    { name: 'left stick left', held: { axes: { 0: -1 } }, messages: walk('A') },
    { name: 'left stick right', held: { axes: { 0: 1 } }, messages: walk('D') },
    { name: 'left stick up', held: { axes: { 1: -1 } }, messages: walk('W') },
    { name: 'left stick down', held: { axes: { 1: 1 } }, messages: walk('S') },
    { name: 'D-pad left', held: { buttons: { 14: 1 } }, messages: walk('A') },
    { name: 'D-pad right', held: { buttons: { 15: 1 } }, messages: walk('D') },
    { name: 'D-pad up', held: { buttons: { 12: 1 } }, messages: walk('W') },
    { name: 'D-pad down', held: { buttons: { 13: 1 } }, messages: walk('S') },
    // Of a hero without skills
    { name: 'A, which does nothing', held: { buttons: { 0: 1 } }, messages: [] },
    { name: 'X', held: { buttons: { 2: 1 } }, messages: key('SPACE') },
    { name: 'LB, which does not strike', held: { buttons: { 4: 1 } }, messages: [] },
    { name: 'the left stick pressed', held: { buttons: { 10: 1 } }, messages: [] },
    { name: 'the right stick pressed', held: { buttons: { 11: 1 } }, messages: [] },
    { name: 'RT', held: { buttons: { 7: 1 } }, messages: [[padAttack(STRAIGHT_UP)]] },
    { name: 'LT', held: { buttons: { 6: 1 } }, messages: [[guardMessage(true)], [guardMessage(false)]] },
    // Away from the aim, which is straight up
    { name: 'B', held: { buttons: { 1: 1 } }, messages: [[dodgeMessage(wrapAngle(STRAIGHT_UP + Math.PI))]] },
    { name: 'Y', held: { buttons: { 3: 1 } }, messages: [[{ type: 'Action', payload: { type: 'pickup' } }]] },
    { name: 'RB, which does nothing with the sword alone', held: { buttons: { 5: 1 } }, messages: [] },
    { name: 'View, which does nothing', held: { buttons: { 8: 1 } }, messages: [] },
    { name: 'Menu, which does nothing', held: { buttons: { 9: 1 } }, messages: [] },
];

test('each control sends one press and one release', async (t) => {
    const { padFrame, sent } = await loadGameWithInput(t);
    padFrame({});
    for (const { name, held, messages: [press = [], release = []] } of CONTROLS) {
        padFrame(held);
        assert.deepEqual(sent(), press, `${name} pressed`);
        for (let frame = 0; frame < 5; frame++) padFrame(held);
        assert.deepEqual(sent(), [], `${name} held`);
        padFrame({});
        assert.deepEqual(sent(), release, `${name} released`);
        padFrame({});
        assert.deepEqual(sent(), [], `${name} let go`);
    }
});

// AC2.2 of the active skills: LB and the two sticks use the slots after the first, A is in the browser test too
test('A, LB and the presses of the two sticks use the skills in the four slots where the right stick aims, and none of them strikes', async (t) => {
    const { game, padFrame, sent } = await loadGameWithInput(t);
    const state = { skills: 'bash:1,whirl:1,heavy:1,volley:1,challenge:1', bar: 'volley,bash,challenge,heavy' };
    const acts = () => sent().filter(({ type }) => type !== 'ClientState');
    padFrame({}, 1000);
    [['bow', 0, 'volley'], ['sword', 4, 'bash'], ['sword', 10, 'challenge'], ['bow', 11, 'heavy']].forEach(([kind, button, skill], i) => {
        const aim = i - 1.5;
        const item = { id: 'item-1', objectType: 'item', kind: 'bow', x: 0, y: 0, own: PLAYER_ID };
        const { objectStates } = playerUpdate({ ...state, wpn: kind, eq: kind === 'bow' ? 'item-1' : '' });
        game.gameStateManager.handleGameStateUpdate({ objectStates: { ...objectStates, 'item-1': item } });
        sent();
        padFrame({ axes: aimStick(aim), buttons: { [button]: 1 } }, 2000 + 200 * i);
        // The aim may go out twice, by itself and before the skill
        assert.deepEqual(sent().slice(-2), [aimMessage(aim), skillMessage(skill)], skill);
        padFrame({ axes: aimStick(aim), buttons: { [button]: 1 } }, 2010 + 200 * i);
        padFrame({}, 2020 + 200 * i);
        assert.deepEqual(acts(), [], `${skill}, held and let go`);
        // The skills of the other weapon
        const others = kind === 'bow' ? [4] : [0, 11];
        others.forEach(other => [{ buttons: { [other]: 1 } }, {}].forEach(held => padFrame(held, 2030 + 200 * i)));
        assert.deepEqual(acts(), [], `with a ${kind}`);
    });
});

test('a wavering stick sends one press', async (t) => {
    const { padFrame, sent } = await loadGameWithInput(t);
    const wavering = [
        { name: 'walk', held: (level) => ({ axes: { 0: level } }), levels: [0.35, 0.26, 0.34, 0.25, 0.36], below: 0.24, press: walkMessages('D', true) },
        { name: 'walk up', held: (level) => ({ axes: { 1: -level } }), levels: [0.6, 0.46, 0.59, 0.45, 0.61], below: 0.44, press: walkMessages('W', true) },
        { name: 'walk down', held: (level) => ({ axes: { 1: level } }), levels: [0.6, 0.46, 0.59, 0.45, 0.61], below: 0.44, press: walkMessages('S', true) },
        { name: 'trigger', held: (level) => ({ buttons: { 7: level } }), levels: [0.35, 0.21, 0.34, 0.2, 0.36], below: 0.19, press: [padAttack(STRAIGHT_UP)], sendsRelease: false },
    ];
    padFrame({});
    for (const { name, held, levels, below, press, sendsRelease = true } of wavering) {
        padFrame(held(levels[0] - 0.01));
        assert.deepEqual(sent(), [], `${name} under the first threshold`);
        levels.forEach(level => padFrame(held(level)));
        assert.deepEqual(sent(), press, name);
        padFrame(held(below));
        assert.equal(sent().length, sendsRelease ? press.length : 0, `${name} released`);
    }
});

test('the right stick sets the aim, and letting go keeps it', async (t) => {
    const { game, padFrame } = await loadGameWithInput(t);
    const manager = game.gameStateManager;
    const stick = (angle, length) => ({ axes: aimStick(angle, length) });
    const assertAim = (expected, message) =>
        assertSameAngle(manager.gameObjects[PLAYER_ID].interpDirection(), expected, message);

    padFrame({});
    padFrame(stick(1, 0.29));
    assertAim(STRAIGHT_UP, 'inside the threshold');
    for (const angle of [0, 1, Math.PI / 2, 3, -2, -0.1]) {
        padFrame(stick(angle));
        assertAim(angle, 'pushed');
        padFrame(stick(angle + 1, 0.29));
        assertAim(angle, 'let go');
    }

    padFrame(stick(1, 0.31));
    manager.handleGameStateUpdate(playerUpdate({ x: 300, y: 250, dx: 200, dy: -100 }));
    const { lastUpdateFromServer } = manager.gameObjects[PLAYER_ID].clientState;
    padFrame({}, lastUpdateFromServer + 100);
    assertAim(1, 'while the player moves');
    // The player is drawn at (320, 240)
    const { x, y } = manager.pointer;
    assert.ok(Math.hypot(x - (320 + 120 * Math.cos(1)), y - (240 + 120 * Math.sin(1))) < 1e-6, `reticle at ${x}, ${y}`);
});

test('the right stick aims at an angle on the screen', async (t) => {
    const { game, padFrame } = await loadGameWithInput(t);
    padFrame({});
    for (const [x, y] of [[1, 0], [0, 1], [-1, 0], [0, -1], [0.6, -0.8]]) {
        padFrame({ axes: { 2: x, 3: y } });
        const { gameObjects, pointer } = game.gameStateManager;
        const hero = gameObjects[PLAYER_ID].place(performance.now());
        assert.ok(Math.abs(Math.hypot(pointer.x - hero.x, pointer.y - hero.y) - 120) < 1e-9, 'as far on the ground each way');
        const way = project({ x: pointer.x - hero.x, y: pointer.y - hero.y });
        assertSameAngle(Math.atan2(way.y, way.x), Math.atan2(y, x), `the stick at ${x}, ${y}`);
    }
});

test('stick directions', () => {
    const keysAt = (x, y) => readFrames({ axes: { 0: x, 1: y } })[0].keys;
    const DIAGONAL = Math.SQRT1_2;

    assert.deepEqual(keysAt(1, 0), ['D']);
    assert.deepEqual(keysAt(-1, 0), ['A']);
    assert.deepEqual(keysAt(0, 1), ['S']);
    assert.deepEqual(keysAt(0, -1), ['W']);
    assert.deepEqual(keysAt(DIAGONAL, DIAGONAL), ['D', 'S']);
    assert.deepEqual(keysAt(-DIAGONAL, DIAGONAL), ['A', 'S']);
    assert.deepEqual(keysAt(DIAGONAL, -DIAGONAL), ['D', 'W']);
    assert.deepEqual(keysAt(-DIAGONAL, -DIAGONAL), ['A', 'W']);
    assert.deepEqual(keysAt(0.9, 0.5), ['D'], 'a walk with a slight tilt down');
    assert.deepEqual(keysAt(0.9, -0.5), ['D'], 'a walk with a slight tilt up');
});

test('keys pressed at once are ordered with the attack last', () => {
    const [{ keys }] = readFrames({ axes: { 0: 1, 1: 1 }, buttons: { 2: 1, 12: 1, 14: 1 } });
    assert.deepEqual(keys, ['A', 'D', 'S', 'W', 'SPACE']);
});

test('a key is held while one of its controls is', () => {
    const frames = readFrames(
        { buttons: { 12: 1 } }, { axes: { 1: -1 }, buttons: { 12: 1 } }, { axes: { 1: -1 } }, {},
    );
    assert.deepEqual(frames.map(({ keys }) => keys), [['W'], ['W'], ['W'], []]);
});

test('a control held when the reading starts counts after its release', () => {
    const rightTrigger = (value) => fakePad({ buttons: { 7: value } });
    let state = null;
    const attacks = (value) => (state = readPad(rightTrigger(value), state)).isAttackPressed;

    assert.equal(attacks(1), false);
    assert.equal(attacks(1), false);
    assert.equal(attacks(0.25), false, 'not released yet');
    assert.equal(attacks(1), false);
    assert.equal(attacks(0), false);
    assert.equal(attacks(1), true);
    assert.equal(attacks(1), false, 'once per press');
});

test('a pad with fewer buttons and axes reads as let go', () => {
    const { keys, isAttackPressed, aimAngle } = readPad({ index: 0, axes: [], buttons: [] });
    assert.deepEqual({ keys, isAttackPressed, aimAngle }, { keys: [], isAttackPressed: false, aimAngle: null });
});

// AC2.4 of the NPCs
test('a controller begins to talk, moves between the choices, picks one, and then walks with the D-pad again', async (t) => {
    const { game, padFrame, update, actions, sent, heard } = await loadGameWithMaren(t);
    const [A, Y, UP, DOWN, LEFT, RIGHT] = [0, 3, 12, 13, 14, 15];
    const press = (button) => {
        padFrame({ buttons: { [button]: 1 } });
        padFrame({ buttons: { [button]: 1 } });
        padFrame({});
    };
    const keys = () => sent().filter(({ type }) => type === 'Key');
    const SKILL = { skills: 'bash:1', bar: 'bash,,,' };
    update(SKILL);
    padFrame({});
    press(Y);
    assert.deepEqual(actions(), [talkMessage(MAREN.id)]);

    // A D-pad that was held as the conversation begins stops walking, and moves only once it is pressed anew
    padFrame({ buttons: { [DOWN]: 1 } });
    assert.deepEqual(keys(), walkMessages('S', true));
    update({ ...SKILL, talk: talkOf('hello', 'One', 'Two', 'Three') });
    padFrame({ buttons: { [DOWN]: 1 } });
    assert.deepEqual(keys(), walkMessages('S', false));
    padFrame({});
    assert.deepEqual(heard().map(({ selected }) => selected), [0]);

    for (const [button, selected] of [[DOWN, 1], [DOWN, 2], [DOWN, 0], [UP, 2], [UP, 1]]) {
        press(button);
        assert.deepEqual(heard().map(talk => talk.selected), [selected]);
    }
    press(LEFT);
    press(RIGHT);
    assert.deepEqual(heard(), [], 'left and right choose nothing');
    assert.deepEqual(sent(), [], 'the D-pad does not walk');
    press(A);
    assert.deepEqual(actions(), [chooseMessage('npc-maren.hello.2')], 'and no skill');

    // The next line begins at its first choice. The left stick walks on
    update({ ...SKILL, talk: talkOf('who', 'Bye') });
    assert.deepEqual(heard().map(({ selected }) => selected), [0]);
    padFrame({ axes: { 0: 1 } });
    assert.deepEqual(keys(), walkMessages('D', true));
    padFrame({});
    sent();
    padFrame({ buttons: { [A]: 1, [DOWN]: 1 } });
    assert.deepEqual(actions(), [chooseMessage('npc-maren.who.1')]);

    // After the end what is still held does nothing, and then all is as before
    update({ ...SKILL, talk: '' });
    padFrame({ buttons: { [A]: 1, [DOWN]: 1 } });
    padFrame({});
    assert.deepEqual(sent(), []);
    padFrame({ buttons: { [DOWN]: 1 } });
    assert.deepEqual(keys(), walkMessages('S', true));
    padFrame({});
    sent();
    press(A);
    assert.deepEqual(actions(), [skillMessage('bash')]);

    // A line without choices is over with A
    update({ ...SKILL, talk: talkOf('end') });
    press(DOWN);
    press(A);
    assert.deepEqual([actions(), game.talk], [[talkMessage()], null]);

    // Whoever began with the keyboard sees where the controller is before it picks
    update(SKILL);
    game.gameStateManager.endPadAim();
    update({ ...SKILL, talk: talkOf('hello', 'One', 'Two') });
    assert.equal(game.talk.selected, null);
    press(A);
    assert.deepEqual([actions(), game.talk.selected], [[], 0]);
});
