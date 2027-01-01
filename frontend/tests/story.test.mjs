import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';

import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { sprites } from '../public/Sprites.js';
import { FakeCanvas, fakeClock, heroState, installFakeBrowser, statesById } from './fake-browser.mjs';

installFakeBrowser();

beforeEach(() => { sprites.images = {}; });

const FIRST = 'Cross the Moor';
const SECOND = 'Rest at the fire';
const WORDS = 'Then you hold it.';

// A manager on an 800x600 canvas whose player is ann, with a function that gives her hero a goal and the page events
const storyOf = (goal) => {
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.setWorldSize(2000, 1500);
    manager.setCurrentPlayerObjectId('ann');
    const update = (goal, ...events) => manager.handleGameStateUpdate({ fullUpdate: true, objectStates: statesById(heroState('ann', { goal })), events });
    update(goal);
    return { manager, update };
};
const spoke = { type: 'actor_spoke', data: { objectID: 'warden', text: WORDS } };
const drawnAt = (manager, now) => {
    const { ctx } = new FakeCanvas(800, 600);
    manager.render(ctx, now);
    return ctx.drawn;
};
// The texts of the main quest in a frame: all those of its colours or its font
const textsAt = (manager, now) => drawnAt(manager, now)
    .filter(({ name, font, fillStyle }) => name === 'fillText' && (font === Constants.STORY_FONT || fillStyle === Constants.GOAL_COLOR))
    .map(({ args }) => args[0]);

test('the goal is below the HUD, which makes room for it, and a training room has none', () => {
    const boxesOf = (goal) => {
        const drawn = drawnAt(storyOf(goal).manager, 0);
        const boxBefore = (isText) => {
            const at = drawn.findIndex(({ name, args }) => name === 'fillText' && isText(String(args[0])));
            return at < 0 ? null : drawn.slice(0, at).findLast(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.HUD_BG_COLOR);
        };
        return { goal: boxBefore(text => text === FIRST), hud: boxBefore(text => text.startsWith('Level')) };
    };
    const endOf = ({ y, args }) => y + args[3];
    const { goal, hud } = boxesOf(FIRST);
    assert.equal(endOf(goal), 600 - Constants.OVERLAY_MARGIN_PX);
    assert.equal(goal.x, hud.x);
    assert.ok(endOf(hud) <= goal.y, `the HUD ends at ${endOf(hud)}, and the goal begins at ${goal.y}`);
    const training = boxesOf(undefined);
    assert.equal(training.goal, null);
    assert.equal(endOf(training.hud), 600 - Constants.OVERLAY_MARGIN_PX);
});

test('a new goal is announced for 3 s, and the first one and the same one again are not', () => {
    const { manager, update } = storyOf(FIRST);
    assert.deepEqual(textsAt(manager, 0), [FIRST]);
    update(FIRST);
    assert.deepEqual(textsAt(manager, 100), [FIRST]);
    update(SECOND);
    assert.deepEqual(textsAt(manager, 1000), [SECOND, `New goal: ${SECOND}`]);
    update(SECOND);
    assert.deepEqual(textsAt(manager, 3999), [SECOND, `New goal: ${SECOND}`]);
    assert.deepEqual(textsAt(manager, 4000), [SECOND]);
});

test('the last words of a boss are in the lower middle for 6 s, and the new goal is announced after them', (t) => {
    const clock = fakeClock(t, 1000);
    const { manager, update } = storyOf(FIRST);
    update(SECOND, spoke);
    const words = drawnAt(manager, clock.now).find(({ name, args }) => name === 'fillText' && args[0] === WORDS);
    assert.ok(words.y > 300 && words.y < 600 && Math.abs(words.x - 400) < 100, `${words.x}, ${words.y}`);
    assert.deepEqual(textsAt(manager, 6999), [SECOND, WORDS]);
    assert.deepEqual(textsAt(manager, 7000), [SECOND, `New goal: ${SECOND}`]);
    assert.deepEqual(textsAt(manager, 9999), [SECOND, `New goal: ${SECOND}`]);
    assert.deepEqual(textsAt(manager, 10_000), [SECOND]);
});

test('the health of a boss and its last words are above the goal, as far as they are from the edge without one', (t) => {
    const clock = fakeClock(t, 1000);
    const warden = heroState('warden', { objectType: 'enemy', fac: 'monsters', kind: 'warden', name: 'The Warden', atk: '', eng: true, h: 640, mh: 1000, rad: 26 });
    // Where the box of the goal begins, and where those of the boss and of its words end, in a window in which the goal has two lines
    const boxesOf = (goal) => {
        const manager = new GameStateManager();
        manager.setCanvasSize(300, 600);
        manager.setWorldSize(2000, 1500);
        manager.setCurrentPlayerObjectId('ann');
        manager.handleGameStateUpdate({ fullUpdate: true, objectStates: statesById(heroState('ann', { goal }), warden), events: [spoke] });
        const drawn = drawnAt(manager, clock.now);
        const boxOf = (isText) => {
            const at = drawn.findIndex((call) => call.name === 'fillText' && isText(call));
            if (at < 0) return null;
            return drawn.slice(0, at).findLast(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.HUD_BG_COLOR);
        };
        const goalBox = boxOf(({ fillStyle }) => fillStyle === Constants.GOAL_COLOR);
        const endOf = ({ y, args }) => y + args[3];
        return {
            top: goalBox ? goalBox.y : 600, goalHeight: goalBox?.args[3] ?? 0,
            boss: endOf(boxOf(({ args }) => args[0] === '640 / 1000')), words: endOf(boxOf(({ font }) => font === Constants.STORY_FONT)),
        };
    };
    const [without, withGoal] = [boxesOf(undefined), boxesOf('Cross the Moor and end what stirs in the Crypt')];
    assert.ok(withGoal.goalHeight >= 2 * Constants.HUD_LINE_HEIGHT_PX, 'the goal has more than one line');
    for (const box of ['boss', 'words']) {
        assert.ok(without[box] < 600);
        assert.equal(withGoal.top - withGoal[box], without.top - without[box], box);
    }
});

test('in another zone the words are gone, and only a goal that has changed on the way is new', (t) => {
    const clock = fakeClock(t, 1000);
    const { manager, update } = storyOf(FIRST);
    update(FIRST, spoke);
    manager.leaveZone();
    update(FIRST);
    assert.deepEqual(textsAt(manager, clock.now), [FIRST]);
    manager.leaveZone();
    update(SECOND);
    assert.deepEqual(textsAt(manager, clock.now), [SECOND, `New goal: ${SECOND}`]);
    // Another game begins with its own goal
    manager.reset();
    manager.setCurrentPlayerObjectId('ann');
    update(FIRST);
    assert.deepEqual(textsAt(manager, clock.now), [FIRST]);
});

test('a text that is too long for the window goes on in the next line', () => {
    const { manager } = storyOf('Cross the Moor and end what stirs in the Crypt');
    manager.setCanvasSize(250, 600);
    const lines = drawnAt(manager, 0).filter(({ name, fillStyle }) => name === 'fillText' && fillStyle === Constants.GOAL_COLOR);
    assert.ok(lines.length > 1);
    assert.equal(lines.map(({ args }) => args[0]).join(' '), 'Cross the Moor and end what stirs in the Crypt');
    assert.ok(lines.every(({ x, args }) => x + args[0].length * 8 <= 250 - Constants.OVERLAY_MARGIN_PX));
});
