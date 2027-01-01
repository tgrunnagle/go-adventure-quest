// The slanted view (see "Camera" in docs/architecture/frontend/engine.md): where things are drawn, what covers what, and
// the walls. The canvas is one without sprites, so walls are drawn as plain polygons in the places of their tiles
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { beforeEach, test } from 'node:test';

import { wrapAngle } from '../public/Aim.js';
import { Camera, groundOval, project, projectAngle, projectedLength, unproject, unprojectAngle } from '../public/Camera.js';
import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { Solids } from '../public/Movement.js';
import { sprites } from '../public/Sprites.js';
import { boltState, FakeCanvas, heroState, installFakeBrowser, shownAt, statesById } from './fake-browser.mjs';

installFakeBrowser();
beforeEach(() => { sprites.images = {}; });

const near = (actual, expected, message, tolerance = 1e-9) => assert.ok(
    Math.hypot(actual.x - expected.x, actual.y - expected.y) <= tolerance, `${message}: ${JSON.stringify(actual)} is not ${JSON.stringify(expected)}`);

test('east is down to the right, south down to the left, and a cell is a diamond of 28 by 14 px', () => {
    near(project({ x: 20, y: 0 }), { x: 14, y: 7 }, 'east');
    near(project({ x: 0, y: 20 }), { x: -14, y: 7 }, 'south');
    near(project({ x: 20, y: 20 }), { x: 0, y: 14 }, 'the opposite corner');
    const [halfWidth, halfHeight] = groundOval(10);
    assert.ok(Math.abs(halfWidth - 2 * halfHeight) < 1e-9, 'a circle on the ground is twice as wide as high');
    for (let i = 0; i < 16; i++) {
        const dir = i * Math.PI / 8;
        const way = project({ x: Math.cos(dir), y: Math.sin(dir) });
        assert.ok(Math.abs(wrapAngle(projectAngle(dir) - Math.atan2(way.y, way.x))) < 1e-9);
        assert.ok(Math.abs(wrapAngle(unprojectAngle(projectAngle(dir)) - dir)) < 1e-9);
        assert.ok(Math.abs(projectedLength(dir) - Math.hypot(way.x, way.y)) < 1e-9);
        assert.ok(Math.abs(way.x) <= halfWidth / 10 + 1e-9 && Math.abs(way.y) <= halfHeight / 10 + 1e-9);
    }
    near(unproject(project({ x: 123.4, y: 567.8 })), { x: 123.4, y: 567.8 }, 'there and back');
});

test('AC1.3: a place that goes to the screen and back is where it was, for any camera and view', () => {
    const camera = new Camera();
    const views = [[800, 450], [600, 450], [800, 335], [450, 450], [1, 1]];
    for (const view of views) for (const pixelsPerUnit of [0.4, 1, 1.6, 2.4, 4.5]) for (let i = 0; i < 200; i++) {
        const some = (from, to) => from + (to - from) * Math.random();
        camera.lookAt(some(-100, 2500), some(-100, 1900), view, pixelsPerUnit);
        const place = { x: some(-1000, 3400), y: some(-1000, 2800) };
        near(camera.toWorld(camera.toCanvas(place)), place, `${view} at ${pixelsPerUnit}`, 0.01);
        const point = { x: some(0, view[0]), y: some(0, view[1]) };
        near(camera.toCanvas(camera.toWorld(point)), point, `${view} at ${pixelsPerUnit}`, 0.01);
    }
});

const VIEW = [800, 450];
const enemyState = (id, state) => ({ ...heroState(id, { kind: 'skeleton', ...state }), objectType: 'enemy' });
// A block of whole cells, as the server sends it
const wallState = (id, column, row, columns, rows) => ({
    id, objectType: 'block',
    pts: [[column, row], [column + columns, row], [column + columns, row + rows], [column, row + rows]].map(([x, y]) => ({ X: x * 20, Y: y * 20 })),
});

// A game with these objects, whose player is ann, and a function that draws a frame and returns the canvas
const gameWith = (states, world = [2000, 1500]) => {
    const manager = new GameStateManager();
    manager.setCanvasSize(...VIEW);
    manager.setWorldSize(...world);
    manager.setCurrentPlayerObjectId('ann');
    let seq = 0;
    const update = (...objects) => manager.handleGameStateUpdate({ seq: ++seq, fullUpdate: true, objectStates: statesById(...objects) });
    update(...states);
    const frame = (timestamp = performance.now()) => {
        const { ctx } = new FakeCanvas(...VIEW);
        manager.render(ctx, timestamp);
        return ctx;
    };
    return { manager, update, frame };
};

