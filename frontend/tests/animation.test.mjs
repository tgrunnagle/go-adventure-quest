import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';

import { Animation, CHARGE_STEP_MS, WALK_CYCLE_PX } from '../public/Animation.js';
import { RENDERERS } from '../public/game_objects/registry.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { actorFrameAt, LAYERS } from './actor-frames.mjs';
import { FRAMES, sprites } from '../public/Sprites.js';
import { assertNear, FakeCanvas, heroState, installFakeBrowser } from './fake-browser.mjs';

installFakeBrowser();
sprites.colouredSheet = layer => ({ sheet: layer });
beforeEach(() => { sprites.images = Object.fromEntries(['quest', ...LAYERS].map(sheet => [sheet, { sheet }])); });

const START_MS = 5000;
const hero = (state) => heroState('ann', { objectType: 'hero', x: 1000, y: 700, dir: 0, dx: 0, dy: 0, act: '', sw: '', atk: '', ...state });
const enemy = (kind, state) => hero({ objectType: 'enemy', kind, atk: undefined, ...state });
const drawnActor = (state) => new (RENDERERS.get(state.objectType))(state);

// Of a layer of a hero its name, its clip and the number of its frame
const frameOf = ([image, x, y]) => {
    const held = actorFrameAt(image?.sheet, x, y);
    return held ? `${held.layer} ${held.clip} ${held.frame}` : frameInQuest(image, x, y);
};
const frameInQuest = (image, x, y) => Object.keys(FRAMES).find(name => FRAMES[name].sheet === image?.sheet && FRAMES[name].x === x && FRAMES[name].y === y);
// All that an actor draws of itself at a time of the page, each thing as a text with its place and its transform, and the
// names of its frames
const picture = (actor, nowMs) => {
    const { ctx } = new FakeCanvas();
    actor.renderGround(ctx, nowMs);
    actor.render(ctx, nowMs);
    return {
        text: JSON.stringify([ctx.drawn, ctx.strokes, ctx.polygons], (_, value) => (typeof value === 'number' ? Math.round(value * 1e6) / 1e6 + 0 : value)),
        frames: ctx.drawn.filter(({ name }) => name === 'drawImage').map(({ args }) => frameOf(args)).filter(Boolean),
    };
};
// The pictures of a part that takes partMs, at so many times from its start to its end, as far apart as each other
const film = (state, part, partMs, count = 41) => {
    const key = part === 'roll' || part === 'recover' ? 'act' : 'sw';
    const actor = drawnActor({ ...state, [key]: part, endMs: START_MS + partMs, partMs });
    return Array.from({ length: count }, (_, i) => {
        const nowMs = START_MS + partMs * i / (count - 1);
        actor.animate(nowMs, nowMs);
        return { ...picture(actor, nowMs), progress: actor.animation.progress };
    });
};

const numbered = (name, first, count) => Array.from({ length: count }, (_, i) => `${name} ${first + i}`);
// The frames of the body and of the weapon in a clip whose wind-up and recovery have so many, and in the wind-up something else
const held = (wpn, clip, windup, recovery, ...others) => {
    const inBoth = (first, count) => ['hero', wpn].flatMap(layer => numbered(`${layer} ${clip}`, first, count));
    return { windup: [...inBoth(0, windup), ...others], recovery: inBoth(windup, recovery) };
};
// Each mechanic of an attack, and of a roll, with the frames of its parts beside those of the body
const MECHANICS = [
    ['a sweep of a sword', hero({ wpn: 'sword' }), held('sword', 'strike', 4, 6)],
    ['a sweep of a greatsword', hero({ wpn: 'greatsword' }), held('greatsword', 'strikeTwo', 4, 6)],
    ['Bash', hero({ wpn: 'longsword', atk: 'bash' }), held('longsword', 'bash', 4, 6)],
    ['Whirl', hero({ wpn: 'sword', atk: 'whirl' }), held('sword', 'whirl', 4, 6)],
    ['a bolt of a bow', hero({ wpn: 'bow' }), held('bow', 'shot', 5, 3)],
    ['Heavy Shot', hero({ wpn: 'bow', atk: 'heavy' }), held('bow', 'shot', 5, 3)],
    ['a taunt', hero({ wpn: 'sword', atk: 'challenge', skills: 'challenge:1' }), held('sword', 'raise', 4, 4)],
    ['a bolt of a spell', hero({ wpn: 'sword', atk: 'firebolt' }), held('sword', 'cast', 4, 4, 'firebolt')],
    ['a nova', hero({ wpn: 'sword', atk: 'nova' }), held('sword', 'raise', 4, 4)],
    ['a chain', hero({ wpn: 'sword', atk: 'chain' }), held('sword', 'raise', 4, 4, 'lightning')],
    ['a sweep of a skeleton', enemy('skeleton'), { windup: ['boneClub'], recovery: ['boneClub'] }],
    ['a bolt of an archer', enemy('archer'), { windup: ['archerBow1', 'archerBow2'], recovery: ['archerBow0'] }],
    ['a charge of a brute', enemy('brute', { rad: 22 }), { windup: ['maul'], recovery: ['maul'] }],
    ['a sweep of the Warden', enemy('warden', { rad: 26, atk: 'sweep' }), { windup: ['glaive'], recovery: ['glaive'] }],
    ['a charge of the Warden', enemy('warden', { rad: 26, atk: 'charge' }), { windup: ['glaive'], recovery: ['glaive'] }],
    ['a roll', hero({ dx: 1e-9 }), { roll: numbered('hero roll', 0, 8), recover: numbered('hero crouch', 0, 2) }],
];
const BODY = /^(skeleton|archer|brute|bruteLow|warden|wardenLow)(Down|Up)?(Side)?0$/;

