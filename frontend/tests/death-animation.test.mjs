import assert from 'node:assert/strict';
import { test } from 'node:test';

import { GameStateManager } from '../public/GameStateManager.js';
import { FakeCanvas, fakeClock, installFakeBrowser, playerDied, playerState, statesById } from './fake-browser.mjs';

installFakeBrowser();

test('the death animation ends when the player lives again', (t) => {
    const clock = fakeClock(t);
    const start = clock.now;
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.handleGameStateUpdate({ fullUpdate: true, objectStates: statesById(playerState('p1'), playerState('p2')) });
    const setDead = (dead, events) => manager.handleGameStateUpdate({
        objectStates: statesById(playerState('p1', { dead })), events,
    });
    // How often p1 is drawn in one frame, living or blinking, told by the name above it.
    // The kill feed shows the name elsewhere
    const bodies = (now) => {
        const { ctx } = new FakeCanvas();
        manager.render(ctx, now);
        return ctx.drawn.filter(({ name, args, x }) => name === 'fillText' && args[0] === 'p1' && x === 100).length;
    };
    const blinks = (from, until) => {
        let count = 0;
        for (let now = from; now < until; now += 50) count += bodies(now);
        return count;
    };

    setDead(true, [playerDied('p1', 'p2')]);
    assert.ok(blinks(start + 100, start + 1900) > 5, 'blinks until the room is reset');
    setDead(false);
    for (let now = start + 2000; now < start + 3500; now += 50) {
        assert.equal(bodies(now), 1, 'the living player alone is drawn');
    }

    const secondDeath = start + 5000;
    clock.now = secondDeath;
    setDead(true, [playerDied('p1', 'p2')]);
    assert.ok(blinks(secondDeath + 2500, secondDeath + 3000) > 0, 'blinks for 3 s');
    assert.equal(blinks(secondDeath + 3000, secondDeath + 4900), 0);
});
