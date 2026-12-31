import assert from 'node:assert/strict';
import { test } from 'node:test';

import { Constants } from '../public/Constants.js';
import { playerColor } from '../public/PlayerColor.js';
import { project } from '../public/Camera.js';
import { drawZoneMap, marksOf, unmarkedOf, zoneMapScale, zoneMapSize } from '../public/ZoneMap.js';
import { assertNear, blockState, FakeCanvas, FakeContext, heroState, statesById } from './fake-browser.mjs';
import { loadGameWithInput, PLAYER_ID } from './fake-game.mjs';

// A context that is cleared before each frame, as that of the map
class MapContext extends FakeContext {
    clearRect() { this.drawn = []; this.polygons = []; }
}

const mapCanvas = (width, height) => {
    const canvas = new FakeCanvas(width, height);
    canvas.ctx = new MapContext(canvas);
    return canvas;
};

const wallsOf = ({ ctx }) => ctx.polygons.filter(({ fillStyle }) => fillStyle === Constants.ZONE_MAP_WALL_COLOR).map(({ corners }) => corners);
const textsOf = ({ ctx }) => ctx.drawn.filter(({ name }) => name === 'fillText');
const circlesOf = ({ ctx }) => ctx.drawn.filter(({ name }) => name === 'arc');

const near = (actual, expected, message) => {
    assert.equal(actual.length, expected.length, message);
    actual.forEach((value, i) => assert.ok(Math.abs(value - expected[i]) < 1e-6, `${message}: ${actual} is not ${expected}`));
};

// Where a map with these pixels for each of the projection has a place of its zone
const onMap = (x, y, worldSizeY, scale) => {
    const [shown, west] = [project({ x, y }), project({ x: 0, y: worldSizeY })];
    return [(shown.x - west.x) * scale, shown.y * scale];
};

test('AC1.4: the outline has every wall at its place, turned as in the game, for a zone of any proportions', () => {
    for (const [worldSizeX, worldSizeY] of [[2000, 1500], [2400, 600], [600, 2400], [800, 600]]) {
        const what = `${worldSizeX}x${worldSizeY}`;
        const scale = zoneMapScale(worldSizeX, worldSizeY, 800, 600);
        const [width, height] = zoneMapSize(worldSizeX, worldSizeY).map(size => size * scale);
        assertNear(width, 2 * height, 'a zone is a diamond in a rectangle twice as wide as high');
        assert.ok(width <= 800 && height <= 600, `${what} fits over the game`);
        assert.ok(Math.abs(Math.max(width / 800, height / 600) - Constants.ZONE_MAP_PART) < 1e-9, `${what} is as large as it may be`);

        // In each corner, in the middle, and one that is no rectangle
        const walls = [
            ...[[0, 0], [worldSizeX - 100, 0], [0, worldSizeY - 100], [worldSizeX - 100, worldSizeY - 100], [worldSizeX / 2, worldSizeY / 2]]
                .map(([x, y]) => blockState('b', x, y).pts),
            [{ X: 200, Y: 300 }, { X: 260, Y: 300 }, { X: 230, Y: 340 }],
        ];
        // As on a screen with two pixels for each of the page
        const canvas = mapCanvas(width * 2, height * 2);
        drawZoneMap(canvas.ctx, { worldSizeX, worldSizeY, walls, marks: [], scale });
        const drawn = wallsOf(canvas);
        assert.equal(drawn.length, walls.length, what);
        walls.forEach((points, i) => points.forEach(({ X, Y }, corner) => {
            // One scale for both axes keeps the proportions
            near(drawn[i][corner], onMap(X, Y, worldSizeY, scale * 2), `${what}, wall ${i}, corner ${corner}`);
        }));
    }
});