// no e2e because it needs exact times
test('AC2.2: a part twice as long shows each frame twice as long and changes nothing else, and every frame is one of its part', () => {
    for (const [what, state, parts] of MECHANICS) for (const [part, frames] of Object.entries(parts)) {
        const [once, twice] = [450, 900].map(partMs => film(state, part, partMs));
        assert.deepEqual(twice, once, `${what}, ${part}`);
        const seen = new Set(once.flatMap(shown => shown.frames));
        assert.deepEqual([...seen].filter(name => !BODY.test(name)).sort(), [...frames].sort(), `${what}, ${part}`);
        assert.ok(once.every(shown => shown.frames.length > 0), `${what}, ${part}: always something`);
        assert.deepEqual([once[0].progress, once.at(-1).progress], [0, 1]);
    }
    // A test of frames that never change would show nothing: what moves, moves
    const changes = (state, part) => new Set(film(state, part, 450).map(({ text }) => text)).size;
    assert.ok(changes(enemy('skeleton'), 'windup') > 35 && changes(enemy('skeleton'), 'recovery') > 35);
    assert.deepEqual([changes(hero({ wpn: 'sword' }), 'windup'), changes(hero({ wpn: 'sword' }), 'recovery')], [4, 6]);
    assert.equal(changes(hero({ dx: 1e-9 }), 'roll'), 8);

    // Also before its start and after its end, and a bow is fully drawn from 80% on
    const drawnAt = (progress) => {
        const archer = drawnActor(enemy('archer', { sw: 'windup', endMs: 1000 * (1 - progress), partMs: 1000 }));
        archer.animate(START_MS, 0);
        return picture(archer, START_MS).frames.at(-1);
    };
    assert.deepEqual([-1, 0, 0.79, 0.81, 1, 7].map(drawnAt), ['archerBow1', 'archerBow1', 'archerBow1', 'archerBow2', 'archerBow2', 'archerBow2']);
});

// A page with one enemy or other hero, which gets a state at a time of the page, and frames in the order of their times
const pageWith = (state) => {
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.setWorldSize(2000, 1500);
    let seq = 0;
    const update = (changes, simTimeMs) => manager.handleGameStateUpdate({
        seq: ++seq, fullUpdate: seq === 1, simTimeMs, objectStates: { ann: { ...state, ...changes } },
    });
    update({}, 0);
    return {
        update,
        // What shows at a time of the page that shows a sim time
        frame: (nowMs, simMs) => {
            manager.render(new FakeCanvas(800, 600).ctx, nowMs, simMs);
            const { ann } = manager.gameObjects;
            const { part, progress } = ann.animation;
            // A hero goes on by frames, and an enemy by the angle of its weapon
            return { part, progress, ...(ann.weaponPose ? { angle: -ann.weaponPose(ann.shown.sw, progress).angle } : { frame: ann.pictureAt(0).frame }) };
        },
    };
};

// no e2e because it needs exact times
test('AC2.3: a page that gets a wind-up when half of it is over shows its middle, and holds its last frame until a late state', () => {
    for (const state of [enemy('skeleton'), hero({ wpn: 'greatsword' })]) {
        const page = pageWith(state);
        page.update({ sw: 'windup', endMs: 10600, partMs: 600 }, 10300);
        const middle = page.frame(2000, 10300);
        assertNear(middle.progress, 0.5, 'the progress');
        const last = page.frame(2300, 10600);
        assert.equal(last.progress, 1);
        if (state.objectType === 'hero') assert.deepEqual([middle.frame, last.frame], [2, 3]);
        else assert.ok(last.angle > middle.angle);
        for (const lateMs of [20, 60, 100]) assert.deepEqual(page.frame(2300 + lateMs, 10600 + lateMs), last);
        // The blow goes on from there, as far as it is
        page.update({ sw: 'recovery', endMs: 11000, partMs: 400 }, 10700);
        assertNear(page.frame(2401, 10700).progress, 0.25, 'the recovery');
    }
});

