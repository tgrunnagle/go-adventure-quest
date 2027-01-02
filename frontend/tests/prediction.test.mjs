import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { wrapAngle } from '../public/Aim.js';
import { Solids } from '../public/Movement.js';
import { Prediction } from '../public/Prediction.js';
import { worksWith } from '../public/Progression.js';
import { weaponOf } from '../public/Weapons.js';
import { dodgeMessage, keyMessage, loadGameWithInput, PLAYER_ID, walkMessages } from './fake-game.mjs';
import { heroState } from './fake-browser.mjs';

// What heroes did by the rules of the server (TestMoves_Recorded), and the numbers of these rules
const { oneWayMs, moves, recordings } = JSON.parse(
    readFileSync(new URL('../../backend/pkg/quest/testdata/recorded_moves.json', import.meta.url)));

const open = (x, y, radius, moveX, moveY) => [x + moveX, y + moveY];

const newPrediction = (slide = open) => {
    const prediction = new Prediction(slide, weapon => weaponOf(weapon).attackSet, worksWith);
    prediction.start(moves);
    return prediction;
};

const stateOf = (changes) => ({
    x: 100, y: 100, dx: 0, dy: 0, rad: 14, sw: '', act: '', st: 100, mp: 100, attrs: '', wpn: 'sword', dead: false, ack: 0, ackMs: 0, endMs: 0, wait: 0, ...changes,
});

const TYPES = { dodge: 'roll', guard: 'guard', skill: 'skill' };
const inputOf = ({ n, seenMs, type, key, isDown = false, direction = 0, target: skill }, atMs) => ({
    n, atMs, seenMs, type: TYPES[type] ?? (key === 'SPACE' ? 'attack' : 'key'), key, isDown, direction, skill,
});

// Lets a page with a slow connection send the inputs of a recording and get its states, and calls look(prediction,
// pageMs) every 5 ms. The page is ahead of the server: what it sends at a time arrives oneWayMs later
function play({ walls, inputs, states }, look) {
    const solids = new Solids(walls.map(wall => wall.map(([X, Y]) => ({ X, Y }))));
    const prediction = newPrediction((...way) => solids.slide(...way));
    const messages = [
        ...inputs.map(input => ({ atMs: input.atMs - oneWayMs, apply: (atMs) => prediction.note(inputOf(input, atMs)) })),
        ...states.map(state => ({ atMs: state.atMs + oneWayMs, apply: (atMs) => prediction.setState(state, state.atMs, atMs) })),
    ].sort((a, b) => a.atMs - b.atMs);
    for (let pageMs = states[0].atMs + oneWayMs; pageMs < states.at(-1).atMs + 200; pageMs += 5) {
        while (messages[0]?.atMs <= pageMs) {
            const { atMs, apply } = messages.shift();
            apply(atMs);
        }
        look(prediction, pageMs);
    }
}

