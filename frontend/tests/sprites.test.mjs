import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { beforeEach, test } from 'node:test';

import { BlockLayer, gridCells, tileCells } from '../public/BlockLayer.js';
import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { playerColor } from '../public/PlayerColor.js';
import { DEFAULT_THEME, ROOM_THEMES } from '../public/RoomThemes.js';
import { ART_SCALE, backdropSheet, FRAMES, SHEETS, sprites, TILES } from '../public/Sprites.js';
import { BlockGameObject } from '../public/game_objects/BlockGameObject.js';
import { RENDERERS } from '../public/game_objects/registry.js';
import roomTiles from '../scripts/room-tiles.js';
import { boltState, heroState } from './fake-browser.mjs';

// A 2D context that records each method call as [name, ...arguments], and each
// compositing mode or opacity set as [property, value]. fillStyles has each fill
// colour set. Like a browser's, it throws when asked to draw an image that is not there.
const recordingContext = () => {
    const calls = [];
    const record = (name) => (...args) => {
        if (name === 'drawImage' && !args[0]) throw new TypeError('drawImage without an image');
        calls.push([name, ...args]);
    };
    const fillStyles = [];
    return new Proxy({ calls, fillStyles }, {
        get: (target, name) => name in target ? target[name] : record(name),
        set: (target, name, value) => {
            if (['globalCompositeOperation', 'globalAlpha', 'strokeStyle'].includes(name)) calls.push([name, value]);
            if (name === 'fillStyle') fillStyles.push(value);
            target[name] = value;
            return true;
        },
    });
};
const callsTo = (ctx, name) => ctx.calls.filter(([called]) => called === name);
// The names of the frames drawn straight from a sheet, in order
const framesDrawn = (ctx) => callsTo(ctx, 'drawImage')
    .filter(([, image]) => image.sheet)
    .map(([, { sheet }, x, y]) => Object.keys(FRAMES).find(name => {
        const frame = FRAMES[name];
        return frame.sheet === sheet && frame.x === x && frame.y === y;
    }));

// Where each image was drawn, as [x, y, width, height], in order
const destinations = (ctx) => callsTo(ctx, 'drawImage').map(call => call.slice(-4));

const loadSheets = (...sheets) => sheets.forEach(sheet => { sprites.images[sheet] = { sheet }; });

// Canvases made by the client since the test started
let canvases;

beforeEach(() => {
    canvases = [];
    globalThis.document = {
        createElement: () => {
            const ctx = recordingContext();
            const canvas = { ctx, getContext: () => ctx };
            canvases.push(canvas);
            return canvas;
        },
    };
    sprites.requested = false;
    sprites.images = {};
    sprites.reset();
});

// The size of each sheet's file
const sheetSizes = () => Object.fromEntries(Object.entries(SHEETS).map(([sheet, file]) => {
    const png = readFileSync(new URL(`../public/sprites/${file}`, import.meta.url));
    assert.equal(png.toString('latin1', 1, 4), 'PNG', file);
    assert.equal(png.toString('latin1', 12, 16), 'IHDR', file);
    return [sheet, { width: png.readUInt32BE(16), height: png.readUInt32BE(20) }];
}));

test('every frame fits its sheet', () => {
    const sizes = sheetSizes();

    Object.entries(FRAMES).forEach(([name, { sheet, x, y, w, h }]) => {
        assert.ok(sizes[sheet], `${name} names a known sheet`);
        assert.ok(x >= 0 && y >= 0 && w > 0 && h > 0, name);
        assert.ok(x + w <= sizes[sheet].width && y + h <= sizes[sheet].height, `${name} is inside ${sheet}`);
    });
});

test('every room theme has a backdrop the size of a room and a row of tiles', () => {
    const sizes = sheetSizes();
    const themes = Object.keys(ROOM_THEMES);
    themes.forEach((theme) => {
        assert.deepEqual(sizes[backdropSheet(theme)], { width: 400, height: 300 }, theme);
        TILES.forEach(tile => assert.equal(FRAMES[theme + tile]?.sheet, 'tiles', theme + tile));
    });
    assert.deepEqual(sizes.tiles, { width: TILES.length * 10, height: themes.length * 10 });
});

test('AC2.3: the Crypt has a backdrop and tiles of its own', () => {
    const data = theme => readFileSync(new URL(`../public/sprites/${backdropSheet(theme)}.png`, import.meta.url));
    assert.notDeepEqual(data('crypt'), data('vale'));
    const [crypt, vale] = [roomTiles.TILE_ART.crypt, roomTiles.TILE_ART.vale];
    ['colors', 'fills', 'tops', 'plants', 'hang'].forEach(part => assert.notDeepEqual(crypt[part], vale[part], part));
});