// no e2e because it needs exact times
test('a wind-up with a later end than the last one starts again, also when no state between them showed another part', () => {
    for (const state of [enemy('skeleton'), hero({ wpn: 'sword' })]) {
        const page = pageWith(state);
        page.update({ sw: 'windup', endMs: 1600, partMs: 600 }, 1000);
        page.frame(2000, 1000);
        assert.equal(page.frame(2600, 1600).progress, 1);
        page.update({ sw: 'windup', endMs: 2600, partMs: 600 }, 2000);
        assertNear(page.frame(3150, 2150).progress, 0.25, 'the second wind-up');
    }
});

// no e2e because it needs exact times
test('AC2.4: a change of weapon or of a point in an attack leaves the running clip alone, and the next has its new length', () => {
    for (const changes of [{ wpn: 'longsword', times: 'sword:140:260,longsword:240:460' }, { attrs: 'str:5', times: 'sword+bash:300:400:3900' }]) {
        const page = pageWith(hero({ wpn: 'sword' }));
        const part = { sw: 'windup', endMs: 1140, partMs: 140 };
        page.update(part, 1000);
        const before = [0, 30, 69].map(ms => page.frame(2000 + ms, 1000 + ms)).at(-1);
        page.update({ ...part, ...changes }, 1070);
        const after = page.frame(2070, 1070);
        assertNear(after.progress, 0.5, 'the progress goes on');
        assert.deepEqual([before.frame, after.frame], [1, 2]);
        page.update({ ...changes, sw: 'recovery', endMs: 1400, partMs: 260 }, 1140);
        page.frame(2140, 1140);
        page.update({ ...changes }, 1400);
        page.frame(2400, 1400);
        page.update({ ...changes, sw: 'windup', endMs: 1740, partMs: 240 }, 1500);
        assert.equal(page.frame(2500, 1500).progress, 0);
        assertNear(page.frame(2620, 1620).progress, 0.5, 'the next one');
    }
});

// no e2e because it needs exact places
test('AC2.5: a walk of 56 px shows each frame once at any speed, and in reverse order away from where the hero looks', () => {
    assert.equal(WALK_CYCLE_PX, 56);
    const EIGHT = [0, 1, 2, 3, 4, 5, 6, 7];
    // The frames of a walk of a length, each once for as long as it shows
    const stepsOf = (speed, dir, way, lengthPx = 56) => {
        const ann = drawnActor(hero({ dir, dx: speed * Math.cos(way), dy: speed * Math.sin(way) }));
        const startMs = ann.clientState.lastUpdateFromServer;
        const steps = [];
        for (let px = 0; px < lengthPx - 0.01; px += 0.9) {
            const nowMs = startMs + 1000 * px / speed;
            ann.animate(nowMs, nowMs);
            const step = Number(picture(ann, nowMs).frames.find(name => name.startsWith('hero walk')).at(-1));
            if (steps.at(-1)?.step === step) steps.at(-1).count++;
            else steps.push({ step, count: 1 });
        }
        return steps;
    };
    for (const speed of [70, 85, 170, 400]) for (const way of [0, 1, 2.5, -2]) {
        for (const turned of [0, 1, -1.5]) {
            const steps = stepsOf(speed, way + turned, way);
            assert.deepEqual(steps.map(({ step }) => step), EIGHT, `${speed} px/s, turned by ${turned}`);
            const counts = steps.map(({ count }) => count);
            assert.ok(Math.max(...counts) - Math.min(...counts) <= 2, `as long as each other: ${JSON.stringify(steps)}`);
        }
        // Backwards it ends with the frame that it begins with forwards, after the first moment in which it stands there
        assert.deepEqual(stepsOf(speed, way + Math.PI, way).map(({ step }) => step), [0, ...EIGHT.toReversed()], `${speed} px/s backwards`);
    }

    // The same on the animation itself, whose way runs back. Standing begins a new walk
    const walked = new Animation();
    for (const x of [0, 10, 20]) walked.walk({ x, y: 0 }, 100, 0, Math.PI);
    assert.equal(walked.wayPx, -20);
    walked.walk({ x: 20, y: 0 }, 0, 0, Math.PI);
    assert.deepEqual([walked.wayPx, walked.step], [0, 0]);
    // What puts it back a bit does not take the step back, and a jump to elsewhere is no walk
    for (const x of [20, 49, 47, 48, 49.5]) {
        walked.walk({ x, y: 0 }, 100, 0, 0);
        assert.equal(walked.step, x > 48 || walked.wayPx >= 28 ? 1 : 0);
    }
    assert.equal(walked.wayPx, 29.5);
    walked.walk({ x: 900, y: 0 }, 100, 0, 0);
    assert.equal(walked.wayPx, 29.5);
});