// AC2.5 of mana: the last three recordings. AC1.7 of Challenge: the two before them. AC2.4 of the active skills: the four before
// those, and the time in which the hero stands or walks on
test('AC1.6: the page shows at once what the rules of the server then do with the same inputs', () => {
    assert.deepEqual(recordings.map(({ name }) => name), [
        'a walk with turns', 'a key changes in a roll', 'an attack in the recovery of the one before', 'a press that is forgotten',
        'a guard and then a roll', 'a roll in a roll, that waits', 'along a wall and into its gap', 'a blow breaks the guard',
        'a guard pressed in a stagger', 'a skill, and a press just before the end of its cooldown',
        'a skill, and a press too long before the end of its cooldown', 'another skill in the recovery of one, and then a strike',
        'the skills of a bow, and one for another weapon',
        'Challenge with a sword, a press in its cooldown, and a strike', 'Challenge with a bow',
        'a spell, and one that there is too little mana for', 'a spell without stamina, and one in its recovery, in its cooldown',
        'a spell that waits for its mana',
    ]);
    for (const recording of recordings) {
        const { name, states } = recording;
        // What no page can know before the server tells it: that a blow breaks the guard, and when a spell that waits for
        // its mana begins. After that the hero needs the time of a correction
        const isWaitForMana = name === 'a spell that waits for its mana';
        const surprisedMs = states.find(({ act, atk }) => act === 'stagger' || (isWaitForMana && atk))?.atMs;
        const isSurprise = (pageMs) => pageMs >= surprisedMs - oneWayMs && pageMs <= surprisedMs + oneWayMs + 150;
        let [furthest, compared] = [0, 0];
        play(recording, (prediction, pageMs) => {
            const drawn = prediction.at(pageMs);
            const known = prediction.state;
            furthest = Math.max(furthest, Math.hypot(drawn.x - known.x, drawn.y - known.y));
            const serverMs = pageMs + oneWayMs;
            if (serverMs % 20 !== 0 || isSurprise(pageMs)) return;
            compared++;
            const at = (ms) => states.findLast(({ atMs }) => atMs <= ms);
            const server = at(serverMs);
            const offPx = Math.hypot(drawn.x - server.x, drawn.y - server.y);
            assert.ok(offPx < 3, `${name}: at ${serverMs} ms it is ${offPx} px off`);
            // An input that comes between two ticks shows up to a tick later on the server
            const near = [server, at(serverMs - 20), at(serverMs + 20)];
            assert.ok(near.some(({ sw, act, atk }) => sw === drawn.sw && act === drawn.act && atk === drawn.atk),
                `${name}: at ${serverMs} ms it is in "${drawn.sw}${drawn.atk}${drawn.act}", and on the server in "${server.sw}${server.atk}${server.act}"`);
        });
        assert.ok(compared > 40, name);
        assert.ok(furthest > 10, `${name}: it is never more than ${furthest} px ahead of the server`);
    }
});

test('AC1.6: a press counts from what the page showed, so on a slow connection it is forgotten sooner', () => {
    // The first attack ends 400 ms after its press, at 1400
    for (const [atMs, isForgotten] of [[1140, true], [1160, true], [1290, true], [1310, false]]) {
        const prediction = newPrediction();
        prediction.setState(stateOf(), 900, 975);
        prediction.note({ n: 1, atMs: 1000, seenMs: 925, type: 'attack' });
        // It arrived at 1075, and the tick after that applied it
        prediction.setState(stateOf({ sw: 'windup', ack: 1, ackMs: 1080, endMs: 1220 }), 1080, 1155);
        prediction.note({ n: 2, atMs, seenMs: atMs - 75, type: 'attack' });
        assert.equal(prediction.at(1410).sw, isForgotten ? '' : 'windup', `pressed ${1400 - atMs} ms before the end`);
    }
});

test('a move that the hero cannot make does not begin on the page', () => {
    for (const [what, changes] of Object.entries({ 'without stamina': { st: 0 }, dead: { dead: true, h: 0 } })) {
        for (const type of ['attack', 'roll']) {
            const prediction = newPrediction();
            prediction.setState(stateOf(changes), 1000, 1000);
            prediction.note({ n: 1, atMs: 1100, seenMs: 1100, type, direction: 0 });
            const { x, sw, act } = prediction.at(1150);
            assert.deepEqual({ x, sw, act }, { x: 100, sw: '', act: '' }, `${type}, ${what}`);
        }
    }
    // In another move it waits
    const prediction = newPrediction();
    prediction.setState(stateOf(), 1000, 1000);
    prediction.note({ n: 1, atMs: 1100, seenMs: 1100, type: 'attack' });
    prediction.note({ n: 2, atMs: 1400, seenMs: 1400, type: 'roll', direction: 0 });
    assert.equal(prediction.at(1490).x, 100);
    assert.equal(prediction.at(1510).act, 'roll');
});