// CI runs only this component's tests when only the client's themes change
test('every map of the server names a theme', () => {
    const maps = new URL('../../backend/pkg/quest/maps/', import.meta.url);
    const files = readdirSync(maps).filter(file => file.endsWith('.json'));
    assert.ok(files.length > 0);
    files.forEach((file) => {
        const { theme } = JSON.parse(readFileSync(new URL(file, maps), 'utf8'));
        assert.ok(Object.hasOwn(ROOM_THEMES, theme), `${file}: ${theme}`);
    });
});

test('sheets load once, and a failed one logs one error', (t) => {
    const error = t.mock.method(console, 'error', () => {});
    const images = [];
    globalThis.Image = class { constructor() { images.push(this); } };

    sprites.load();
    sprites.load();
    assert.equal(images.length, Object.keys(SHEETS).length);

    images.forEach(image => (image.src.endsWith('/sprites/quest.png') ? image.onerror() : image.onload()));
    assert.ok(sprites.isLoaded('tiles', backdropSheet(DEFAULT_THEME)));
    assert.equal(sprites.isLoaded('quest', 'tiles'), false);
    assert.equal(error.mock.callCount(), 1);
    assert.match(error.mock.calls[0].arguments[0], /quest\.png/);
});

// A block covering a rectangle given in cells, with its corners as the server sends them
const block = (column, row, width, height) => {
    const [left, top, right, bottom] = [column, row, column + width, row + height].map(cells => cells * 20);
    return new BlockGameObject({
        pts: [{ X: left, Y: top }, { X: right, Y: top }, { X: right, Y: bottom }, { X: left, Y: bottom }],
    });
};

test('fronts and shadows only where the ground below a block is free', () => {
    // Four cells wide, with a narrower block under its middle two
    const blocks = [block(2, 4, 4, 2), block(3, 6, 2, 1)];
    const tiles = tileCells(blocks.flatMap(({ serverState }) => gridCells(serverState.pts)), 'vale');

    const cellsOf = (pattern) => tiles.filter(({ frame }) => pattern.test(frame)).map(({ column, row }) => [column, row]);
    assert.deepEqual(cellsOf(/^valeTop[01]$/), [[2, 5], [5, 5], [3, 6], [4, 6]]);
    assert.deepEqual(cellsOf(/^valeHang$/), [[2, 6], [5, 6], [3, 7], [4, 7]]);
    assert.equal(cellsOf(/^valeFill[012]$/).length, 6);
});

test('plants grow behind blocks, in free cells only, the same every time', () => {
    // The edges of a room, and a pillar between them
    const cells = [block(0, 29, 40, 1), block(0, 0, 40, 1), block(10, 1, 2, 28)].flatMap(({ serverState }) => gridCells(serverState.pts));
    const tiles = tileCells(cells, 'vale');
    const filled = new Set(cells.map(String));
    const isFilled = (column, row) => filled.has(String([column, row]));

    const plants = tiles.filter(({ frame }) => /Plant[01]$/.test(frame));
    const shadows = tiles.filter(({ frame }) => /Hang$/.test(frame));
    assert.ok(plants.length > 0 && shadows.length > 0);
    plants.forEach(({ column, row }) => assert.ok(!isFilled(column, row) && isFilled(column, row + 1)));
    shadows.forEach(({ column, row }) => assert.ok(!isFilled(column, row) && isFilled(column, row - 1)));
    assert.equal(tiles.length, cells.length + plants.length + shadows.length);
    assert.deepEqual(tileCells(cells, 'vale'), tiles);
});

test('the block layer redraws only when blocks change', () => {
    const layer = new BlockLayer();
    const redraw = t => {
        const before = canvases[0]?.ctx.calls.length ?? 0;
        layer.render(recordingContext(), t.blocks, t.width ?? 800, t.height ?? 600);
        return canvases[0].ctx.calls.length > before;
    };
    const ground = block(0, 29, 40, 1);
    const ledge = block(5, 10, 4, 1);

    assert.equal(redraw({ blocks: [ground] }), true);
    assert.equal(redraw({ blocks: [ground] }), false);
    ground.setServerState({ pts: ground.serverState.pts.map(point => ({ ...point })) });
    assert.equal(redraw({ blocks: [ground] }), false, 'a full update with the same blocks');

    assert.equal(redraw({ blocks: [ground, ledge] }), true, 'a block added');
    assert.equal(redraw({ blocks: [ground] }), true, 'a block removed');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), true, 'a new canvas size');
    loadSheets('tiles');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), true, 'the tile sheet loaded');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), false);
    layer.setTheme('vale');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), true, 'a new theme');
    loadSheets('quest');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), false, 'a sheet that the layer does not draw loaded');
    loadSheets(backdropSheet('vale'));
    assert.equal(redraw({ blocks: [ground], width: 1000 }), true, 'the backdrop loaded');
    assert.equal(canvases.length, 1);
});

