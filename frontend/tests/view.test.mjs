import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';

import { sprites } from '../public/Sprites.js';
import { project } from '../public/Camera.js';
import { overlayScaleOf, viewOf } from '../public/View.js';
import { assertNear, fakeClock, heroState, installFakeBrowser, playInWindow, shownAt } from './fake-browser.mjs';

installFakeBrowser();
const { default: game } = await import('../public/GameModule.js');

const EPSILON = 1e-6;
const HERO_RADIUS = 14;
const PIXEL_RATIOS = [1, 1.5, 2];

beforeEach((t) => {
    sprites.images = {};
    t.mock.method(console, 'log', () => {});
});

test('AC1.1: the view is the largest one in the shape of the window', () => {
    for (const [size, view] of [
        [[1280, 720], [800, 450]],
        [[1920, 1080], [800, 450]],
        [[1024, 768], [600, 450]],
        [[3440, 1440], [800, 800 * 1440 / 3440]],
    ]) {
        viewOf(size, [800, 600]).forEach((shown, axis) => assertNear(shown, view[axis], `${size}, axis ${axis}`));
    }
});

// From 320x320 to 5120x1440, with odd sizes in between
const WINDOWS = [320, 375, 801, 1024, 1366, 1920, 2561, 3440, 5120]
    .flatMap(width => [320, 451, 577, 768, 1080, 1440].map(height => [width, height]));

for (const pixelRatio of PIXEL_RATIOS) {
    test(`AC1.3: in every window the view is not stretched, within its limits and with the hero in its middle, at ${pixelRatio} device pixels per CSS pixel`, () => {
        // Each with a hero in two opposite corners of the map and in its middle
        const [left, top, right, bottom] = [14, 14, 1986, 1486];
        for (const sentSize of [[800, 600], [640, 480], [500, 300]]) {
            for (const size of WINDOWS) {
                for (const [x, y] of [[left, top], [1000, 750], [right, bottom]]) {
                    const { canvas, frame } = playInWindow(game, size, [heroState('ann', { x, y })], { pixelRatio, sentSize });
                    frame();
                    const where = `window ${size}, sent ${sentSize}, hero ${x}, ${y}`;
                    const [scaleX, , , scaleY, offX, offY] = canvas.ctx.getTransform();
                    assertNear(scaleX, scaleY, where);
                    assert.deepEqual([offX, offY], [0, 0]);
                    const { canvasSizeX, canvasSizeY, gameStateManager: { camera } } = game;
                    assertNear(canvasSizeX * scaleX, canvas.width, `${where}: the view fills the canvas`);
                    assertNear(canvasSizeY * scaleY, canvas.height, `${where}: the view fills the canvas`);
                    assert.ok(canvasSizeX <= Math.min(800, sentSize[0]) && canvasSizeY <= Math.min(450, sentSize[1]), where);
                    // Also at the edge of the map, to the device pixel
                    const shown = camera.toCanvas({ x, y });
                    assert.ok(Math.abs(shown.x - canvasSizeX / 2) <= 0.5 / scaleX + EPSILON, where);
                    assert.ok(Math.abs(shown.y - canvasSizeY / 2) <= 0.5 / scaleY + EPSILON, where);
                }
            }
        }
    });

    test(`AC1.4: a hero that walks in the open stays within a device pixel, at ${pixelRatio} per CSS pixel`, (t) => {
        const clock = fakeClock(t);
        for (const size of [[1280, 720], [1920, 1080], [1366, 768], [3440, 1440]]) {
            clock.now = 10_000;
            const walk = heroState('ann', { x: 700, y: 500, dx: 141.4, dy: 97.3 });
            const { frame } = playInWindow(game, size, [walk], { pixelRatio });
            const place = () => {
                const { x, y } = frame(clock.now).find(({ name, args }) => name === 'arc' && args[2] === HERO_RADIUS);
                return [x, y];
            };
            let last = place();
            const { x: startX, y: startY } = game.gameStateManager.camera;
            for (let i = 0; i < 180; i++) {
                clock.now += 1000 / 60;
                const next = place();
                next.forEach((at, axis) => assert.ok(Math.abs(at - last[axis]) <= 1 + EPSILON, `${size}, frame ${i}: ${last} to ${next}`));
                last = next;
            }
            const { camera } = game.gameStateManager;
            const way = project({ x: 141.4 * 3, y: 97.3 * 3 });
            assert.ok(Math.abs(camera.x - startX - way.x) < 3 && Math.abs(camera.y - startY - way.y) < 3, 'the camera followed');
        }
    });
}

test('the camera moves by whole device pixels, so that the ground does not shimmer', (t) => {
    const clock = fakeClock(t);
    const { canvas, frame } = playInWindow(game, [1920, 1080], [heroState('ann', { x: 700, y: 500, dx: 141.4, dy: 97.3 })], { pixelRatio: 1.5 });
    for (let i = 0; i < 20; i++) {
        clock.now += 1000 / 60;
        frame(clock.now);
        const [scale] = canvas.ctx.getTransform();
        const { x, y } = game.gameStateManager.camera;
        [x, y].forEach(at => assertNear(at * scale, Math.round(at * scale), 'whole'));
    }
});

test('a new size of the window leaves the world as it is, and the mouse stays on its place', () => {
    const { canvas, frame } = playInWindow(game, [1280, 720], [heroState('ann', { x: 1000, y: 700 })]);
    for (const [width, height] of [[1280, 720], [640, 480], [1920, 1080]]) {
        Object.assign(canvas, { clientWidth: width, clientHeight: height });
        frame();
        const { worldSizeX, worldSizeY, canvasSizeX, canvasSizeY, camera } = game.gameStateManager;
        assert.deepEqual([worldSizeX, worldSizeY], [2000, 1500]);
        const scale = canvas.width / canvasSizeX;
        // The hero stands in the middle, and the mouse on the middle of its body means its place
        const shown = camera.toCanvas({ x: 1000, y: 700 });
        assert.ok(Math.abs(shown.x - canvasSizeX / 2) <= 0.5 / scale + EPSILON);
        assert.ok(Math.abs(shown.y - canvasSizeY / 2) <= 0.5 / scale + EPSILON);
        const onBody = shownAt(game.gameStateManager, 1000, 700, { inBody: true });
        const place = game.toGameCoordinates({ clientX: onBody.x * width / canvasSizeX, clientY: onBody.y * height / canvasSizeY });
        assertNear(place.x, 1000, `${width}x${height}`);
        assertNear(place.y, 700, `${width}x${height}`);
    }
});

test('the overlay grows with the smaller side of the window, and is never smaller than its CSS pixels', () => {
    for (const [size, scale] of [
        [[1280, 720], 1], [[1024, 576], 1], [[320, 320], 1], [[1920, 1080], 1.5], [[1920, 720], 1], [[3440, 1440], 2], [[1600, 1440], 1.25],
    ]) assertNear(overlayScaleOf(...size), scale, size.join('x'));
});