// AC2.4 of the active skills
test('a skill begins at once, and in its cooldown, without a rank or with another weapon the hero walks on', () => {
    const { windupMs, recoveryMs } = moves.skills.bash;
    const after = (changes, skill = 'bash') => {
        const prediction = newPrediction();
        prediction.setState(stateOf({ skills: 'bash:1,heavy:1', cd: '', atk: '', ...changes }), 1000, 1000);
        prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: true });
        prediction.note({ n: 2, atMs: 1100, seenMs: 1100, type: 'skill', skill });
        return prediction;
    };
    const began = after({});
    const { x } = began.at(1100);
    assert.ok(x > 110);
    for (const [ms, sw] of [[1101, 'windup'], [1100 + windupMs - 1, 'windup'], [1100 + windupMs + 1, 'recovery'], [1099 + windupMs + recoveryMs, 'recovery']]) {
        const drawn = began.at(ms);
        assert.deepEqual([drawn.x, drawn.sw, drawn.atk, drawn.startedBy?.skill], [x, sw, 'bash', 'bash'], `at ${ms}`);
    }
    // Then it walks on. Until the server says when the cooldown ends another press does nothing, but a strike does
    assert.ok(began.at(2000).x > x + 20);
    began.note({ n: 3, atMs: 2000, seenMs: 2000, type: 'skill', skill: 'bash' });
    assert.deepEqual([began.at(2050).sw, began.at(2050).atk], ['', '']);
    began.note({ n: 4, atMs: 2050, seenMs: 2050, type: 'attack' });
    assert.deepEqual([began.at(2060).sw, began.at(2060).atk], ['windup', '']);

    for (const [what, changes, skill] of [
        ['a cooldown', { cd: 'heavy:900,bash:5000' }], ['a bow', { wpn: 'bow' }], ['a sword', {}, 'heavy'], ['no rank', { skills: 'heavy:1' }],
        ['a skill that the page does not know', { skills: 'leap:1' }, 'leap'], ['no stamina', { st: 0 }],
    ]) {
        const prediction = after(changes, skill);
        const drawn = prediction.at(1300);
        assert.ok(Math.abs(drawn.x - 151) < 0.01 && drawn.sw === '' && drawn.atk === '', `${what}: it is at ${drawn.x} in "${drawn.sw}"`);
    }
    for (const wpn of ['sword', 'bow']) assert.equal(after({ skills: 'challenge:1', wpn }, 'challenge').at(1300).atk, 'challenge', wpn);
    // A cooldown that is over does not matter, and a press just before the end of one waits
    assert.equal(after({ cd: 'bash:1050' }).at(1110).atk, 'bash');
    const waiting = after({ cd: 'bash:1300' });
    // A state counts from the tick before it
    assert.equal(waiting.at(1279).sw, '');
    assert.equal(waiting.at(1281).atk, 'bash');
});

// AC2.5 of mana
test('a spell begins at once if there is the mana for it, without stamina too, and else the hero walks on', () => {
    const after = (changes, ...casts) => {
        const prediction = newPrediction();
        prediction.setState(stateOf({ skills: 'firebolt:1,fireball:1', cd: '', atk: '', ...changes }), 1000, 1000);
        prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: true });
        casts.forEach(([atMs, skill], i) => prediction.note({ n: i + 2, atMs, seenMs: atMs, type: 'skill', skill }));
        return prediction;
    };
    const cast = [1100, 'firebolt'];
    for (const [what, changes, begins] of [
        ['exactly the cost', { mp: 12 }, true], ['one less', { mp: 11 }, false], ['no stamina', { st: 0 }, true], ['a bow', { wpn: 'bow' }, true],
        // 11.97 mana
        ['Intelligence that makes it cheaper, but not enough', { mp: 11, attrs: 'int:1' }, false], ['the other spell', { mp: 12 }, false, 'fireball'],
        ['enough Intelligence', { mp: 11, attrs: 'int:34' }, true], ['other attributes', { mp: 11, attrs: 'str:34' }, false],
    ]) {
        const prediction = after(changes, what === 'the other spell' ? [1100, 'fireball'] : cast);
        const { x } = prediction.at(1100);
        const drawn = prediction.at(1300);
        assert.equal(drawn.atk !== '', begins, what);
        assert.ok(Math.abs(drawn.x - (begins ? x : 151)) < 0.01, `${what}: it is at ${drawn.x}`);
    }
    // What it has cast since the state is gone, until the server says what there is
    const second = [1750, 'fireball'];
    assert.equal(after({ mp: 36 }, cast, second).at(1800).atk, '');
    assert.equal(after({ mp: 37 }, cast, second).at(1800).atk, 'fireball');
    // With the answer to the first the cost is not taken off again
    const prediction = after({ mp: 37 }, cast);
    prediction.setState(stateOf({ skills: 'firebolt:1,fireball:1', cd: 'firebolt:2600', mp: 25, ack: 2, ackMs: 1120 }), 1720, 1750);
    prediction.note({ n: 3, atMs: 1760, seenMs: 1760, type: 'skill', skill: 'fireball' });
    assert.equal(prediction.at(1770).atk, 'fireball');
});