test('a room is drawn with the backdrop and tiles of its theme', () => {
    const themes = Object.keys(ROOM_THEMES);
    loadSheets('tiles', ...themes.map(backdropSheet));
    const draw = (name) => {
        canvases = [];
        const layer = new BlockLayer();
        if (name !== null) layer.setTheme(name);
        layer.render(recordingContext(), [block(0, 29, 40, 1)], 800, 600);
        const { ctx } = canvases[0];
        return {
            fill: ctx.fillStyles[0],
            backdrops: callsTo(ctx, 'drawImage').filter(([, image]) => image.sheet !== 'tiles'),
            tiles: framesDrawn(ctx).filter(Boolean),
        };
    };

    themes.forEach((theme) => {
        const { fill, backdrops, tiles } = draw(theme);
        assert.equal(fill, ROOM_THEMES[theme].backdropColor);
        assert.deepEqual(backdrops, [['drawImage', { sheet: backdropSheet(theme) }, 0, 0, 800, 600]]);
        assert.ok(tiles.length >= 40 && tiles.every(frame => frame.startsWith(theme)), theme);
    });
    // From a server with other themes, or with none
    ['volcano', 'toString', undefined].forEach((name) => {
        assert.equal(draw(name).backdrops[0][1].sheet, backdropSheet(DEFAULT_THEME), String(name));
    });
    const unknownYet = draw(null);
    assert.equal(unknownYet.fill, Constants.BACKDROP_COLOR);
    assert.deepEqual(unknownYet.backdrops, [], 'no backdrop that the theme would replace a moment later');
});

test('a block on the grid has a flat fill until the tile sheet loads', () => {
    new BlockLayer().render(recordingContext(), [block(1, 1, 2, 1)], 800, 600);
    const { ctx } = canvases[0];
    assert.equal(callsTo(ctx, 'fill').length, 1);
    assert.equal(callsTo(ctx, 'drawImage').length, 0);
});

test('an off-grid block falls back to a flat fill', () => {
    loadSheets('tiles');
    const offGrid = {
        'half a cell down': block(1, 1.5, 2, 1),
        'a triangle': new BlockGameObject({ pts: [{ X: 0, Y: 0 }, { X: 40, Y: 0 }, { X: 0, Y: 40 }] }),
        'a four-sided shape that is not a rectangle': new BlockGameObject({
            pts: [{ X: 0, Y: 0 }, { X: 40, Y: 0 }, { X: 60, Y: 40 }, { X: 0, Y: 40 }],
        }),
    };
    Object.entries(offGrid).forEach(([name, shape]) => {
        assert.equal(gridCells(shape.serverState.pts), null, name);

        canvases = [];
        new BlockLayer().render(recordingContext(), [shape, block(10, 10, 1, 1)], 800, 600);
        const { ctx } = canvases[0];
        assert.equal(callsTo(ctx, 'fill').length, 1, `${name} is filled`);
        const [{ X, Y }] = shape.serverState.pts;
        assert.deepEqual(callsTo(ctx, 'moveTo'), [['moveTo', X, Y]], name);
        assert.match(framesDrawn(ctx).at(-1), /^valeTop/, 'the block on the grid is tiled');
    });
});

test('the game draws its blocks through the cached layer, behind the rest', () => {
    loadSheets('tiles', 'quest');
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.setWorldSize(800, 600);
    const objectStates = {
        bolt: boltState('bolt'),
        ground: { objectType: 'block', ...block(0, 29, 2, 1).serverState },
    };
    const render = () => {
        const ctx = recordingContext();
        manager.render(ctx, performance.now());
        return callsTo(ctx, 'drawImage').map(([, image]) => image);
    };

    manager.handleGameStateUpdate({ fullUpdate: true, objectStates });
    assert.deepEqual(render(), [canvases[0], { sheet: 'quest' }]);
    framesDrawn(canvases[0].ctx).slice(-2).forEach(frame => assert.match(frame, /^valeTop/));
    assert.deepEqual(destinations(canvases[0].ctx).slice(-2), [[0, 580, 20, 20], [20, 580, 20, 20]]);

    const drawn = canvases[0].ctx.calls.length;
    manager.handleGameStateUpdate({ fullUpdate: true, objectStates: structuredClone(objectStates) });
    render();
    assert.equal(canvases[0].ctx.calls.length, drawn);
});