const topsOf = ({ polygons }) => polygons.filter(({ fillStyle }) => fillStyle === Constants.WALL_TOP_COLOR);
const wallsOf = ({ polygons }) => polygons.filter(({ fillStyle }) => (
    [Constants.WALL_TOP_COLOR, Constants.WALL_LEFT_COLOR, Constants.WALL_RIGHT_COLOR].includes(fillStyle)));
// The top of the wall cell in a column and a row, or undefined if it is not drawn
const topAt = (manager, ctx, column, row) => {
    const { x, y } = shownAt(manager, column * 20, row * 20);
    return topsOf(ctx).find(({ corners: [[left, top]] }) => Math.hypot(left - x, top - (y - Constants.WALL_HEIGHT_PX)) < 1e-6);
};
// The plain circle of an actor with a radius
const bodyOf = (ctx, radius = 14) => ctx.drawn.findIndex(({ name, args }) => name === 'arc' && args[2] === radius);

test('AC1.1: the hero is in the middle at the start, at each corner of the map and after a passage, and the skeleton to its east down to the right', () => {
    const { manager, update, frame } = gameWith([heroState('ann', { x: 250, y: 190 }), enemyState('bones', { x: 610, y: 190, rad: 15 })]);
    const assertMiddle = (what) => {
        const { x, y } = frame().drawn.find(({ name, args }) => name === 'arc' && args[2] === 14);
        assert.ok(Math.abs(x - 400) <= 0.5 && Math.abs(y - (225 - Constants.BODY_HEIGHT_PX)) <= 0.5, `${what}: ${x}, ${y}`);
    };
    assertMiddle('at the start');
    const ctx = frame();
    const [own, bones] = [14, 15].map(radius => ctx.drawn[bodyOf(ctx, radius)]);
    assert.ok(bones.x > own.x + 200 && bones.y > own.y + 100);
    for (const [x, y] of [[34, 34], [1966, 34], [34, 1466], [1966, 1466]]) {
        update(heroState('ann', { x, y }));
        assertMiddle(`at ${x}, ${y}`);
    }
    manager.leaveZone();
    manager.setWorldSize(2400, 1800);
    update(heroState('ann', { x: 2270, y: 910 }));
    assertMiddle('in the other zone');
});

test('AC1.4: whoever is further south-east covers the other, and an actor goes behind and before a wall as it walks around it', () => {
    const { manager, update, frame } = gameWith([heroState('ann'), enemyState('bones')]);
    for (const [ann, bones, isOver] of [[[500, 500], [510, 505], false], [[500, 500], [480, 510], true], [[500, 500], [510, 480], true], [[500, 500], [530, 480], false]]) {
        update(heroState('ann', { x: ann[0], y: ann[1] }), enemyState('bones', { x: bones[0], y: bones[1], rad: 15 }));
        const ctx = frame();
        assert.equal(bodyOf(ctx) > bodyOf(ctx, 15), isOver, `${ann} and ${bones}`);
    }

    // Around a pillar of one cell with its middle at (510, 510)
    for (let i = 0; i < 32; i++) {
        const angle = (i + 0.5) * Math.PI / 16;
        const [x, y] = [510 + 26 * Math.cos(angle), 510 + 26 * Math.sin(angle)];
        update(heroState('ann', { x, y }), wallState('pillar', 25, 25, 1, 1));
        const ctx = frame();
        const wall = topAt(manager, ctx, 25, 25);
        assert.equal(wall.order <= bodyOf(ctx), x + y > 1020, `the hero at ${x}, ${y}`);
    }
});

// AC2.1 of the bolts that are drawn where they are
test('a bolt behind an enemy or a wall is covered by it, and one before them covers them', () => {
    const { manager, update, frame } = gameWith([heroState('ann', { x: 300, y: 300 })]);
    // Each on both sides of the line on which x + y is the same, also where the bolt is further north or further east
    for (const [x, y] of [[490, 490], [470, 520], [520, 470], [510, 510], [530, 480], [480, 530]]) {
        const isInFront = x + y > 1000;
        update(heroState('ann', { x: 300, y: 300 }), enemyState('bones', { x: 500, y: 500, rad: 15 }), boltState('bolt', { x, y, dx: 0 }));
        const ctx = frame();
        const [bolt, bones] = [bodyOf(ctx, 5), bodyOf(ctx, 15)];
        assert.ok(bolt >= 0 && bones >= 0);
        assert.equal(bolt > bones, isInFront, `an enemy, and the bolt at ${x}, ${y}`);
    }
    // A wall of one cell with its middle at (510, 510)
    for (const [x, y] of [[495, 495], [480, 530], [530, 480], [525, 525], [540, 490], [490, 540]]) {
        update(heroState('ann', { x: 300, y: 300 }), wallState('pillar', 25, 25, 1, 1), boltState('bolt', { x, y, dx: 0 }));
        const ctx = frame();
        assert.equal(topAt(manager, ctx, 25, 25).order <= bodyOf(ctx, 5), x + y > 1020, `a wall, and the bolt at ${x}, ${y}`);
    }
});