test('a spell that the page took for too dear shows with the answer of the server, without a jump', () => {
    const prediction = newPrediction();
    const known = { skills: 'firebolt:1', cd: '', atk: '' };
    prediction.setState(stateOf({ ...known, mp: 11 }), 1000, 1075);
    prediction.note({ n: 1, atMs: 1100, seenMs: 1025, type: 'skill', skill: 'firebolt' });
    assert.equal(prediction.at(1200).sw, '');
    prediction.setState(stateOf({ ...known, mp: 0, sw: 'windup', atk: 'firebolt', ack: 1, ackMs: 1180, endMs: 1480 }), 1180, 1255);
    const { sw, atk, x } = prediction.at(1260);
    assert.deepEqual([sw, atk, x], ['windup', 'firebolt', 100]);
});

test('a swing of a weapon that this page does not know ends when the server says so', () => {
    const prediction = new Prediction(open, () => null);
    prediction.start(moves);
    const state = { wpn: 'halberd', ack: 1, ackMs: 1020 };
    prediction.setState(stateOf({ wpn: 'halberd' }), 1000, 1000);
    prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'attack' });
    assert.equal(prediction.at(1010).sw, '');
    prediction.setState(stateOf({ ...state, sw: 'windup', endMs: 1200 }), 1020, 1020);
    prediction.note({ n: 2, atMs: 1050, seenMs: 1050, type: 'key', key: 'D', isDown: true });
    assert.equal(prediction.at(1100).sw, 'windup');
    assert.deepEqual([prediction.at(1400).sw, prediction.at(1400).x], ['recovery', 100]);
    prediction.setState(stateOf({ ...state, ack: 2, ackMs: 1060 }), 1500, 1500);
    assert.ok(prediction.at(1600).x > 110);
});

test('AC1.4: a hero that is up to 60 px elsewhere than predicted gets there within 150 ms without a jump', () => {
    for (const [offX, offY] of [[60, 0], [-36, 48], [5, 5]]) {
        const prediction = newPrediction();
        prediction.note({ n: 1, atMs: 980, seenMs: 980, type: 'key', key: 'D', isDown: false });
        prediction.setState(stateOf({ ack: 1, ackMs: 1000 }), 1000, 1000);
        prediction.at(1500);
        prediction.setState(stateOf({ x: 100 + offX, y: 100 + offY, ack: 1, ackMs: 1000 }), 1500, 1500);
        let last = { x: 100, y: 100 };
        for (let ms = 1500; ms <= 1650; ms += 10) {
            const { x, y } = prediction.at(ms);
            assert.ok(Math.hypot(x - last.x, y - last.y) <= 60 / 15 + 1e-9, `it jumps to ${x}, ${y} at ${ms}`);
            last = { x, y };
        }
        assert.ok(Math.hypot(last.x - 100 - offX, last.y - 100 - offY) < 1e-9);
    }

    // Also if states go on coming, as while it walks
    const prediction = newPrediction();
    prediction.setState(stateOf(), 1000, 1000);
    prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: true });
    const walked = (ms) => 100 + 170 * (ms - 1000) / 1000;
    for (let ms = 1020; ms <= 1400; ms += 20) {
        const offX = ms >= 1200 ? 50 : 0;
        prediction.setState(stateOf({ x: walked(ms) + offX, dx: 170, ack: 1, ackMs: 1020 }), ms, ms);
        const { x } = prediction.at(ms);
        const left = ms >= 1200 ? 50 * Math.max(0, 1 - (ms - 1200) / 150) : 0;
        assert.ok(Math.abs(x - (walked(ms) + offX - left)) < 0.01, `at ${ms} it is at ${x}`);
    }
});