// Runs a list of {dx, dy} updates, stepMs apart, and returns the legs shown after each
test('the reticle sprite is centred on the pointer', () => {
    const manager = new GameStateManager();
    manager.setCurrentPlayerObjectId('player-1');
    manager.handleGameStateUpdate({ objectStates: { 'player-1': heroState('player-1') } });
    manager.handleMouseMove(200, 150);

    const plain = recordingContext();
    manager.drawReticle(plain);
    assert.deepEqual(framesDrawn(plain), []);
    assert.equal(callsTo(plain, 'arc').length, 1, 'a plain ring until the sheet loads');
    assert.equal(callsTo(plain, 'stroke').length, 2, 'its outline, then its line');

    loadSheets('quest');
    const ctx = recordingContext();
    manager.drawReticle(ctx);
    assert.deepEqual(framesDrawn(ctx), ['reticle']);
    assert.deepEqual(destinations(ctx), [[185, 135, 30, 30]]);
    assert.equal(callsTo(ctx, 'arc').length, 0);
});

test('a frame ends with the reticle, over everything else', () => {
    loadSheets('quest', 'tiles');
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.setWorldSize(800, 600);
    manager.setCurrentPlayerObjectId('player-1');
    manager.handleGameStateUpdate({
        objectStates: {
            'player-1': heroState('player-1'),
            bolt: boltState('bolt'),
        },
    });
    manager.handleMouseMove(200, 150);

    const ctx = recordingContext();
    manager.render(ctx, performance.now());
    assert.equal(framesDrawn(ctx).at(-1), 'reticle');
    const lastCall = (name) => ctx.calls.findLastIndex(([called]) => called === name);
    assert.ok(lastCall('fillText') >= 0, 'the frame has text');
    assert.ok(lastCall('drawImage') > lastCall('fillText'), 'over the text too');
});

test('player colour varies only in hue', () => {
    const hues = new Set();
    for (let i = 0; i < 1000; i++) {
        const id = `${(i * 2654435761 % 2 ** 32).toString(16)}-player-${i}`;
        const match = playerColor(id).match(/^hsl\((\d+), 65%, 50%\)$/);
        assert.ok(match, `${id}: ${playerColor(id)}`);
        assert.ok(Number(match[1]) < 360);
        assert.equal(playerColor(id), playerColor(id));
        hues.add(match[1]);
    }
    assert.ok(hues.size > 200, `${hues.size} hues`);
    // The same on every client: pinned, so a change of hash is noticed
    assert.equal(playerColor('player-1'), 'hsl(157, 65%, 50%)');
});

const HeroGameObject = RENDERERS.get('hero');

test('each player is tinted in its own colour', () => {
    loadSheets('quest');
    const players = ['player-1', 'player-2'].map(id => new HeroGameObject(heroState(id)));
    const tinted = players.map((player) => {
        const ctx = recordingContext();
        player.render(ctx, 0);
        return callsTo(ctx, 'drawImage').map(([, image]) => image).find(image => canvases.includes(image));
    });

    assert.equal(canvases.length, 2);
    assert.deepEqual(tinted.map(canvas => canvases.indexOf(canvas)), [0, 1]);
    assert.deepEqual(canvases.map(({ ctx }) => ctx.fillStyle), ['player-1', 'player-2'].map(playerColor));

    // The colour multiplies the grey frame, then is cut back to the frame's shape
    const { ctx } = canvases[0];
    assert.deepEqual(ctx.calls.map(([name, value]) => name === 'globalCompositeOperation' ? value : name),
        ['drawImage', 'multiply', 'fillRect', 'destination-in', 'drawImage']);
    assert.deepEqual(framesDrawn(ctx), ['heroTintSide0', 'heroTintSide0']);
    assert.deepEqual(callsTo(ctx, 'fillRect'), [['fillRect', 0, 0, 16, 18]]);
});

