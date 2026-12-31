// Draws the pixel art of the rooms into public/sprites/: the ground of each theme,
// and the sheet with the walls of them all. The images are checked in; run
// `node scripts/generate-room-art.js` from frontend/ after changing this file.
const path = require('path');

const { Picture, createRandom } = require('./pixel-art');
const { TILE_ART } = require('./room-tiles');
const { unproject } = require('../public/Camera.js');
const { ROOM_THEMES } = require('../public/RoomThemes.js');
const { FRAMES, TILE_ROW_HEIGHT, TILE_SHEET_WIDTH } = require('../public/Sprites.js');

const OUT_DIR = path.join(__dirname, '../public/sprites');

// The ground is a square of 20x20 cells of 20 game pixels, 2 to an art pixel. It is a diamond in its picture, whose
// neighbours fill the corners. SIDE is the side of the square in art pixels
const SIDE = 200;
const WIDTH = 280;
const HEIGHT = 140;

// Actors, bolts, the reticle and some text are drawn right on the backdrop, and
// several of them are dark. Every backdrop colour has to be at least this bright (of 255).
const MIN_BRIGHTNESS = 160;

// Set for each theme before it is drawn, at the end of this file
let randomInt, pick;

// ---------------------------------------------------------------------- files

function checkBrightness(p, theme) {
    for (let i = 0; i < p.data.length; i += 4) {
        const [r, g, b, alpha] = p.data.subarray(i, i + 4);
        if (alpha && r * 0.299 + g * 0.587 + b * 0.114 < MIN_BRIGHTNESS) {
            throw new Error(`${theme}: rgb(${r}, ${g}, ${b}) is too dark for a backdrop`);
        }
    }
}

// ------------------------------------------------------------------- diamonds

// The rows of a diamond, twice as wide as high, in one of its columns: from the first one to before the second. Each
// pixel is in one diamond only when many of them lie side by side, and below its lower edge the next one begins
function diamondRows(column, width) {
    const fromEdge = Math.floor(Math.min(column, width - 1 - column) / 2);
    return [width / 4 - 1 - fromEdge, width / 4 + fromEdge];
}

// Calls draw(column, row, x, y) for each pixel of a diamond. (x, y) is what it shows of a square of the ground, from 0
// to 1 along each side
function eachPixel(width, draw) {
    for (let column = 0; column < width; column++) {
        const [first, end] = diamondRows(column, width);
        for (let row = first; row < end; row++) {
            // The projection of a square with a side of 1 is 1.4 wide
            const toUnit = 1.4 / width;
            const { x, y } = unproject({ x: (column + 0.5 - width / 2) * toUnit, y: (row + 0.5) * toUnit });
            const inside = (value) => Math.max(0, Math.min(value, 1 - 1e-9));
            draw(column, row, inside(x), inside(y));
        }
    }
}

// ---------------------------------------------------------------------- walls

// The sheet of tiles: a row per theme, with the frames that public/Sprites.js names
function drawTiles() {
    const themes = Object.keys(ROOM_THEMES);
    const p = new Picture(TILE_SHEET_WIDTH, themes.length * TILE_ROW_HEIGHT);
    const [width, height] = [28, 56]; // of a cell and of the walls, in game pixels
    themes.forEach((theme) => {
        const { colors, shades, tops, sides } = TILE_ART[theme];
        // Each frame begins with a clear pixel
        const frameOf = (name) => ({ left: FRAMES[theme + name].x + 1, top: FRAMES[theme + name].y + 1 });
        tops.forEach((rows, i) => {
            const { left, top } = frameOf(`Top${i}`);
            eachPixel(width, (column, row, x, y) => p.set(left + column, top + row, colors[rows[Math.floor(y * 10)][Math.floor(x * 10)]]));
        });
        for (const [side, shade] of Object.entries(shades)) sides.forEach((rows, i) => {
            const { left, top } = frameOf(`${side}${i}`);
            for (let column = 0; column < width / 2; column++) {
                // From where the top ends, which the frame begins with
                const [, end] = diamondRows(column + (side === 'Left' ? 0 : width / 2), width);
                for (let row = 0; row < height; row++) {
                    p.set(left + column, top + end - width / 4 + row, shade[rows[Math.floor(row / 2)][Math.floor(column / 2)]]);
                }
            }
        });
    });
    p.save(path.join(OUT_DIR, 'tiles.png'));
}

// --------------------------------------------------------------------- ground