test('AC1.4: further away, back to life, after a reset or in a new role the hero is there at once', () => {
    const before = stateOf({ ack: 1, ackMs: 1000 });
    const cases = {
        'more than 60 px away': [before, { ...before, x: 161 }],
        'back to life': [{ ...before, dead: true }, { ...before, x: 130 }],
        'a reset': [before, { ...before, x: 130, ack: 0, ackMs: 0 }],
        'a reset before the first input has arrived': [stateOf(), stateOf({ x: 130 })],
    };
    for (const [what, [first, next]] of Object.entries(cases)) {
        const prediction = newPrediction();
        prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: false });
        prediction.setState(first, 1100, 1100);
        prediction.at(1500);
        prediction.setState(next, 1500, 1500);
        assert.equal(prediction.at(1500).x, next.x, what);
    }
    const prediction = newPrediction();
    prediction.setState(stateOf(), 1000, 1000);
    prediction.leave();
    assert.equal(prediction.at(1200), null);
    prediction.setState(stateOf({ x: 130 }), 1500, 1500);
    assert.equal(prediction.at(1500).x, 130, 'a player again');
});

test('a reset lets go of the keys that the server held, but not of a press on its way', () => {
    const prediction = newPrediction();
    prediction.setState(stateOf(), 900, 950);
    prediction.note({ n: 1, atMs: 1000, seenMs: 950, type: 'key', key: 'D', isDown: true });
    prediction.setState(stateOf({ x: 103.4, dx: 170, ack: 1, ackMs: 1060 }), 1060, 1110);
    prediction.setState(stateOf({ x: 300 }), 1500, 1550);
    assert.equal(prediction.at(1700).x, 300);

    prediction.note({ n: 2, atMs: 1800, seenMs: 1750, type: 'key', key: 'S', isDown: true });
    const { x, y } = prediction.at(1900);
    assert.equal(x, 300);
    assert.ok(Math.abs(y - 117) < 0.01);
});

test('AC1.5: a staggered or dead hero does not move, whatever its player holds', () => {
    for (const [what, changes] of Object.entries({
        staggered: { act: 'stagger', endMs: 2000, st: 0 }, dead: { dead: true, h: 0 },
    })) {
        const prediction = newPrediction();
        prediction.setState(stateOf(), 1000, 1000);
        prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: true });
        const { x: walkedTo } = prediction.at(1200);
        assert.ok(walkedTo > 130);
        prediction.setState(stateOf({ x: walkedTo, ack: 1, ackMs: 1020, ...changes }), 1200, 1200);
        prediction.note({ n: 2, atMs: 1250, seenMs: 1250, type: 'key', key: 'S', isDown: true });
        prediction.note({ n: 3, atMs: 1300, seenMs: 1300, type: 'roll', direction: 0 });
        for (let ms = 1200; ms <= 1950; ms += 50) {
            const { x, y } = prediction.at(ms);
            assert.ok(Math.abs(x - walkedTo) < 0.01 && y === 100, `${what}: at ${ms} it is at ${x}, ${y}`);
        }
    }
});

test('AC1.7: without a connection the hero stands where the newest state says, and the numbers begin anew', () => {
    const prediction = newPrediction();
    prediction.setState(stateOf(), 1000, 1000);
    assert.equal(prediction.nextNumber(), 1);
    prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: true });
    prediction.setState(stateOf({ x: 120, dx: 170, ack: 1, ackMs: 1020 }), 1100, 1150);
    assert.ok(prediction.at(1200).x > 120);
    prediction.stop();
    for (const ms of [1200, 1500, 9000]) assert.equal(prediction.at(ms).x, 120);

    prediction.start(moves);
    assert.equal(prediction.at(9000).x, 120);
    // The key is still held, and is sent again before the first update
    assert.equal(prediction.nextNumber(), 1);
    prediction.note({ n: 1, atMs: 9000, seenMs: null, type: 'key', key: 'D', isDown: true });
    prediction.setState(stateOf({ x: 120 }), 9000, 9040);
    assert.ok(Math.abs(prediction.at(9240).x - (120 + 0.24 * 170)) < 0.01);
});

