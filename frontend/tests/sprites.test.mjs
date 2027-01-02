import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { beforeEach, test } from 'node:test';

import { BlockLayer } from '../public/BlockLayer.js';
import { project } from '../public/Camera.js';
import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { playerColor } from '../public/PlayerColor.js';
import { DEFAULT_THEME, ROOM_THEMES } from '../public/RoomThemes.js';
import { ACTOR_POSES, backdropSheet, FRAMES, ROLL_FRAMES, SHEETS, sprites, TILE_ROW_HEIGHT, TILE_SHEET_WIDTH } from '../public/Sprites.js';
import { gridCells, Walls } from '../public/Walls.js';
import { BlockGameObject } from '../public/game_objects/BlockGameObject.js';
import { RENDERERS } from '../public/game_objects/registry.js';
import roomTiles from '../scripts/room-tiles.js';
import { boltState, heroState, shownAt } from './fake-browser.mjs';
import { brightness, readSprites, rgbOf } from './png.mjs';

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

// The 8 directions on the ground that an actor is drawn in
const DIRECTIONS = Array.from({ length: 8 }, (_, i) => i * Math.PI / 4);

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

test('every room theme has a backdrop of 20 by 20 cells and a row of tiles', () => {
    const sizes = sheetSizes();
    const themes = Object.keys(ROOM_THEMES);
    themes.forEach((theme) => {
        assert.deepEqual(sizes[backdropSheet(theme)], { width: 560, height: 280 }, theme);
    });
    assert.deepEqual(sizes.tiles, { width: TILE_SHEET_WIDTH, height: themes.length * TILE_ROW_HEIGHT });
});

// Everything in play is drawn on it, and has much that is brighter than 130 (see below)
test('no colour of the ground is brighter than 90, nor the plain one that shows until its picture has loaded', () => {
    const tooBright = [];
    const check = (color, what) => { if (brightness(color) > 90) tooBright.push(`${what}: ${color}`); };
    for (const [theme, { backdropColor }] of Object.entries(ROOM_THEMES)) {
        check(rgbOf(backdropColor), theme);
        const { width, height, at } = readSprites(SHEETS[backdropSheet(theme)]);
        for (let y = 0; y < height; y++) for (let x = 0; x < width; x++) if (at(x, y)[3]) check(at(x, y), `${theme} at ${x}, ${y}`);
    }
    check(rgbOf(Constants.BACKDROP_COLOR), 'without a theme');
    assert.deepEqual(tooBright, []);
});

const ACTORS = ['hero', 'skeleton', 'archer', 'marauder', 'hunter', 'shieldbearer', 'brute', 'bruteLow', 'warden', 'wardenLow', 'osk', 'oskLow'];
const STEPS = ACTOR_POSES.flatMap(pose => [pose + 0, pose + 1]);
const quest = readSprites(SHEETS.quest);
// The pixels of a frame, left to right and top to bottom
const pixelsOf = ({ x, y, w, h }) => Array.from({ length: w * h }, (_, i) => quest.at(x + i % w, y + Math.floor(i / w)));
const mirroredPixelsOf = (frame) => {
    const pixels = pixelsOf(frame);
    return pixels.map((_, i) => pixels[i - i % frame.w + frame.w - 1 - i % frame.w]);
};

test('a quarter of each figure, weapon and effect or more is brighter than 130, for a hero in every colour', () => {
    // The part of what is not clear that is bright
    const brightShare = (pixels) => {
        const shown = pixels.filter(([, , , alpha]) => alpha);
        return shown.filter(pixel => brightness(pixel) >= 130).length / shown.length;
    };
    const names = Object.keys(FRAMES).filter(name => FRAMES[name].sheet === 'quest' && !/^(hero|heroTint)(Roll)?(Down|Side|Up)/.test(name));
    // A fire that is out is no more than a mark on the ground
    const shares = Object.fromEntries(names.filter(name => name !== 'fireOut').map(name => [name, brightShare(pixelsOf(FRAMES[name]))]));
    const poses = Object.keys(FRAMES).filter(name => name.startsWith('heroTint')).map(name => name.slice('heroTint'.length));
    assert.equal(poses.length, 10 + 20, 'the steps and the rolls');
    for (const pose of poses) {
        const [body, tint] = ['hero', 'heroTint'].map(name => pixelsOf(FRAMES[name + pose]));
        for (let hue = 0; hue < 360; hue += 5) {
            const color = rgbOf(`hsl(${hue}, ${Constants.PLAYER_COLOR_SATURATION_PCT}%, ${Constants.PLAYER_COLOR_LIGHTNESS_PCT}%)`);
            const shown = body.map((pixel, i) => (tint[i][3] ? [...color.map((part, j) => part * tint[i][j] / 255), 255] : pixel));
            shares[`hero${pose} of hue ${hue}`] = brightShare(shown);
        }
    }
    assert.deepEqual(Object.entries(shares).filter(([, share]) => !(share >= 0.25)), []);
});