// Things of each kind that can be behind a wall, at a place
const THINGS = {
    'the own hero': (x, y) => heroState('ann', { x, y }),
    'another hero': (x, y) => heroState('bob', { x, y }),
    'an enemy': (x, y) => enemyState('bones', { x, y }),
    'a bolt': (x, y) => boltState('bolt', { x, y, dx: 0 }),
    'an item': (x, y) => ({ id: 'item', objectType: 'item', kind: 'bow', own: '', x, y }),
    'a fire': (x, y) => ({ id: 'fire', objectType: 'checkpoint', x, y, rad: 14 }),
    'a passage': (x, y) => ({ id: 'passage', objectType: 'passage', name: '', x, y }),
};
const FADE_MS = 1000 * Constants.WALL_FADE_SEC;

for (const [what, thingAt] of Object.entries(THINGS)) {
    test(`AC3.2: a wall in front of ${what} is see-through after 150 ms, solid three cells further, and solid again after as long`, (t) => {
        t.mock.method(performance, 'now', () => 1000);
        // Along x, with the thing right behind the middle of it
        const wall = wallState('wall', 5, 25, 40, 1);
        const own = what === 'the own hero' ? [] : [heroState('ann', { x: 500, y: 700 })];
        const thing = thingAt(500, 480);
        const { manager, update, frame } = gameWith([wall, ...own]);
        if (what === 'the own hero') update(wall, heroState('ann', { x: 500, y: 700 }));
        const alphas = (ctx) => Array.from({ length: 40 }, (_, i) => topAt(manager, ctx, 5 + i, 25)?.alpha);
        assert.ok(alphas(frame(1000)).every(alpha => alpha === 1 || alpha === undefined), 'solid without it');

        update(wall, ...own, thing);
        const halfway = alphas(frame(1000 + FADE_MS / 2));
        const faded = alphas(frame(1000 + FADE_MS));
        // Those that the thing is really behind: their picture, which has slanted edges, meets its own
        const box = manager.gameObjects[thing.id].bodyBox(1000);
        const covers = (column) => {
            const { x, y } = project({ x: column * 20, y: 500 });
            const isInFront = column * 20 + 10 + 510 > 500 + 480;
            // Of the 28 px of its width, the highest and lowest are in the middle
            const slope = Math.max(0, box.left - x, x - box.right) / 2;
            return isInFront && x + 14 > box.left && x - 14 < box.right && y + 14 - slope > box.top && y - 56 + slope < box.bottom;
        };
        const covering = Array.from({ length: 40 }, (_, i) => i).filter(i => covers(5 + i));
        const front = 25 - 5; // the cell with the same distance to both sides on the screen
        assert.ok(covering.includes(front), String(covering));
        assert.equal(faded[front], Constants.WALL_FADED_ALPHA);
        assert.ok(Math.abs(halfway[front] - (1 + Constants.WALL_FADED_ALPHA) / 2) < 1e-9, 'it does not jump');
        for (const column of [covering[0] - 2, covering.at(-1) + 2]) {
            assert.equal(faded[column], Constants.WALL_FADED_ALPHA, `two cells further: ${faded}`);
        }
        assert.equal(faded[covering.at(-1) + 3], 1, `${faded}`);
        assert.equal(faded[covering[0] - 3], 1, `${faded}`);

        // Gone, or for the own hero in front of the wall
        update(wall, ...(own.length ? own : [heroState('ann', { x: 500, y: 700 })]));
        assert.ok(alphas(frame(1000 + 1.5 * FADE_MS))[front] < 1);
        assert.equal(alphas(frame(1000 + 2 * FADE_MS))[front], 1);
    });
}