test('AC1.7: a hero that walks stops after a second without news, and goes on from the next state', () => {
    const prediction = newPrediction();
    prediction.setState(stateOf(), 1000, 1000);
    prediction.note({ n: 1, atMs: 1000, seenMs: 1000, type: 'key', key: 'D', isDown: true });
    prediction.setState(stateOf({ x: 103.4, dx: 170, ack: 1, ackMs: 1020 }), 1020, 1020);
    const { x } = prediction.at(2020);
    assert.equal(prediction.at(5000).x, x);
    prediction.setState(stateOf({ x: 780, dx: 170, ack: 1, ackMs: 1020 }), 5000, 5000);
    assert.equal(prediction.at(5000).x, 780);
    // One that has stood for long moves at once
    const idle = newPrediction();
    idle.setState(stateOf(), 1000, 1000);
    idle.at(60_000);
    idle.note({ n: 1, atMs: 60_000, seenMs: 60_000, type: 'key', key: 'D', isDown: true });
    assert.ok(Math.abs(idle.at(60_050).x - 108.5) < 0.01);
});

test('numbers that another page of the same player gave show nothing about the inputs of this one', () => {
    const prediction = newPrediction();
    prediction.setState(stateOf({ ack: 7, ackMs: 900 }), 1000, 1000);
    assert.equal(prediction.at(1000), null);
    assert.equal(prediction.nextNumber(), null);
});

// The game after its rejoin, with a clock that the test sets, a full update applied, and what it has sent so far
async function startedGame(t, { moves: ownMoves = moves } = {}) {
    const clock = { ms: 1000 };
    t.mock.method(performance, 'now', () => clock.ms);
    const input = await loadGameWithInput(t);
    const { game } = input;
    let seq = 0;
    const update = (changes, { atSeq = ++seq, simTimeMs = clock.ms, ...rest } = {}) => game.handleGameStateUpdate({
        seq: atSeq, simTimeMs, objectStates: { [PLAYER_ID]: heroState(PLAYER_ID, stateOf(changes)) }, ...rest,
    });
    const rejoin = () => game.handleRejoinGameResponse({ success: true, playerId: PLAYER_ID, moves: ownMoves });
    rejoin();
    update({}, { fullUpdate: true });
    input.sent();
    const drawnAt = (ms) => {
        clock.ms = ms;
        return game.gameStateManager.gameObjects[PLAYER_ID].interpPosition(ms);
    };
    return { ...input, clock, update, rejoin, drawnAt };
}

// Holds the keys that walk to the east, and to there alone. The server gets three messages for them: D and S, and S again
// as it is let go
const walkEast = (press) => ['s', 'd'].forEach(key => press(key));
const EAST = 3;

test('AC1.7: updates in the wrong order leave the hero where the newest one says', async (t) => {
    const { drawnAt, press, update } = await startedGame(t);
    walkEast(press);
    drawnAt(1100);
    update({ x: 117, dx: 170, ack: EAST, ackMs: 1020 }, { atSeq: 9 });
    const { predictedX } = drawnAt(1100);
    assert.ok(Math.abs(predictedX - 117) < 1, `it is at ${predictedX}`);
    // Older ones, from before the press and from the middle of the walk
    update({ x: 100 }, { atSeq: 5, simTimeMs: 1000 });
    update({ x: 107, dx: 170, ack: EAST, ackMs: 1020 }, { atSeq: 7, simTimeMs: 1040 });
    assert.equal(drawnAt(1100).predictedX, predictedX);
    assert.ok(Math.abs(drawnAt(1300).predictedX - 151) < 1);
});

test('AC1.7: as the connection is lost, a hero that walks stands where the newest state says', async (t) => {
    const { drawnAt, game, press, update } = await startedGame(t);
    walkEast(press);
    update({ x: 117, dx: 170, ack: EAST, ackMs: 1020 }, { simTimeMs: 1100 });
    assert.ok(drawnAt(1150).predictedX > 118);
    game.socket.onclose({ code: 1000, reason: '' });
    for (const ms of [1150, 1300, 1900]) assert.equal(drawnAt(ms).predictedX, 117);
});