test('the picture of each weapon that sweeps ends at its tip, which is drawn at the end of the reach', () => {
    for (const name of ['sword', 'longsword', 'greatsword', 'boneClub', 'axe', 'mace', 'glaive', 'bellMace']) {
        const { w } = FRAMES[name];
        assert.ok(pixelsOf(FRAMES[name]).some(([, , , alpha], i) => alpha && i % w === w - 1), name);
    }
});

test('the colour of a player is brighter than 110 in every hue, and hues a sixth of the circle apart look different', () => {
    const color = hue => rgbOf(`hsl(${hue % 360}, ${Constants.PLAYER_COLOR_SATURATION_PCT}%, ${Constants.PLAYER_COLOR_LIGHTNESS_PCT}%)`);
    for (let hue = 0; hue < 360; hue++) {
        assert.ok(brightness(color(hue)) >= 110, `${hue}: ${brightness(color(hue))}`);
        const other = color(hue + 60);
        // Of the 441 between black and white
        const apart = Math.hypot(...color(hue).map((part, i) => part - other[i]));
        assert.ok(apart > 60, `${hue} and ${hue + 60} are ${apart} apart`);
    }
});

test('each figure has a picture for each direction and step, and no two directions look the same', () => {
    ACTORS.forEach((actor) => {
        const pictures = STEPS.map(step => ({ step, pixels: String(pixelsOf(FRAMES[actor + step])) }));
        assert.equal(new Set(pictures.map(({ pixels }) => pixels)).size, 10, `${actor} has the same picture twice`);
        // Nor does a direction to the left, which is a mirrored one, look like one to the right or in the middle
        const mirrored = STEPS.filter(step => step.includes('Side')).map(step => String(mirroredPixelsOf(FRAMES[actor + step])));
        assert.equal(new Set([...pictures.map(({ pixels }) => pixels), ...mirrored]).size, 16, actor);
    });
});

test('in each quarter of its turn a roll looks different in each of the eight directions', () => {
    for (let turn = 0; turn < ROLL_FRAMES; turn++) {
        // The body and what is tinted, which lies over it
        const picture = (pose, read) => String(['heroRoll', 'heroTintRoll'].map(name => read(FRAMES[name + pose + turn])));
        const pictures = [
            ...ACTOR_POSES.map(pose => picture(pose, pixelsOf)),
            ...ACTOR_POSES.filter(pose => pose.includes('Side')).map(pose => picture(pose, mirroredPixelsOf)),
        ];
        assert.equal(new Set(pictures).size, 8, `quarter ${turn}`);
    }
});

test('figures, weapons and the fire keep their size on the screen and fill their frames', () => {
    const sizes = {
        ...Object.fromEntries(ACTORS.map(actor => [`${actor}Down0`, /^(warden|osk)/.test(actor) ? [56, 64] : actor.startsWith('brute') ? [48, 52] : [32, 36]])),
        heroRollDown0: [28, 28],
        sword: [28, 10], boneClub: [27, 10], mace: [28, 10], longsword: [36, 10], maul: [32, 14], axe: [28, 18],
        archerBow0: [20, 30], heroBow0: [20, 30], hunterBow0: [20, 30], bolt: [24, 10], heavyBolt: [38, 16], firebolt: [30, 14], fireball: [40, 22], icebolt: [32, 14], lightning: [46, 12], glaive: [52, 18], greatsword: [46, 14], bellMace: [46, 18], oskShield: [14, 46], oskShieldDown: [18, 26], shield: [12, 32], shieldDown: [12, 16],
        guard: [16, 44], reticle: [30, 30], fireOut: [28, 32], fireLit0: [28, 32], fireLit1: [28, 32],
        maren: [32, 36], tobb: [32, 36], hangedMan: [56, 72], ilse: [32, 36], peddler: [32, 40], cart: [64, 36],
        pell: [24, 30], dace: [32, 36], aldous: [32, 40], woodenHorse: [28, 28], ragDoll: [20, 26], tinWhistle: [28, 18], inscription: [36, 36],
    };
    for (const [name, [width, height]] of Object.entries(sizes)) {
        const ctx = recordingContext();
        loadSheets('quest');
        sprites.draw(ctx, name, 0, 0);
        assert.deepEqual(destinations(ctx), [[0, 0, width, height]], name);
        // And it fills that place
        const { w } = FRAMES[name];
        const shown = pixelsOf(FRAMES[name]).flatMap(([, , , alpha], i) => (alpha ? [[i % w, Math.floor(i / w)]] : []));
        const reach = axis => Math.max(...shown.map(at => at[axis])) - Math.min(...shown.map(at => at[axis])) + 1;
        // A figure stands upright, but for the brute with its head down and a boss in its charge
        const least = ACTORS.includes(name.slice(0, -'Down0'.length)) && !name.includes('Low') ? 0.9 : 0.75;
        if (name !== 'fireOut') assert.ok(reach(1) >= height * least, `${name} is ${reach(1)} high`);
        assert.ok(reach(0) >= width * 0.5, `${name} is ${reach(0)} wide`);
    }
});