// The ground repeats over the map, so whatever crosses an edge goes on at the opposite one
const wrap = (value) => (value % SIDE + SIDE) % SIDE;

// Draws a square of the ground, as rows of colours, and returns the pixels of its diamond, as `column,row`
function drawGround(p, ground) {
    const places = new Set();
    eachPixel(WIDTH, (column, row, x, y) => {
        places.add(`${column},${row}`);
        p.set(column, row, ground[Math.floor(y * SIDE)][Math.floor(x * SIDE)]);
    });
    return places;
}

// ----------------------------------------------------------------------- vale

// Patches of grass lie flat on the ground, and what grows or lies there is upright
function drawVale(p) {
    const ground = Array.from({ length: SIDE }, () => new Array(SIDE).fill('#b5d58c'));
    for (let i = 0; i < 30; i++) { // patches of other grass, with ragged edges
        const [x, y, r, color] = [randomInt(0, SIDE), randomInt(0, SIDE), randomInt(9, 26), pick(['#add083', '#bddb96'])];
        for (let j = -r; j <= r; j++) {
            const half = Math.round(Math.sqrt(r * r - j * j)) + randomInt(-2, 2);
            for (let k = -half; k < half; k++) ground[wrap(y + j)][wrap(x + k)] = color;
        }
    }
    const places = drawGround(p, ground);

    // A pixel outside of the diamond is inside of a neighbour, which has the same picture
    const spot = (x, y, w, h, color) => {
        for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) {
            for (const [column, row] of [[i, j], ...[-1, 1].flatMap(a => [-1, 1].map(b => [i + a * WIDTH / 2, j + b * HEIGHT / 2]))]) {
                if (places.has(`${column},${row}`)) p.set(column, row, color);
            }
        }
    };
    for (let i = 0; i < 300; i++) { // blades
        const [x, y] = [randomInt(0, WIDTH - 1), randomInt(0, HEIGHT - 1)];
        spot(x, y, 1, 2, '#9cc274');
        if (i % 3 === 0) spot(x + 2, y + 1, 1, 1, '#9cc274');
    }
    for (let i = 0; i < 24; i++) { // flowers and pebbles
        const [x, y] = [randomInt(0, WIDTH - 1), randomInt(0, HEIGHT - 1)];
        if (i % 3 === 0) {
            spot(x, y, 3, 2, '#c6c2b2');
            spot(x, y + 1, 3, 1, '#aca898');
        } else {
            spot(x, y, 2, 2, pick(['#fff6d8', '#f7e3a0', '#e9d3ea']));
        }
    }
}

// ---------------------------------------------------------------------- crypt

// A floor of large worn slabs, all flat on the ground. The rows fit into it an even number of times, as every second one is
// shifted by half a slab. Lines are 2 wide, or parts of them would fall between the pixels of the diamond
function drawCrypt(p) {
    const [slabWidth, slabHeight] = [40, 25];
    const ground = Array.from({ length: SIDE }, () => new Array(SIDE));
    for (let row = 0; row < SIDE / slabHeight; row++) {
        for (let column = 0; column < SIDE / slabWidth; column++) {
            const [left, top] = [column * slabWidth + (row % 2) * slabWidth / 2, row * slabHeight];
            const spot = (x, y, w, h, color) => {
                for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) ground[wrap(top + j)][wrap(left + i)] = color;
            };
            spot(0, 0, slabWidth, slabHeight, pick(['#b3adbd', '#b3adbd', '#aea8b8', '#b9b3c2']));
            for (let i = 0; i < 9; i++) { // worn places
                spot(randomInt(3, slabWidth - 7), randomInt(3, slabHeight - 5), randomInt(2, 4), 2, pick(['#a9a3b3', '#bfb9c8']));
            }
            if (randomInt(0, 4) === 0) { // a crack that runs from the upper edge
                let at = randomInt(8, slabWidth - 9);
                const end = randomInt(9, slabHeight - 4);
                for (let y = 2; y < end; y++) {
                    at += randomInt(-1, 1);
                    spot(at, y, 2, 1, '#a49eae');
                }
            }
            spot(0, 0, slabWidth, 2, '#c3bdcc');
            spot(0, 0, 2, slabHeight, '#c3bdcc');
            spot(0, slabHeight - 2, slabWidth, 2, '#a49eae');
            spot(slabWidth - 2, 0, 2, slabHeight, '#a49eae');
        }
    }
    drawGround(p, ground);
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
