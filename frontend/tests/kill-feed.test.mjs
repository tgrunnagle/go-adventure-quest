import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';

import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { sprites } from '../public/Sprites.js';
import {
    actorDied, assertNear, boltState, FakeCanvas, fakeClock, heroState, installFakeBrowser, playInWindow, statesById,
} from './fake-browser.mjs';

installFakeBrowser();

beforeEach(() => { sprites.images = {}; });

// A manager that holds a player for each name, with the name as its ID
const managerWith = (...names) => {
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 800);
    manager.setWorldSize(800, 800);
    manager.handleGameStateUpdate({ fullUpdate: true, objectStates: statesById(...names.map(name => heroState(name))) });
    return manager;
};
const kill = (manager, ...events) => manager.handleGameStateUpdate({ objectStates: {}, events });

// The lines of the feed as drawn, from the top: {text, colors, top, right}
const feedLines = (manager, now) => {
    const { ctx } = new FakeCanvas();
    manager.render(ctx, now);
    const marksAt = ctx.drawn.flatMap(({ name, args }, i) => name === 'fillText' && args[0] === ' \u2192 ' ? [i] : []);
    return marksAt.map(i => {
        const [box, ...parts] = ctx.drawn.slice(i - 2, i + 2);
        return {
            text: parts.map(({ args }) => args[0]).join(''),
            colors: parts.map(({ fillStyle }) => fillStyle),
            top: box.y,
            right: box.x + box.args[2],
        };
    });
};
const texts = (manager, now) => feedLines(manager, now).map(({ text }) => text);

test('the kill feed keeps four lines for 4 s', (t) => {
    const clock = fakeClock(t);
    const start = clock.now;
    const manager = managerWith('Ann', 'Bob', 'Cat');
    const kills = [['Ann', 'Bob'], ['Bob', 'Ann'], ['Cat', 'Ann'], ['Ann', 'Cat'], ['Bob', 'Cat']];
    kills.forEach(([killer, victim], i) => {
        clock.now = start + i * 100;
        kill(manager, actorDied(victim, [killer]));
    });

    const newestFirst = ['Bob \u2192 Cat', 'Ann \u2192 Cat', 'Cat \u2192 Ann', 'Bob \u2192 Ann'];
    const lines = feedLines(manager, start + 400);
    assert.deepEqual(lines.map(({ text }) => text), newestFirst);
    assert.ok(lines.every(({ top }, i) => i === 0 || top > lines[i - 1].top), 'the newest is at the top');
    assert.ok(lines.every(({ right }) => right === 790));
    const color = (name) => manager.gameObjects[name].color;
    assert.deepEqual([lines[0].colors[0], lines[0].colors[2]], [color('Bob'), color('Cat')]);

    assert.deepEqual(texts(manager, start + 4099), newestFirst);
    assert.deepEqual(texts(manager, start + 4100), newestFirst.slice(0, 3));
    assert.deepEqual(texts(manager, start + 4399), newestFirst.slice(0, 1));
    assert.deepEqual(texts(manager, start + 4400), []);
});

test('the kill feed survives an unknown player', (t) => {
    const clock = fakeClock(t);
    const manager = managerWith('Ann', 'Bob');
    manager.handleGameStateUpdate({ objectStates: statesById(boltState('a1')) });

    kill(manager,
        actorDied('Ann', ['left']),
        actorDied('Bob', []),
        actorDied('left', ['Ann']),
        actorDied('Bob', ['Ann']),
        { type: 'object_destroyed', data: { objectID: 'a1' } });

    assert.deepEqual(texts(manager, clock.now), ['Ann \u2192 Bob', 'Ann \u2192 ?', '? \u2192 Bob', '? \u2192 Ann']);
    assert.equal('a1' in manager.gameObjects, false, 'later events still apply');
});