test('AC2.3: the Crypt has a backdrop and tiles of its own', () => {
    const data = theme => readFileSync(new URL(`../public/sprites/${backdropSheet(theme)}.png`, import.meta.url));
    assert.notDeepEqual(data('crypt'), data('vale'));
    const [crypt, vale] = [roomTiles.TILE_ART.crypt, roomTiles.TILE_ART.vale];
    ['colors', 'shades', 'tops', 'sides'].forEach(part => assert.notDeepEqual(crypt[part], vale[part], part));
});

test('the Parish has a backdrop and tiles of its own', () => {
    const data = theme => readFileSync(new URL(`../public/sprites/${backdropSheet(theme)}.png`, import.meta.url));
    for (const other of ['vale', 'crypt']) {
        assert.notDeepEqual(data('parish'), data(other));
        ['colors', 'shades', 'tops', 'sides'].forEach(part => assert.notDeepEqual(roomTiles.TILE_ART.parish[part], roomTiles.TILE_ART[other][part], part));
    }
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
    layer.setTheme('vale');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), true, 'a new theme');
    loadSheets('quest', 'tiles');
    assert.equal(redraw({ blocks: [ground], width: 1000 }), false, 'sheets that the layer does not draw loaded');
    loadSheets(backdropSheet('vale'));
    assert.equal(redraw({ blocks: [ground], width: 1000 }), true, 'the backdrop loaded');
    assert.equal(canvases.length, 1);
});

test('the ground is drawn with the backdrop of its theme', () => {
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
            backdrops: callsTo(ctx, 'drawImage'),
        };
    };

    themes.forEach((theme) => {
        const { fill, backdrops } = draw(theme);
        assert.equal(fill, ROOM_THEMES[theme].backdropColor);
        assert.equal(backdrops.length, 4);
        assert.deepEqual(backdrops[0], ['drawImage', { sheet: backdropSheet(theme) }, -280, 0, 560, 280]);
    });
    // From a server with other themes, or with none
    ['volcano', 'toString', undefined].forEach((name) => {
        assert.equal(draw(name).backdrops[0][1].sheet, backdropSheet(DEFAULT_THEME), String(name));
    });
    const unknownYet = draw(null);
    assert.equal(unknownYet.fill, Constants.BACKDROP_COLOR);
    assert.deepEqual(unknownYet.backdrops, [], 'no backdrop that the theme would replace a moment later');
});

test('a wall has a shadow on the ground, which reaches to the east of it', () => {
    new BlockLayer().render(recordingContext(), [block(2, 3, 2, 1)], 800, 600);
    const { ctx } = canvases[0];
    assert.equal(ctx.fillStyles.at(-1), Constants.WALL_SHADOW_COLOR);
    const lastPath = ctx.calls.slice(ctx.calls.findLastIndex(([name]) => name === 'beginPath'));
    assert.equal(lastPath.filter(([name]) => name === 'fill').length, 1, 'one fill, or the shadows would add up');
    const corners = lastPath.filter(([name]) => ['moveTo', 'lineTo'].includes(name)).map(([, x, y]) => `${x},${y}`);
    // The east side of the wall is at x = 80, from y = 60 to 80
    for (const y of [60, 80]) for (const x of [80, 80 + Constants.WALL_SHADOW_PX]) {
        const at = project({ x, y });
        assert.ok(corners.includes(`${at.x},${at.y}`), `${x}, ${y}`);
    }
});