test('tinted frames are cached until the game resets', () => {
    loadSheets('quest');
    const manager = new GameStateManager();
    const player = new HeroGameObject(heroState('p'));
    player.render(recordingContext(), 0);
    player.render(recordingContext(), 16);
    assert.equal(canvases.length, 1);

    manager.reset();
    player.render(recordingContext(), 32);
    assert.equal(canvases.length, 2);
});

test('a mirrored frame covers the same place as the unmirrored one', () => {
    loadSheets('quest');
    const ctx = recordingContext();
    sprites.draw(ctx, 'heroSide0', 30, 40, { flip: true });
    const { w, h } = FRAMES.heroSide0;
    assert.deepEqual(callsTo(ctx, 'translate'), [['translate', 2 * 30 + w * ART_SCALE, 0]]);
    assert.deepEqual(callsTo(ctx, 'scale'), [['scale', -1, 1]]);
    assert.deepEqual(destinations(ctx), [[30, 40, w * ART_SCALE, h * ART_SCALE]]);
});

test('every sprite is used: each sheet holds frames or is a backdrop, and the client draws each frame', () => {
    const files = readdirSync(new URL('../public/sprites/', import.meta.url));
    assert.deepEqual(files.sort(), Object.values(SHEETS).sort(), 'the files and the sheets');

    loadSheets(...Object.keys(SHEETS));
    const drawn = new Set();
    const draw = t => {
        const ctx = recordingContext();
        t(ctx);
        [ctx, ...canvases.map(canvas => canvas.ctx)].forEach(context => framesDrawn(context).forEach(name => drawn.add(name)));
    };

    // Actors in every pose, with every weapon, in every part of an attack
    const clockMs = performance.now();
    const looks = [
        ...['', 'longsword', 'bow'].map(wpn => ({ objectType: 'hero', wpn })),
        ...['skeleton', 'archer', 'brute', 'marauder', 'hunter', 'shieldbearer'].map(kind => ({ objectType: 'enemy', kind })),
    ];
    for (const look of looks) for (const dir of [0, Math.PI / 2, -Math.PI / 2]) for (const sw of ['', 'windup', 'strike', 'recovery']) {
        for (const ms of [0, 100, 200, 2000]) for (const dx of [0, 100]) {
            const Renderer = RENDERERS.get(look.objectType);
            draw(ctx => new Renderer(heroState('p', { ...look, dir, sw, dx })).render(ctx, clockMs + ms));
        }
    }
    for (const act of ['guard', 'stagger']) for (const ms of [0, 150]) {
        draw(ctx => new (RENDERERS.get('hero'))(heroState('p', { act })).render(ctx, 300_000 + ms));
    }
    draw(ctx => new (RENDERERS.get('enemy'))(heroState('p', { objectType: 'enemy', kind: 'shieldbearer', act: 'guard' })).render(ctx, clockMs));
    // In the middle of each frame, as at its edge a rounding error decides which one shows
    for (const ms of [50, 150, 250, 350]) {
        const roller = new HeroGameObject(heroState('p'));
        roller.setServerState(heroState('p', { act: 'roll', dx: 270 }));
        roller.rollStartMs = clockMs;
        draw(ctx => roller.render(ctx, clockMs + ms));
    }
    // The rest of what lies on the ground, flies and burns
    draw(ctx => new (RENDERERS.get('bolt'))(boltState('b')).render(ctx, clockMs));
    for (const kind of ['longsword', 'bow']) {
        draw(ctx => new (RENDERERS.get('item'))({ id: 'i', objectType: 'item', kind, x: 1, y: 1, own: '' }).render(ctx, clockMs));
    }
    const viewer = new HeroGameObject(heroState('p', { cp: 'c' }));
    for (const ms of Array.from({ length: 20 }, (_, i) => i * 100)) for (const seenBy of [viewer, undefined]) {
        draw(ctx => new (RENDERERS.get('checkpoint'))({ id: 'c', objectType: 'checkpoint', x: 1, y: 1, rad: 14 }).render(ctx, clockMs + ms, seenBy));
    }
    draw(ctx => sprites.draw(ctx, 'reticle', 0, 0));
    const cells = Array.from({ length: 900 }, (_, i) => [i % 30, 2 * Math.floor(i / 30)]);
    const ground = [...cells, ...cells.map(([column, row]) => [column, row + 100]), ...cells.map(([column, row]) => [column, row + 101])];
    Object.keys(ROOM_THEMES).forEach(theme => draw(ctx => tileCells(ground, theme).forEach(({ frame }) => sprites.draw(ctx, frame, 0, 0))));

    assert.deepEqual(Object.keys(FRAMES).filter(name => !drawn.has(name)), []);
});