test('each player has its colour and name at its place, the dead are dimmed, and the own hero has another mark', () => {
    // The projection of a world of 2000 by 1500 is 2450 by 1225
    const canvas = mapCanvas(490, 245);
    const marks = [
        { id: PLAYER_ID, x: 1000, y: 750, dead: false, isOwn: true },
        { id: 'p2', name: 'Bob', x: 500, y: 600, dead: false },
        { id: 'p3', name: 'Cat', x: 1500, y: 900, dead: true },
    ].map(mark => ({ isOwn: false, ...mark }));
    drawZoneMap(canvas.ctx, { worldSizeX: 2000, worldSizeY: 1500, walls: [], marks, scale: 0.2 });

    const circles = circlesOf(canvas);
    assert.equal(circles.length, 2);
    near([circles[0].x, circles[0].y], onMap(500, 600, 1500, 0.2), 'Bob');
    near([circles[1].x, circles[1].y], onMap(1500, 900, 1500, 0.2), 'Cat');
    assert.deepEqual(circles.map(({ alpha }) => alpha), [1, Constants.ZONE_MAP_DEAD_ALPHA]);
    const texts = textsOf(canvas);
    assert.deepEqual(texts.map(({ args: [text] }) => text), ['Bob', 'Cat', 'You'], 'the own one over the others');
    assert.deepEqual(texts.map(({ alpha }) => alpha), [1, Constants.ZONE_MAP_DEAD_ALPHA, 1]);
    assert.deepEqual(texts.slice(0, 2).map(({ fillStyle }) => fillStyle), [playerColor('p2'), playerColor('p3')]);
    const [{ corners }] = canvas.ctx.polygons.filter(({ fillStyle }) => fillStyle === Constants.ZONE_MAP_OWN_COLOR);
    near([corners[0][0], corners[1][1]], onMap(1000, 750, 1500, 0.2), 'the own mark is around its place');
});

test('a name stays on the map at each edge', () => {
    for (const [x, y] of [[0, 0], [2000, 0], [0, 1500], [2000, 1500]]) {
        const canvas = mapCanvas(490, 245);
        drawZoneMap(canvas.ctx, {
            worldSizeX: 2000, worldSizeY: 1500, walls: [], scale: 0.2, marks: [{ id: 'p2', name: 'Bartholomew', x, y, dead: false, isOwn: false }],
        });
        const [{ x: textX, y: textY, args: [text] }] = textsOf(canvas);
        const half = canvas.ctx.measureText(text).width / 2;
        assert.ok(textX - half >= 0 && textX + half <= 490 && textY > 0 && textY < 245, `at ${x}, ${y}: ${textX}, ${textY}`);
    }
});

const ann = { name: 'Ann', zone: 'The Vale', isSpectator: false, id: PLAYER_ID, x: 100, y: 100, dead: false };
const bob = { name: 'Bob', zone: 'The Vale', isSpectator: false, id: 'p2', x: 300, y: 700, dead: false };
const cat = { name: 'Cat', zone: 'The Moor', isSpectator: false };
const sam = { name: 'Sam', zone: 'The Vale', isSpectator: true };

test('marks are for the heroes of the zone, and all others are listed', () => {
    const players = [ann, bob, cat, sam];
    assert.deepEqual(marksOf(players, 'The Vale', PLAYER_ID), [{ id: 'p2', name: 'Bob', x: 300, y: 700, dead: false, isOwn: false }]);
    assert.deepEqual(unmarkedOf(players, 'The Vale', PLAYER_ID), [cat, sam]);
    // In the Moor before its first message
    assert.deepEqual(marksOf(players, 'The Moor', PLAYER_ID), []);
    assert.deepEqual(unmarkedOf(players, 'The Moor', PLAYER_ID), [{ name: 'Bob', zone: 'The Vale', isSpectator: false }, sam]);
});

// The game with its map open on a canvas of its own, and what the server sends to it
const loadGameWithMap = async (t) => {
    const loaded = await loadGameWithInput(t);
    const { game } = loaded;
    const receive = (type, payload) => game.handleMessage({ data: JSON.stringify({ type, payload }) });
    const enter = (roomId, zoneName, mapSizeX, mapSizeY) => receive('RejoinGameResponse', {
        success: true, roomId, zoneName, playerId: PLAYER_ID, playerName: 'Ann', mapSizeX, mapSizeY,
    });
    enter('room-1', 'The Vale', 2000, 1500);
    return { ...loaded, receive, enter };
};

test('M and the button open and close the map, but not in a field, as a shortcut, or without a Party', async (t) => {
    const { game, press, receive } = await loadGameWithMap(t);
    press('m');
    game.toggleZoneMap();
    assert.equal(game.zoneMapOpen, false, 'as in a training room');

    receive('Party', { seq: 1, players: [ann] });
    press('m');
    assert.equal(game.zoneMapOpen, true);
    for (const options of [{ repeat: true }, { ctrlKey: true }, { metaKey: true }, { altKey: true }, { target: { closest: () => ({}) } }]) {
        press('m', options);
        assert.equal(game.zoneMapOpen, true, JSON.stringify(options));
    }
    press('M');
    assert.equal(game.zoneMapOpen, false);
    game.toggleZoneMap();
    assert.equal(game.zoneMapOpen, true);
    game.cleanupGame();
    assert.equal(game.zoneMapOpen, false, 'after the game');
});