// no e2e because it needs exact times
test('the strike of a charge is a loop with a time of its own at any speed, which ends with the state', () => {
    for (const [kind, atk, body] of [['brute', undefined, 'bruteLow'], ['warden', 'charge', 'wardenLow']]) for (const speed of [200, 450]) {
        const bull = drawnActor(enemy(kind, { atk, rad: 22, sw: 'strike', dx: speed, endMs: 0, partMs: 0 }));
        const startMs = bull.clientState.lastUpdateFromServer;
        const frameAt = (ms) => {
            bull.animate(startMs + ms, 7000 + ms);
            return picture(bull, startMs + ms).frames.find(name => name.startsWith(body));
        };
        const steps = [0, 0.9, 1.1, 1.9, 2.1, 3.1].map(share => frameAt(share * CHARGE_STEP_MS).at(-1));
        assert.deepEqual(steps, ['0', '0', '1', '1', '0', '1'], `${kind} at ${speed} px/s`);
        bull.setServerState({ ...bull.serverState, sw: 'recovery', dx: 0, endMs: 9000, partMs: 1200 });
        bull.animate(startMs + 600, 7800);
        assert.equal(bull.animation.step, 0);
    }
});

// no e2e because the main path has no such room
test('AC2.6: with a clock 10 times as fast nothing throws or goes back within a part, and after a rejoin a clip goes on with the first sim time', () => {
    const page = pageWith(hero({ wpn: 'sword' }));
    const parts = [['sw', 'windup', 140], ['sw', 'recovery', 260], ['act', 'roll', 400], ['act', 'recover', 250], ['', '', 300]];
    let [simMs, endMs, i, last] = [1000, 1000, -1, null];
    // An update every 20 ms of the page, which is 200 ms of the sim clock. Between two of them the page counts by its own clock.
    // Now and then the room stands still for 100 ms, in which the page counts too far
    let [known, cameAtMs] = [0, 0];
    const seen = new Set();
    let corrections = 0;
    for (let nowMs = 2000; nowMs < 6000; nowMs += 4) {
        const update = nowMs / 20 % 12;
        if (Number.isInteger(update) && (update === 0 || update > 5)) {
            simMs += update === 6 ? 10 : 200;
            while (endMs <= simMs) endMs += parts[i = (i + 1) % parts.length][2];
            const [key, name, partMs] = parts[i];
            page.update(key ? { [key]: name, endMs, partMs } : {}, simMs);
            [known, cameAtMs] = [simMs, nowMs];
        }
        const shown = { ...page.frame(nowMs, known + nowMs - cameAtMs), endMs, simMs: known + nowMs - cameAtMs };
        assert.ok(shown.progress >= 0 && shown.progress <= 1);
        if (last && last.part === shown.part && last.endMs === shown.endMs) {
            if (shown.part && shown.simMs < last.simMs) corrections++;
            assert.ok(shown.progress >= last.progress, `${shown.part} from ${last.progress} to ${shown.progress}`);
        }
        seen.add(shown.part);
        last = shown;
    }
    assert.ok(corrections > 3, `the clock goes back in a part ${corrections} times`);
    assert.deepEqual([...seen].sort(), ['', 'recover', 'recovery', 'roll', 'windup']);

    // After a rejoin: the page has the state before it knows the sim time, and runs on from there
    const rejoined = pageWith(enemy('skeleton'));
    rejoined.update({ sw: 'windup', endMs: 9450, partMs: 450 }, undefined);
    assert.equal(rejoined.frame(3000, null).progress, 0);
    assertNear(rejoined.frame(3045, null).progress, 0.1, 'without a sim time');
    assertNear(rejoined.frame(3060, 9225).progress, 0.5, 'with the first one');

    // A state without the keys has a length all the same
    const untimed = pageWith(enemy('skeleton', { endMs: undefined, partMs: undefined }));
    untimed.update({ sw: 'windup' }, 100);
    const progresses = [0, 100, 200, 5000].map(ms => untimed.frame(3000 + ms, 100 + ms).progress);
    assert.equal(progresses[0], 0);
    assert.ok(progresses[1] > 0 && progresses[2] > progresses[1] && progresses[2] < 1 && progresses[3] === 1, String(progresses));
});
