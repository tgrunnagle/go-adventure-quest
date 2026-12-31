// Draws the pixel art of the rooms into public/sprites/: a backdrop for each theme,
// and the sheet with the tiles of them all. The images are checked in; run
// `node scripts/generate-room-art.js` from frontend/ after changing this file.
const path = require('path');

const { Picture, createRandom } = require('./pixel-art');
const { TILE_ART } = require('./room-tiles');
const { ROOM_THEMES } = require('../public/RoomThemes.js');

const OUT_DIR = path.join(__dirname, '../public/sprites');

// A room is 800x600 game pixels, 2 to an art pixel
const WIDTH = 400;
const HEIGHT = 300;

// Actors, bolts, the reticle and some text are drawn right on the backdrop, and
// several of them are dark. Every backdrop colour has to be at least this bright (of 255).
const MIN_BRIGHTNESS = 160;

// Set for each theme before it is drawn, at the end of this file
let randomInt, pick;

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

// ---------------------------------------------------------------------- crypt

// A floor of large worn slabs. It repeats over the map, so the rows of slabs fit into it an even number of times
function drawCrypt(p) {
    const [slabWidth, slabHeight] = [40, 25];
    p.rect(0, 0, WIDTH, HEIGHT, '#b3adbd');
    for (let row = 0; row < HEIGHT / slabHeight; row++) {
        for (let column = 0; column < WIDTH / slabWidth; column++) {
            const y = row * slabHeight;
            const x = column * slabWidth + (row % 2) * slabWidth / 2;
            const spot = (dx, dy, w, h, color) => {
                for (let i = 0; i < w; i++) p.rect((x + dx + i) % WIDTH, y + dy, 1, h, color);
            };
            spot(0, 0, slabWidth, slabHeight, pick(['#b3adbd', '#b3adbd', '#aea8b8', '#b9b3c2']));
            spot(0, 0, slabWidth, 1, '#c3bdcc');
            spot(0, 1, 1, slabHeight - 1, '#c3bdcc');
            spot(0, slabHeight - 1, slabWidth, 1, '#a49eae');
            spot(slabWidth - 1, 1, 1, slabHeight - 1, '#a49eae');
            for (let i = 0; i < 9; i++) { // worn places
                spot(randomInt(2, slabWidth - 5), randomInt(2, slabHeight - 3), randomInt(1, 3), 1, pick(['#a9a3b3', '#bfb9c8']));
            }
            if (randomInt(0, 4) === 0) { // a crack that runs down from the upper edge
                let at = randomInt(8, slabWidth - 9);
                for (let dy = 1; dy < randomInt(9, slabHeight - 4); dy++) {
                    at += randomInt(-1, 1);
                    spot(at, dy, 1, 1, '#a49eae');
                }
            }
        }
    }
}

const BACKDROPS = {
    vale: drawVale,
    crypt: drawCrypt,
};

Object.keys(ROOM_THEMES).forEach((theme) => {
    // The same seed for each, so that adding a theme leaves the others as they are
    ({ randomInt, pick } = createRandom(101));
    const p = new Picture(WIDTH, HEIGHT);
    BACKDROPS[theme](p);
    checkBrightness(p, theme);
    p.save(path.join(OUT_DIR, `backdrop-${theme}.png`));
});
drawTiles();