test('a closed gate is a wall on the map, and an open one is not', async (t) => {
    const { game, press, receive, padFrame } = await loadGameWithMap(t);
    const canvas = mapCanvas(0, 0);
    game.setZoneMapCanvas(canvas);
    const gate = (open) => ({ ...blockState('g', 800, 400), objectType: 'gate', open });
    receive('Party', { seq: 1, players: [ann] });
    receive('GameState', { seq: 1, fullUpdate: true, objectStates: statesById(heroState(PLAYER_ID), blockState('b', 400, 400), gate(false)) });
    press('m');
    padFrame();
    const [block, closed, ...others] = wallsOf(canvas);
    assert.equal(others.length, 0);
    const pagePxPerPx = canvas.width / zoneMapSize(2000, 1500)[0];
    near(block[0], onMap(400, 400, 1500, pagePxPerPx), 'the block');
    near(closed[0], onMap(800, 400, 1500, pagePxPerPx), 'the gate');
    receive('GameState', { seq: 2, objectStates: statesById(gate(true)) });
    padFrame();
    assert.deepEqual(wallsOf(canvas), [block]);
});

test('the newest Party counts, also across zones, and the own hero is where the page has it', async (t) => {
    const { game, receive, enter, padFrame } = await loadGameWithMap(t);
    const listed = [];
    game.options.onUnmarkedChange = (unmarked) => listed.push(unmarked);
    const canvas = mapCanvas(0, 0);
    game.setZoneMapCanvas(canvas);
    const shown = () => {
        padFrame();
        // By how far to the right the names are, as all are at one place along y
        const { worldSizeX, worldSizeY } = game.gameStateManager;
        const [width] = zoneMapSize(worldSizeX, worldSizeY);
        return Object.fromEntries(textsOf(canvas).map(({ args: [text], x }) => (
            [text, Math.round((x * width / canvas.width - 0.7 * worldSizeY) / 0.7 + 700)])));
    };

    receive('GameState', { seq: 1, fullUpdate: true, objectStates: statesById(heroState(PLAYER_ID, { x: 900, y: 700 }), blockState('b', 400, 400)) });
    receive('Party', { seq: 5, players: [ann, bob, cat] });
    // The Party has her at 100
    assert.deepEqual(shown(), { Bob: 300, You: 900 });
    assert.deepEqual([canvas.width, canvas.height, canvas.style.width, canvas.style.height], [600, 300, '600px', '300px']);
    near(wallsOf(canvas)[0][0], onMap(400, 400, 1500, 600 / 2450), 'the wall');
    assert.deepEqual(listed, [[cat]]);

    receive('Party', { seq: 4, players: [ann, { ...bob, x: 1500 }] });
    assert.deepEqual(shown(), { Bob: 300, You: 900 }, 'an older one');
    receive('Party', { seq: 6, players: [ann, { ...bob, x: 1500 }, cat] });
    assert.deepEqual(shown(), { Bob: 1500, You: 900 });
    assert.equal(listed.length, 1, 'the page is told of changes only');

    game.toggleZoneMap();
    enter('room-2', 'The Moor', 2400, 1800);
    assert.equal(game.zoneMapOpen, true, 'it stays open');
    assert.deepEqual(shown(), {}, 'nobody of the Vale is on the map of the Moor');
    assert.deepEqual(wallsOf(canvas), []);
    assert.deepEqual(listed.at(-1), [{ name: 'Bob', zone: 'The Vale', isSpectator: false }]);
    receive('Party', { seq: 5, players: [ann, bob, cat] });
    assert.deepEqual(shown(), {}, 'an older one of the zone before');
    receive('GameState', { seq: 1, fullUpdate: true, objectStates: statesById(heroState(PLAYER_ID, { x: 1200, y: 700 })) });
    receive('Party', { seq: 7, players: [{ ...ann, zone: 'The Moor' }, { name: 'Bob', zone: 'The Vale', isSpectator: false }, { ...cat, id: 'p3', x: 600, y: 700, dead: true }] });
    assert.deepEqual(shown(), { Cat: 600, You: 1200 });
});
