// Draws the pixel art of the rooms into public/sprites/: a backdrop for each theme,
// and the sheet with the tiles of them all. The images are checked in; run
// `node scripts/generate-room-art.js` from frontend/ after changing this file.
const path = require('path');

const { BAYER, Picture, createRandom } = require('./pixel-art');
const { TILE_ART } = require('./room-tiles');
const { ROOM_THEMES } = require('../public/RoomThemes.js');

const OUT_DIR = path.join(__dirname, '../public/sprites');

// A room is 800x600 game pixels, 2 to an art pixel
const WIDTH = 400;
const HEIGHT = 300;

// Players, arrows, the aim line and some text are drawn right on the backdrop, and
// several of them are dark. Every backdrop colour has to be at least this bright (of 255).
const MIN_BRIGHTNESS = 160;

// Set for each theme before it is drawn, at the end of this file
let random, randomInt, pick;

// --------------------------------------------------------------------- shared

// Bands of colours dithered into each other down to the horizon, the last one below it
function drawGradient(p, horizon, colors) {
    for (let y = 0; y < p.height; y++) {
        const t = Math.min(y / horizon, 1) * (colors.length - 1);
        for (let x = 0; x < p.width; x++) {
            const next = t % 1 > (BAYER[y % 4][x % 4] + 0.5) / 16 ? 1 : 0;
            p.set(x, y, colors[Math.min(Math.floor(t) + next, colors.length - 1)]);
        }
    }
}

function drawDisc(p, cx, cy, r, color) {
    for (let y = -r; y <= r; y++) {
        const half = Math.round(Math.sqrt(r * r - y * y + r * 0.6));
        p.rect(cx - half, cy + y, half * 2 + 1, 1, color);
    }
}

// Puffs on a flat base at y
function drawCloud(p, x, y, width, { light, base, shade }) {
    const puffs = [];
    for (let i = 0; i < width; i += randomInt(5, 9)) {
        const middle = 1 - Math.abs(i / width - 0.5) * 2;
        puffs.push([x + i, Math.round(3 + middle * width * 0.14 + random() * 3)]);
    }
    const layer = (dx, dy, shrink, color) => puffs.forEach(([cx, r]) => {
        for (let j = -r; j + dy <= 0; j++) {
            const half = Math.round(Math.sqrt(r * r - j * j)) - shrink;
            if (half > 0) p.rect(cx - half + dx, y + j + dy, half * 2 + 1, 1, color);
        }
    });
    layer(0, 0, 0, light);
    layer(1, 3, 1, base);
    layer(2, 7, 2, shade);
}

// Land below an edge that wanders around base. Returns the height of the edge at x
function drawLand(p, base, waves, color, rim) {
    const phases = waves.map(() => random() * 7);
    const edge = (x) => Math.round(waves.reduce((sum, [size, length], i) => sum + size * Math.sin(x / length + phases[i]), base));
    for (let x = 0; x < p.width; x++) {
        p.rect(x, edge(x), 1, p.height - edge(x), color);
        p.rect(x, edge(x), 1, 2, rim);
    }
    return edge;
}

function drawTree(p, x, bottom, r, { light, base, trunk }) {
    p.rect(x - 1, bottom - r, 2, r, trunk);
    drawDisc(p, x, bottom - r * 2, r, base);
    drawDisc(p, x - Math.ceil(r / 4), bottom - r * 2 - Math.ceil(r / 4), Math.floor(r * 0.6), light);
}

// --------------------------------------------------------------------- meadow

function drawMeadow(p) {
    drawGradient(p, 200, ['#a8d7f3', '#bde1f5', '#d2ebf7', '#e7f5fa']);
    drawDisc(p, 322, 48, 20, '#fdf6d2');
    drawDisc(p, 322, 48, 15, '#fffbe6');
    const cloud = { light: '#ffffff', base: '#f3fafd', shade: '#dcecf5' };
    [[20, 62, 74], [150, 38, 50], [214, 92, 88], [330, 112, 62], [66, 126, 46]].forEach(([x, y, width]) => drawCloud(p, x, y, width, cloud));
    drawLand(p, 186, [[14, 37], [5, 13]], '#bcdcdc', '#cbe6e2');
    const far = drawLand(p, 206, [[9, 51], [3, 17]], '#b4dcb9', '#c8e8c4');
    for (let x = 6; x < WIDTH; x += randomInt(8, 22)) drawTree(p, x, far(x) + 3, randomInt(3, 5), { light: '#b2dbac', base: '#a2cfa2', trunk: '#b7b394' });

    // A windmill on the far hills
    const [mx, my] = [112, far(112) + 4];
    for (let j = 0; j < 30; j++) p.rect(mx - 4 - (j >> 3), my - 30 + j, 9 + (j >> 3) * 2, 1, '#eee5d0');
    for (let j = 0; j < 7; j++) p.rect(mx - j, my - 37 + j, j * 2 + 1, 1, '#dba99c');
    p.rect(mx - 1, my - 8, 4, 8, '#c9b296');
    for (let i = 2; i < 17; i++) {
        [[1, 1], [-1, 1], [1, -1], [-1, -1]].forEach(([dx, dy]) => p.rect(mx + dx * i, my - 28 + dy * i, 2, i > 5 ? 3 : 1, '#c5ab90'));
    }

    const near = drawLand(p, 236, [[10, 63], [2, 19]], '#a5d39a', '#bfe5ac');
    [24, 58, 178, 226, 288, 362, 386].forEach(x => drawTree(p, x, near(x) + 4, randomInt(8, 12), { light: '#a8d69b', base: '#92c48f', trunk: '#b5a283' }));
    const front = drawLand(p, 268, [[5, 47], [2, 11]], '#98ca8c', '#b4dea0');
    for (let i = 0; i < 150; i++) { // grass and flowers
        const x = randomInt(0, WIDTH - 1);
        p.rect(x, randomInt(front(x) + 4, HEIGHT - 1), 1, 2, pick(['#b4dea0', '#b4dea0', '#fdf3c0', '#f7c9d0']));
    }
}