test('AC3.2: a wall stays solid before the dead and before a held item, and for whoever is in front of it', (t) => {
    t.mock.method(performance, 'now', () => 1000);
    const wall = wallState('wall', 5, 25, 40, 1);
    const { frame } = gameWith([
        wall, heroState('ann', { x: 500, y: 540 }), enemyState('bones', { x: 500, y: 480, dead: true }), heroState('bob', { x: 520, y: 480, dead: true }),
        { id: 'item', objectType: 'item', kind: 'bow', own: 'ann', x: 500, y: 480 },
    ]);
    for (const ms of [0, 100, 300]) wallsOf(frame(1000 + ms)).forEach(({ alpha }) => assert.equal(alpha, 1));
});

test('AC3.2: no side between two see-through cells is drawn, and one against a solid cell only once that is not solid', (t) => {
    t.mock.method(performance, 'now', () => 1000);
    // Two rows with a hero behind them. Solid, they have a top each, 20 sides to the south and one to the east
    const [hidden, open] = [{ x: 500, y: 480 }, { x: 500, y: 600 }].map(place => heroState('ann', place));
    const wall = wallState('wall', 15, 25, 20, 2);
    const { frame, update } = gameWith([wall, open]);
    const sides = (ctx) => wallsOf(ctx).length - topsOf(ctx).length;
    const solid = frame(1000);
    assert.deepEqual([topsOf(solid).length, sides(solid)], [40, 22]);
    update(wall, hidden);
    frame(1000);
    const faded = frame(1000 + FADE_MS);
    const seeThrough = wallsOf(faded).filter(({ alpha }) => alpha < 1);
    assert.ok(seeThrough.length > 0 && seeThrough.every(({ alpha }) => alpha === Constants.WALL_FADED_ALPHA));
    // The see-through part is a rectangle of cells in both rows: a side to the south for each of its columns, and to
    // the east only where the wall ends
    const tops = topsOf(faded).filter(({ alpha }) => alpha < 1).length;
    assert.equal(seeThrough.length, tops + tops / 2);
    // The solid cell to the west of it shows its side through it, in both rows
    assert.equal(sides(faded), 22 + 2);
});

test('AC3.3: walls stand where the server has them, and a hero that walks against a side stops at its foot', () => {
    const [column, row, columns, rows] = [20, 15, 4, 3];
    const wall = wallState('wall', column, row, columns, rows);
    const { manager, frame } = gameWith([wall, heroState('ann', { x: 440, y: 420 })]);
    const ctx = frame();
    const over = Constants.WALL_HEIGHT_PX;
    // The foot of each side on the canvas, and that of the tops, which is as far below them as the wall is high
    const feet = topsOf(ctx).flatMap(({ corners }) => corners.map(([x, y]) => [x, y + over]));
    wallsOf(ctx).filter(({ fillStyle }) => fillStyle !== Constants.WALL_TOP_COLOR).forEach(({ corners }) => feet.push(...corners.slice(2)));
    const shownCorner = (x, y) => Object.values(shownAt(manager, x, y));
    assert.equal(topsOf(ctx).length, columns * rows);
    for (const { X, Y } of wall.pts) {
        const [x, y] = shownCorner(X, Y);
        assert.ok(feet.some(([left, top]) => Math.hypot(left - x, top - y) < 1e-6), `a foot at ${X}, ${Y}`);
    }
    // None is outside of the block
    feet.map(([x, y]) => manager.camera.toWorld({ x, y })).forEach(({ x, y }) => assert.ok(
        x > 400 - 1e-6 && x < 480 + 1e-6 && y > 300 - 1e-6 && y < 360 + 1e-6, `${x}, ${y}`));

    const solids = new Solids([wall.pts]);
    for (const [from, way, edge] of [
        [[440, 260], [0, 60], [[400, 300], [480, 300]]], [[440, 400], [0, -60], [[400, 360], [480, 360]]],
        [[360, 330], [60, 0], [[400, 300], [400, 360]]], [[520, 330], [-60, 0], [[480, 300], [480, 360]]],
    ]) {
        const [x, y] = solids.slide(...from, 14, ...way);
        // Where its circle on the ground meets the wall is on the line between the two corners of the drawn foot
        const [reachX, reachY] = way.map(step => 14 * Math.sign(step));
        const [touchX, touchY] = shownCorner(x + reachX, y + reachY);
        const [[ax, ay], [bx, by]] = edge.map(corner => shownCorner(...corner));
        const off = Math.abs((bx - ax) * (touchY - ay) - (by - ay) * (touchX - ax)) / Math.hypot(bx - ax, by - ay);
        assert.ok(off < 0.1, `from ${from} it stops ${off} px from the foot`);
        assert.ok(touchX > Math.min(ax, bx) && touchX < Math.max(ax, bx));
    }
});