const EVERYTHING = { left: -1e4, top: -1e4, right: 1e4, bottom: 1e4 };
const wallsDrawn = (...blocks) => {
    const walls = new Walls();
    walls.setBlocks(blocks);
    const ctx = recordingContext();
    walls.update(0, [], EVERYTHING).forEach(piece => piece.draw(ctx, 'vale'));
    return ctx;
};

test('a wall has plain sides until the tile sheet loads, and then tiles in the same places', () => {
    const wall = block(1, 1, 2, 1);
    const plain = wallsDrawn(wall);
    assert.equal(callsTo(plain, 'drawImage').length, 0);
    // Two tops, two sides to the south and one to the east
    assert.equal(callsTo(plain, 'fill').length, 5);
    loadSheets('tiles');
    const tiled = wallsDrawn(wall);
    assert.equal(callsTo(tiled, 'fill').length, 0);
    assert.deepEqual(framesDrawn(tiled).map(name => name.replace(/\d$/, '')), ['valeTop', 'valeLeft', 'valeTop', 'valeLeft', 'valeRight']);
    // Without the clear pixel around it, the top of the first cell is 56 px over its diamond on the ground
    const { x, y } = project({ x: 20, y: 20 });
    assert.deepEqual(destinations(tiled)[0], [x - 14 - 1, y - 56 - 1, 30, 15]);
});

test('a block off the grid is a plain shape of the same height', () => {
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
        const ctx = wallsDrawn(shape, block(10, 10, 1, 1));
        assert.match(framesDrawn(ctx).join(), /valeTop/, 'the block on the grid is tiled');
        // The top comes last, as high as that of the others
        const lines = ctx.calls.filter(([called]) => ['beginPath', 'moveTo', 'lineTo'].includes(called));
        const top = lines.slice(lines.findLastIndex(([called]) => called === 'beginPath') + 1).map(([, x, y]) => [x, y]);
        assert.deepEqual(top, shape.serverState.pts.map(({ X, Y }) => project({ x: X, y: Y })).map(({ x, y }) => [x, y - 56]), name);
        // With the sides that face the viewer: one along the diagonal of the triangle, or the two of the others
        assert.equal(callsTo(ctx, 'fill').length, name === 'a triangle' ? 2 : 3, name);
    });
});

test('the game draws the ground from a picture, and then the walls and what flies before them', () => {
    loadSheets('tiles', 'quest');
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.setWorldSize(800, 600);
    const objectStates = {
        bolt: boltState('bolt', { x: 170, y: 130 }),
        // Behind the bolt, in the view, which begins at the north corner of the world
        ground: { objectType: 'block', ...block(6, 5, 2, 1).serverState },
    };
    const render = () => {
        const ctx = recordingContext();
        manager.render(ctx, performance.now());
        return callsTo(ctx, 'drawImage').map(([, image]) => image);
    };

    manager.handleGameStateUpdate({ fullUpdate: true, objectStates });
    const images = render();
    assert.equal(images[0], canvases[0]);
    assert.deepEqual(images.slice(1), [...Array(5).fill({ sheet: 'tiles' }), { sheet: 'quest' }]);

    const drawn = canvases[0].ctx.calls.length;
    manager.handleGameStateUpdate({ fullUpdate: true, objectStates: structuredClone(objectStates) });
    render();
    assert.equal(canvases[0].ctx.calls.length, drawn);
});