test('a player who leaves after a kill stays named', (t) => {
    const clock = fakeClock(t);
    const manager = managerWith('Ann', 'Bob');
    const color = manager.gameObjects.Ann.color;
    kill(manager, actorDied('Bob', ['Ann']));
    manager.handleGameStateUpdate({ fullUpdate: true, objectStates: statesById(heroState('Bob')) });

    const [line] = feedLines(manager, clock.now);
    assert.equal(line.text, 'Ann \u2192 Bob');
    assert.equal(line.colors[0], color);
});

test('names in the kill feed are cut to 16 characters', (t) => {
    const clock = fakeClock(t);
    const [long, emoji] = ['ABCDEFGHIJKLMNOPQRSTUV', '\u{1F3F9}'.repeat(20)];
    const manager = managerWith(long, emoji);
    kill(manager, actorDied(emoji, [long]));
    assert.deepEqual(texts(manager, clock.now), [`ABCDEFGHIJKLMNOP \u2192 ${'\u{1F3F9}'.repeat(16)}`]);
});

test('the kill feed starts below the training box, and is empty after a reset', (t) => {
    const clock = fakeClock(t);
    const manager = managerWith('Ann', 'Bob');
    kill(manager, actorDied('Bob', ['Ann']));
    assert.equal(feedLines(manager, clock.now)[0].top, 10);

    manager.handleGameStateUpdate({ trainingInfo: { tickMultiplier: 1, episode: 1, elapsedTime: 2 }, roomState: { totalKills: 7 } });
    const { ctx } = new FakeCanvas();
    manager.drawTrainingInfo(ctx, 800);
    const [box] = ctx.drawn;
    assert.ok(ctx.drawn.some((drawn) => drawn.args[0] === 'Kills: 7'));
    assert.equal(feedLines(manager, clock.now)[0].top, box.y + box.args[3] + 10);

    manager.reset();
    assert.deepEqual(texts(manager, clock.now), []);
});

test('AC2.1: the kill feed ends as far from the right edge as the HUD from the left one', async (t) => {
    t.mock.method(console, 'log', () => {});
    const { default: game } = await import('../public/GameModule.js');
    const clock = fakeClock(t);
    for (const [size, margin] of [[[1280, 720], 10], [[1024, 576], 10], [[1920, 1080], 15]]) {
        const { frame } = playInWindow(game, size, [heroState('Ann'), heroState('Bob')]);
        kill(game.gameStateManager, actorDied('Bob', ['Ann']));
        clock.now += 1000; // the shake is over
        const drawn = frame(clock.now);
        const arrow = drawn.findIndex(({ name, args }) => name === 'fillText' && args[0] === ' \u2192 ');
        const box = drawn[arrow - 2];
        assertNear(size[0] - (box.x + box.args[2] * box.scale), margin, `right at ${size}`);
        assertNear(box.y, margin, `top at ${size}`);
    }
});

test('AC2.1: the training box ends as far from the right edge as the kill feed, which starts below it', async (t) => {
    t.mock.method(console, 'log', () => {});
    const { default: game } = await import('../public/GameModule.js');
    const clock = fakeClock(t);
    for (const [size, margin] of [[[1024, 576], 10], [[1920, 1080], 15]]) {
        const { frame, receive } = playInWindow(game, size, [heroState('Ann'), heroState('Bob')]);
        receive('GameState', { seq: 2, trainingInfo: { tickMultiplier: 1, episode: 1, elapsedTime: 2 }, roomState: { totalKills: 7 } });
        kill(game.gameStateManager, actorDied('Bob', ['Ann']));
        clock.now += 1000; // the shake is over
        const drawn = frame(clock.now);
        const indexOf = (text) => drawn.findIndex(({ name, args }) => name === 'fillText' && args[0] === text);
        const box = drawn.slice(0, indexOf('Kills: 7')).findLast(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.TRAINING_TEXT_BG_COLOR);
        assertNear(size[0] - (box.x + box.args[2] * box.scale), margin, `right at ${size}`);
        assertNear(box.y, margin, `top at ${size}`);
        const line = drawn[indexOf(' \u2192 ') - 2];
        assertNear(line.y - (box.y + box.args[3] * box.scale), margin, `kill feed at ${size}`);
    }
});