test('a block off the grid gets see-through too, as one', (t) => {
    t.mock.method(performance, 'now', () => 1000);
    const triangle = { id: 'rock', objectType: 'block', pts: [{ X: 450, Y: 510 }, { X: 550, Y: 510 }, { X: 500, Y: 555 }] };
    const { frame } = gameWith([triangle, heroState('ann', { x: 500, y: 480 })]);
    frame(1000);
    const walls = wallsOf(frame(1000 + FADE_MS));
    assert.ok(walls.length > 1 && walls.every(({ alpha }) => alpha === Constants.WALL_FADED_ALPHA));
});

test('AC3.4: in the middle of the Moor, with 16 heroes and all enemies, no wall outside of the view is drawn', () => {
    const maps = new URL('../../backend/pkg/quest/maps/', import.meta.url);
    const layout = readFileSync(new URL('moor_layout.txt', maps), 'utf8').trim().split(/\r?\n/);
    const { enemies } = JSON.parse(readFileSync(new URL('../kinds.json', maps), 'utf8'));
    const kinds = new Map(enemies.map(({ cell, kind }) => [cell, kind]));
    const [size, rows] = [layout[0].length * 20, layout.length * 20];
    const states = [];
    const cells = [];
    layout.forEach((line, row) => [...line].forEach((cell, column) => {
        if (cell === 'B') {
            cells.push([column, row]);
            states.push(wallState(`wall-${column}-${row}`, column, row, 1, 1));
        }
        if (kinds.has(cell)) states.push(enemyState(`enemy-${column}-${row}`, { kind: kinds.get(cell), x: column * 20 + 10, y: row * 20 + 10 }));
    }));
    assert.ok(states.filter(({ objectType }) => objectType === 'enemy').length >= 15);
    for (let i = 0; i < 16; i++) states.push(heroState(i === 0 ? 'ann' : `hero-${i}`, { x: size / 2 + 40 * (i % 4), y: rows / 2 + 40 * Math.floor(i / 4) }));
    const { manager, frame } = gameWith(states, [size, rows]);
    const ctx = frame();

    const drawn = wallsOf(ctx);
    drawn.forEach(({ corners }) => {
        const [xs, ys] = [0, 1].map(axis => corners.map(corner => corner[axis]));
        // The picture of the whole cell, of which this may be the part that is just outside
        const cellReach = Constants.WALL_HEIGHT_PX + 14;
        assert.ok(Math.max(...xs) > -14 && Math.min(...xs) < VIEW[0] + 14, String(xs));
        assert.ok(Math.max(...ys) > -cellReach && Math.min(...ys) < VIEW[1] + cellReach, String(ys));
    });
    // Exactly those whose picture, 28 px wide and 70 high, is partly in the view
    const inView = cells.filter(([column, row]) => {
        const { x, y } = shownAt(manager, column * 20, row * 20);
        return x + 14 > 0 && x - 14 < VIEW[0] && y + 14 > 0 && y - Constants.WALL_HEIGHT_PX < VIEW[1];
    });
    assert.ok(inView.length > 10 && inView.length < cells.length / 2);
    assert.equal(topsOf(ctx).length, inView.length);
    inView.forEach(([column, row]) => assert.ok(topAt(manager, ctx, column, row), `${column}, ${row}`));
});

// The arrow of a click on a figure flies at the height of the mouse. The browser test is that of AC1.1 in isometric.spec.js
test('a bolt is drawn at its height straight above its place on the ground, and at 18 px without one', () => {
    for (const [z, height] of [[4, 4], [18, 18], [32, 32], [undefined, 18]]) {
        const { manager, frame } = gameWith([heroState('ann'), boltState('bolt', { x: 300, y: 200, dx: 0, dir: 1, z })]);
        const ctx = frame();
        const ground = shownAt(manager, 300, 200);
        near(ctx.drawn[bodyOf(ctx, 5)], { x: ground.x, y: ground.y - height }, `at ${z}`);
        // The middle of its shadow is a little behind the place, along the way of the bolt
        const shadows = ctx.drawn.filter(({ name }) => name === 'ellipse').map(({ x, y }) => ({ x: ground.x - x, y: ground.y - y }));
        assert.ok(shadows.some(({ x, y }) => Math.hypot(x, y) < 20 && Math.abs(wrapAngle(Math.atan2(y, x) - projectAngle(1))) < 1e-9));
    }
});