// Runs a list of {dx, dy} updates, stepMs apart, and returns the legs shown after each
test('the reticle sprite is centred on the mouse', () => {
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
    const { x, y } = shownAt(manager, 200, 150, { inBody: true });
    assert.deepEqual(destinations(ctx), [[x - 15, y - 15, 30, 30]]);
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
        const match = playerColor(id).match(/^hsl\((\d+), 65%, 70%\)$/);
        assert.ok(match, `${id}: ${playerColor(id)}`);
        assert.ok(Number(match[1]) < 360);
        assert.equal(playerColor(id), playerColor(id));
        hues.add(match[1]);
    }
    assert.ok(hues.size > 200, `${hues.size} hues`);
    // The same on every client: pinned, so a change of hash is noticed
    assert.equal(playerColor('player-1'), 'hsl(157, 65%, 70%)');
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
    assert.deepEqual(framesDrawn(ctx), ['heroTintDownSide0', 'heroTintDownSide0']);
    assert.deepEqual(callsTo(ctx, 'fillRect'), [['fillRect', 0, 0, 32, 36]]);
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
    assert.deepEqual(callsTo(ctx, 'translate'), [['translate', 2 * 30 + w, 0]]);
    assert.deepEqual(callsTo(ctx, 'scale'), [['scale', -1, 1]]);
    assert.deepEqual(destinations(ctx), [[30, 40, w, h]]);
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
        ...['', 'longsword', 'bow', 'greatsword', 'mace'].map(wpn => ({ objectType: 'hero', wpn })),
        ...['skeleton', 'archer', 'brute', 'marauder', 'hunter', 'shieldbearer'].map(kind => ({ objectType: 'enemy', kind })),
        ...['warden', 'osk'].flatMap(kind => ['sweep', 'charge'].map(atk => ({ objectType: 'enemy', kind, atk }))),
    ];
    for (const look of looks) for (const dir of DIRECTIONS) for (const sw of ['', 'windup', 'strike', 'recovery']) {
        for (const progress of [0, 0.5, 1]) for (const walkedPx of [0, 14, 42]) {
            const walk = walkedPx && { dx: 100 * Math.cos(dir), dy: 100 * Math.sin(dir) };
            const actor = new (RENDERERS.get(look.objectType))(heroState('p', { ...look, dir, sw, ...walk, endMs: 1000 * (1 - progress), partMs: 1000 }));
            const atMs = actor.clientState.lastUpdateFromServer;
            for (const ms of [0, 10 * walkedPx]) actor.animate(atMs + ms, 0);
            draw(ctx => actor.render(ctx, atMs + 10 * walkedPx));
        }
    }
    for (const act of ['guard', 'stagger']) for (const ms of [0, 150]) {
        draw(ctx => new (RENDERERS.get('hero'))(heroState('p', { act })).render(ctx, 300_000 + ms));
    }
    for (const kind of ['shieldbearer', 'osk']) {
        draw(ctx => new (RENDERERS.get('enemy'))(heroState('p', { objectType: 'enemy', kind, act: 'guard' })).render(ctx, clockMs));
    }
    // In the middle of each frame, as at its edge a rounding error decides which one shows
    for (const dir of DIRECTIONS) for (const ms of [50, 150, 250, 350]) {
        const roller = new HeroGameObject(heroState('p'));
        roller.setServerState(heroState('p', { act: 'roll', dx: 270 * Math.cos(dir), dy: 270 * Math.sin(dir), endMs: 400, partMs: 400 }));
        roller.animate(clockMs, ms);
        draw(ctx => roller.render(ctx, clockMs));
    }
    // The rest of what lies on the ground, flies and burns
    draw(ctx => new (RENDERERS.get('bolt'))(boltState('b')).render(ctx, clockMs));
    draw(ctx => new (RENDERERS.get('bolt'))({ ...boltState('b'), rad: 8 }).render(ctx, clockMs));
    for (const atk of ['firebolt', 'fireball', 'icebolt', 'lightning']) draw(ctx => new (RENDERERS.get('bolt'))({ ...boltState('b'), atk }).render(ctx, clockMs));
    for (const kind of ['longsword', 'bow']) {
        draw(ctx => new (RENDERERS.get('item'))({ id: 'i', objectType: 'item', kind, x: 1, y: 1, own: '' }).render(ctx, clockMs));
    }
    const viewer = new HeroGameObject(heroState('p', { cp: 'c' }));
    for (const ms of Array.from({ length: 20 }, (_, i) => i * 100)) for (const seenBy of [viewer, undefined]) {
        draw(ctx => new (RENDERERS.get('checkpoint'))({ id: 'c', objectType: 'checkpoint', x: 1, y: 1, rad: 14 }).render(ctx, clockMs + ms, seenBy));
    }
    for (const look of ['maren', 'tobb', 'hangedMan', 'ilse', 'peddler', 'cart', 'pell', 'dace', 'aldous', 'woodenHorse', 'ragDoll', 'tinWhistle', 'inscription']) {
        draw(ctx => new (RENDERERS.get('npc'))({ id: 'n', objectType: 'npc', name: 'N', look, x: 1, y: 1 }).render(ctx, clockMs));
    }
    draw(ctx => sprites.draw(ctx, 'reticle', 0, 0));
    const rock = new Walls();
    rock.setBlocks(Array.from({ length: 200 }, (_, i) => block(2 * (i % 20), 2 * Math.floor(i / 20), 1, 1)));
    Object.keys(ROOM_THEMES).forEach(theme => draw(ctx => rock.update(0, [], EVERYTHING).forEach(piece => piece.draw(ctx, theme))));

    assert.deepEqual(Object.keys(FRAMES).filter(name => !drawn.has(name)), []);
});