test('AC1.4: a hero that was gone meanwhile is at once where the server has it', async (t) => {
    const { drawnAt, game, press, update } = await startedGame(t);
    const walked = { ack: 2, ackMs: 1020 };
    press('w');
    update(walked);
    drawnAt(1100);
    update({}, { objectStates: { [PLAYER_ID]: null } });
    assert.equal(game.gameStateManager.gameObjects[PLAYER_ID], undefined);
    update({ ...walked, x: 130 });
    assert.equal(drawnAt(1100).predictedX, 130);
});

test('the swing of an attack begins with its press, and not again as the server shows it', async (t) => {
    const { drawnAt, game, press, sent, update } = await startedGame(t);
    game.gameStateManager.handleMouseMove(100, 300);
    drawnAt(1050);
    game.attack({ x: 100, y: 300 });
    assert.equal(sent().at(-1).payload.n, 1);
    drawnAt(1060);
    const hero = game.gameStateManager.gameObjects[PLAYER_ID];
    assert.equal(hero.shown.sw, 'windup');
    assert.equal(hero.swingStartMs, 1060);
    drawnAt(1130);
    update({ sw: 'windup', ack: 1, ackMs: 1060, endMs: 1200 }, { simTimeMs: 1060 });
    assert.equal(hero.serverState.sw, 'windup');
    drawnAt(1140);
    assert.equal(hero.swingStartMs, 1060);
});

test('the inputs that move the hero have numbers, which begin anew after a rejoin', async (t) => {
    const { game, press, release, rejoin, sent, clock } = await startedGame(t);
    const withNumber = ({ type, payload }, n, seenMs = clock.ms) => ({ type, payload: { ...payload, n, ...(seenMs && { seenMs }) } });
    press('w');
    press('d');
    press(' ');
    game.attack({ x: 5, y: 6 });
    game.pressGuard('mouse');
    game.pickUp();
    release('w');
    const messages = sent().filter(({ type }) => type !== 'ClientState');
    // Up on the screen is A and W for the server, and up to the right W alone. To the right again, it gets D for it
    const [a, w] = ['A', 'W'].map(key => keyMessage(key, true));
    assert.deepEqual(messages.slice(0, 3), [withNumber(a, 1), withNumber(w, 2), withNumber(keyMessage('A', false), 3)]);
    assert.deepEqual(messages[3], withNumber(dodgeMessage(-Math.PI / 2), 4));
    assert.deepEqual(messages.map(({ payload }) => payload.n), [1, 2, 3, 4, 5, 6, undefined, 7]);

    game.releaseGuard('mouse');
    sent();
    rejoin();
    assert.deepEqual(sent(), walkMessages('D', true).map((message, i) => withNumber(message, i + 1, null)));
});

test('in another zone the numbers go on, so that inputs that were on their way there do not end the prediction', async (t) => {
    const { game, press, sent, clock, drawnAt, update } = await startedGame(t);
    const enter = (roomId) => game.handleRejoinGameResponse({ success: true, playerId: PLAYER_ID, roomId, moves });
    walkEast(press);
    press(' ');
    assert.deepEqual(sent().map(({ payload }) => payload.n), [1, 2, 3, 4]);
    const { prediction } = game.gameStateManager;
    enter('moor');
    assert.deepEqual(sent(), [{ type: 'Key', payload: { key: 'D', isDown: true, n: 5 } }]);
    assert.equal(prediction.at(clock.ms), null, 'nothing is known of the hero in the new zone');

    // The roll has come there first
    update({ x: 300 }, { atSeq: 1, fullUpdate: true });
    clock.ms = 1040;
    update({ x: 300, ack: 4, ackMs: 1040 }, { atSeq: 2, simTimeMs: 1040 });
    assert.ok(drawnAt(1100).predictedX > 300, 'the hero walks before the server has said so');

    enter('moor');
    assert.equal(sent()[0].payload.n, 1, 'and after a rejoin in the same zone they begin anew');
});