// ---------------------------------------------------------------------- files

function checkBrightness(p, theme) {
    for (let i = 0; i < p.data.length; i += 4) {
        const [r, g, b] = p.data.subarray(i, i + 3);
        if (r * 0.299 + g * 0.587 + b * 0.114 < MIN_BRIGHTNESS) {
            throw new Error(`${theme}: rgb(${r}, ${g}, ${b}) is too dark for a backdrop`);
        }
    }
}

// The columns of the sheet of tiles: the entries of TILES in public/Sprites.js, which are fills,
// tops, plants and hang
const TILE_COLUMNS = 8;

// The sheet of tiles: a row per theme
function drawTiles() {
    const size = 10;
    const themes = Object.keys(ROOM_THEMES);
    const p = new Picture(TILE_COLUMNS * size, themes.length * size);
    themes.forEach((theme, row) => {
        const { colors, fills, tops, plants, hang } = TILE_ART[theme];
        const onFill = (top) => fills[0].map((line, y) => [...line].map((c, x) => {
            const over = top[y]?.[x] ?? '.';
            return over === '.' ? c : over;
        }).join(''));
        const onFloor = (plant) => [...Array(size - plant.length).fill(''), ...plant];
        [...fills, ...tops.map(onFill), ...plants.map(onFloor), hang].forEach((rows, column) => {
            p.stamp(column * size, row * size, rows, colors);
        });
    });
    p.save(path.join(OUT_DIR, 'tiles.png'));
}

// ----------------------------------------------------------------------- vale

// Ground seen from above. It repeats over the map, so nothing may be cut at its edges
function drawVale(p) {
    const wrap = (value, size) => (value % size + size) % size;
    const spot = (x, y, w, h, color) => {
        for (let j = 0; j < h; j++) for (let i = 0; i < w; i++) p.set(wrap(x + i, WIDTH), wrap(y + j, HEIGHT), color);
    };
    p.rect(0, 0, WIDTH, HEIGHT, '#b5d58c');
    for (let i = 0; i < 46; i++) { // patches of other grass, with ragged edges
        const [x, y, r, color] = [randomInt(0, WIDTH), randomInt(0, HEIGHT), randomInt(9, 26), pick(['#add083', '#bddb96'])];
        for (let j = -r; j <= r; j++) {
            const half = Math.round(Math.sqrt(r * r - j * j) * 1.3) + randomInt(-2, 2);
            if (half > 0) spot(x - half, y + j, half * 2, 1, color);
        }
    }
    for (let i = 0; i < 900; i++) { // blades
        const [x, y] = [randomInt(0, WIDTH), randomInt(0, HEIGHT)];
        spot(x, y, 1, 2, '#9cc274');
        if (i % 3 === 0) spot(x + 2, y + 1, 1, 1, '#9cc274');
    }
    for (let i = 0; i < 70; i++) { // flowers and pebbles
        const [x, y] = [randomInt(0, WIDTH), randomInt(0, HEIGHT)];
        if (i % 3 === 0) {
            spot(x, y, 3, 2, '#c6c2b2');
            spot(x, y + 1, 3, 1, '#aca898');
        } else {
            spot(x, y, 2, 2, pick(['#fff6d8', '#f7e3a0', '#e9d3ea']));
        }
    }
}

const BACKDROPS = {
    meadow: drawMeadow,
    vale: drawVale,
};

Object.keys(ROOM_THEMES).forEach((theme, i) => {
    // Seeded for each theme, so that changing one leaves the others as they are
    ({ random, randomInt, pick } = createRandom(100 + i));
    const p = new Picture(WIDTH, HEIGHT);
    BACKDROPS[theme](p);
    checkBrightness(p, theme);
    p.save(path.join(OUT_DIR, `backdrop-${theme}.png`));
});
drawTiles();