test('without moves, as in a training room, the page sends no numbers and draws the hero as the server says', async (t) => {
    const { drawnAt, press, sent } = await startedGame(t, { moves: null });
    press('d');
    assert.equal(sent()[0].payload.n, undefined);
    assert.equal(drawnAt(1200).predictedX, 100);
});

test('the pose, the aim and the camera of the own hero follow the prediction, and its state does not', async (t) => {
    const { clock, drawnAt, game, press, sent } = await startedGame(t);
    const { gameStateManager } = game;
    const hero = gameStateManager.gameObjects[PLAYER_ID];
    gameStateManager.setWorldSize(4000, 4000);
    gameStateManager.handleMouseMove(100, 300);
    walkEast(press);
    drawnAt(1100);
    gameStateManager.updateAim(clock.ms);
    const drawn = hero.place(clock.ms);
    assert.ok(Math.abs(drawn.x - 117) < 0.01);
    assert.ok(Math.abs(wrapAngle(hero.clientState.dir - Math.atan2(300 - drawn.y, 100 - drawn.x))) < 1e-9, 'it aims from where it is drawn');
    assert.ok(hero.shown.dx > 0);

    press(' ');
    assert.equal(sent().at(-1).payload.direction, 0);
    drawnAt(1150);
    assert.equal(hero.shown.act, 'roll');
    assert.equal(hero.rollStartMs, 1150);
    assert.equal(hero.rollFacing, 0, 'east');
    assert.equal(hero.serverState.act, '');
    assert.equal(hero.serverState.x, 100);
    // It looks where it did as the roll began, also if the aim moves on
    const dir = hero.direction();
    gameStateManager.handleMouseMove(-500, 100);
    gameStateManager.updateAim(clock.ms);
    assert.equal(hero.direction(), dir);

    // In the middle of the canvas
    gameStateManager.setCanvasSize(100, 60);
    gameStateManager.updateCamera(clock.ms, 1);
    const { predictedX, predictedY } = drawnAt(1150);
    const { x, y } = gameStateManager.camera.toCanvas({ x: predictedX, y: predictedY });
    assert.ok(Math.abs(x - 50) < 1 && Math.abs(y - 30) < 1, `${x}, ${y}`);
});

test('the prediction walks along the blocks that the page holds, also along new ones', async (t) => {
    const { drawnAt, game, press, update } = await startedGame(t);
    const block = (left) => ({ objectType: 'block', id: 'b', pts: [[left, 0], [left + 20, 0], [left + 20, 200], [left, 200]].map(([X, Y]) => ({ X, Y })) });
    const hero = heroState(PLAYER_ID, stateOf());
    game.handleGameStateUpdate({ seq: 50, simTimeMs: 1000, fullUpdate: true, objectStates: { [PLAYER_ID]: hero, b: block(130) } });
    walkEast(press);
    assert.ok(Math.abs(drawnAt(1500).predictedX - 116) < 0.01);
    game.handleGameStateUpdate({ seq: 51, simTimeMs: 1500, objectStates: { b: block(200) } });
    assert.ok(Math.abs(drawnAt(1700).predictedX - 150) < 0.01);
    update({ x: 186, ack: EAST, ackMs: 1020 }, { atSeq: 52, simTimeMs: 1700 });
    assert.ok(Math.abs(drawnAt(1900).predictedX - 186) < 0.01);
});

test('AC1.1: the prediction stops at a closed gate, and goes on through it once it is open', async (t) => {
    const { drawnAt, game, press } = await startedGame(t);
    const gate = (open) => ({ objectType: 'gate', id: 'g', open, pts: [[130, 0], [150, 0], [150, 200], [130, 200]].map(([X, Y]) => ({ X, Y })) });
    const hero = heroState(PLAYER_ID, stateOf());
    game.handleGameStateUpdate({ seq: 50, simTimeMs: 1000, fullUpdate: true, objectStates: { [PLAYER_ID]: hero, g: gate(false) } });
    press('d');
    assert.ok(Math.abs(drawnAt(1500).predictedX - 116) < 0.01);
    game.handleGameStateUpdate({ seq: 51, simTimeMs: 1500, objectStates: { g: gate(true) } });
    assert.ok(drawnAt(1700).predictedX > 140);
});
