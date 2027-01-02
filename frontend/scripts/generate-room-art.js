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

// The ground is a square of 20x20 cells of 20 game pixels, of which a pixel here is one. It is a diamond in its picture,
// whose neighbours fill the corners. SIDE is the side of the square
const SIDE = 400;
const WIDTH = 560;
const HEIGHT = 280;

// Everything in play is drawn right on the ground, with much that is lighter than 130 (of 255). So no colour of the
// ground may be brighter than this
const MAX_BRIGHTNESS = 90;

// Set for each theme before it is drawn, at the end of this file
let randomInt, pick;

// ---------------------------------------------------------------------- files

function checkBrightness(p, theme) {
    for (let i = 0; i < p.data.length; i += 4) {
        const [r, g, b, alpha] = p.data.subarray(i, i + 4);
        if (alpha && r * 0.299 + g * 0.587 + b * 0.114 > MAX_BRIGHTNESS) {
            throw new Error(`${theme}: rgb(${r}, ${g}, ${b}) is too bright for a ground`);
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
            eachPixel(width, (column, row, x, y) => p.set(left + column, top + row, colors[rows[Math.floor(y * rows.length)][Math.floor(x * rows.length)]]));
        });
        for (const [side, shade] of Object.entries(shades)) sides.forEach((rows, i) => {
            const { left, top } = frameOf(`${side}${i}`);
            for (let column = 0; column < width / 2; column++) {
                // From where the top ends, which the frame begins with
                const [, end] = diamondRows(column + (side === 'Left' ? 0 : width / 2), width);
                for (let row = 0; row < height; row++) {
                    p.set(left + column, top + end - width / 4 + row, shade[rows[row][column]]);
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

// Returns what draws rectangles on the picture of a ground with those pixels. A pixel outside of the diamond is inside of
// a neighbour, which has the same picture
function upright(p, places) {
    return (x, y, w, h, color) => {
        for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) {
            for (const [column, row] of [[i, j], ...[-1, 1].flatMap(a => [-1, 1].map(b => [i + a * WIDTH / 2, j + b * HEIGHT / 2]))]) {
                if (places.has(`${column},${row}`)) p.set(column, row, color);
            }
        }
    };
}

// ----------------------------------------------------------------------- vale

// A square of the ground, as rows of colours, and what draws rectangles on it that go on at the opposite edge
function flatGround(color) {
    const ground = Array.from({ length: SIDE }, () => new Array(SIDE).fill(color));
    const rect = (x, y, w, h, c) => {
        for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) ground[wrap(j)][wrap(i)] = c;
    };
    return { ground, rect };
}

// A round patch with ragged edges: calls draw(x, y, width) for each of its rows
function eachPatchRow(x, y, r, draw) {
    for (let j = -r; j <= r; j++) {
        const half = Math.round(Math.sqrt(r * r - j * j)) + randomInt(-3, 3);
        if (half > 0) draw(x - half, y + j, 2 * half);
    }
}

// A random place on the square of the ground, and one in the picture
const groundPlace = () => randomInt(0, SIDE - 1);
const anywhere = () => [randomInt(0, WIDTH - 1), randomInt(0, HEIGHT - 1)];

// Other grass
function drawGrass(rect) {
    for (let i = 0; i < 46; i++) {
        const color = pick(['#363c3c', '#3f4543', '#434842']);
        eachPatchRow(groundPlace(), groundPlace(), randomInt(14, 46), (x, y, w) => rect(x, y, w, 1, color));
    }
}

// Earth, with pools in which the moon shows
function drawEarth(rect) {
    for (let i = 0; i < 9; i++) {
        const [x, y, r] = [groundPlace(), groundPlace(), randomInt(12, 30)];
        eachPatchRow(x, y, r, (...row) => rect(...row, 1, '#37322f'));
        eachPatchRow(x, y, Math.round(r * 0.7), (...row) => rect(...row, 1, '#2f2b2a'));
        if (i % 3 === 0) {
            eachPatchRow(x, y, Math.round(r * 0.45), (...row) => rect(...row, 1, '#2b333d'));
            rect(x - 5, y - 2, 9, 1, '#4c5867');
            rect(x - 1, y + 2, 6, 1, '#3d4856');
        }
    }
}

// Worn cobbles, some of them gone
function drawCobbles(rect) {
    for (let i = 0; i < 7; i++) {
        const [x, y, columns, rows] = [groundPlace(), groundPlace(), randomInt(3, 7), randomInt(3, 6)];
        for (let row = 0; row < rows; row++) for (let column = 0; column < columns; column++) {
            const isAtEdge = [0, rows - 1].includes(row) || [0, columns - 1].includes(column);
            if (randomInt(0, isAtEdge ? 1 : 6) === 0) continue;
            const [left, top, w, h] = [x + column * 13 + (row % 2) * 6, y + row * 10, randomInt(9, 11), randomInt(7, 8)];
            rect(left - 1, top - 1, w + 2, h + 2, '#2a2e33');
            rect(left, top, w, h, pick(['#454c57', '#4b525d', '#404751']));
            rect(left + 1, top, w - 2, 1, '#4f5864');
            rect(left, top + 1, 1, h - 2, '#4f5864');
        }
    }
}

// Dead grass, in tufts
function drawTufts(spot) {
    for (let i = 0; i < 520; i++) {
        const [x, y] = anywhere();
        const color = pick(['#4d5450', '#565b52', '#2e3434']);
        spot(x, y, 1, 3, color);
        spot(x + 2, y + 1, 1, 2, color);
        if (i % 3 === 0) spot(x - 2, y + 1, 1, 2, color);
    }
}

// Bare roots, which come out of the ground and go back into it
function drawRoots(spot) {
    for (let i = 0; i < 12; i++) {
        let [x, y] = anywhere();
        const [length, way] = [randomInt(12, 30), pick([-1, 1])];
        for (let j = 0; j < length; j++) {
            x += way;
            if (j % 2) y += randomInt(-1, 1);
            spot(x, y, 2, 1, '#544a43');
            spot(x, y + 1, 2, 1, '#26211f');
            if (j % 9 === 5) for (let k = 1; k < 5; k++) spot(x - way * k, y - k, 1, 1, '#4b423c');
        }
    }
}

// Broken stone
function drawStones(spot) {
    for (let i = 0; i < 22; i++) {
        const [x, y] = anywhere();
        const w = randomInt(3, 6);
        spot(x, y, w, 3, '#434a55');
        spot(x, y, w - 1, 1, '#4f5864');
        spot(x, y + 3, w, 1, '#24282d');
    }
}

// Ash-grey grass with wet earth, and here and there what is left of a road. All of that lies flat on the ground, and what
// grows or lies there is upright. The parts share one series of random numbers, so their order changes the picture
function drawVale(p) {
    const { ground, rect } = flatGround('#3a403f');
    drawGrass(rect);
    drawEarth(rect);
    drawCobbles(rect);
    const spot = upright(p, drawGround(p, ground));
    drawTufts(spot);
    drawRoots(spot);
    drawStones(spot);
}

// ---------------------------------------------------------------------- crypt

// A floor of large worn slabs, all flat on the ground. The rows fit into it an even number of times, as every second one is
// shifted by half a slab. Lines are 2 wide, or parts of them would fall between the pixels of the diamond
function drawCrypt(p) {
    const [slabWidth, slabHeight] = [80, 50];
    const { ground, rect } = flatGround('#3a3844');
    for (let row = 0; row < SIDE / slabHeight; row++) {
        for (let column = 0; column < SIDE / slabWidth; column++) {
            const [left, top] = [column * slabWidth + (row % 2) * slabWidth / 2, row * slabHeight];
            const spot = (x, y, ...rest) => rect(left + x, top + y, ...rest);
            spot(0, 0, slabWidth, slabHeight, pick(['#3a3844', '#3a3844', '#363440', '#3f3d4a']));
            for (let i = 0; i < 22; i++) { // worn places
                spot(randomInt(4, slabWidth - 14), randomInt(4, slabHeight - 8), randomInt(3, 9), 2, pick(['#34323d', '#454352']));
            }
            if (randomInt(0, 3) === 0) { // a crack that runs from the upper edge
                let at = randomInt(14, slabWidth - 16);
                const end = randomInt(18, slabHeight - 8);
                for (let y = 2; y < end; y++) {
                    at += randomInt(-1, 1);
                    spot(at, y, 2, 1, '#22202a');
                }
            }
            spot(0, 0, slabWidth, 2, '#504e5f');
            spot(0, 0, 2, slabHeight, '#504e5f');
            spot(0, slabHeight - 2, slabWidth, 2, '#24222c');
            spot(slabWidth - 2, 0, 2, slabHeight, '#24222c');
        }
    }
    drawGround(p, ground);
}

// --------------------------------------------------------------------- parish

// Water that has come over the grass, in wide shallow pools with a rim of mud, in which the moon shows as short strokes
function drawFlood(rect) {
    const pools = Array.from({ length: 13 }, () => [groundPlace(), groundPlace(), randomInt(20, 52)]);
    for (const [x, y, r] of pools) eachPatchRow(x, y, r + 5, (...row) => rect(...row, 1, '#3b3a32'));
    for (const [x, y, r] of pools) eachPatchRow(x, y, r, (...row) => rect(...row, 1, '#22363c'));
    for (const [x, y, r] of pools) {
        eachPatchRow(x, y, Math.round(r * 0.7), (...row) => rect(...row, 1, '#1d2f37'));
        for (let i = 0; i < r / 4; i++) {
            const [dx, dy] = [randomInt(-r, r) * 0.6, randomInt(-r, r) * 0.6].map(Math.round);
            rect(x + dx, y + dy, randomInt(6, 14), 2, pick(['#375259', '#304b55', '#3d5a5f']));
        }
    }
}

// Paving of the squares, sunk and green, of which the water has taken most
function drawSunkenPaving(rect) {
    for (let i = 0; i < 6; i++) {
        const [x, y, columns, rows] = [groundPlace(), groundPlace(), randomInt(3, 5), randomInt(2, 4)];
        for (let row = 0; row < rows; row++) for (let column = 0; column < columns; column++) {
            if (randomInt(0, 3) === 0) continue;
            const [left, top, w, h] = [x + column * 20 + (row % 2) * 9, y + row * 16, randomInt(15, 17), randomInt(12, 13)];
            rect(left - 2, top - 2, w + 4, h + 4, '#263029');
            rect(left, top, w, h, pick(['#47544b', '#4c5a50', '#414e48']));
            rect(left, top, w, 2, '#525f55');
        }
    }
}

// Reeds in clumps, and planks that have floated off
function drawReeds(spot) {
    for (let i = 0; i < 190; i++) {
        const [x, y] = anywhere();
        for (let j = 0; j < 4; j++) {
            const height = randomInt(3, 7);
            spot(x + j * 2, y - height, 1, height, pick(['#4f5d45', '#48563f', '#2c3a30']));
        }
    }
    for (let i = 0; i < 9; i++) {
        const [x, y, length] = [...anywhere(), randomInt(10, 20)];
        for (let j = 0; j < length; j++) {
            spot(x + j, y + Math.floor(j / 2), 1, 2, '#5b5142');
            spot(x + j, y + Math.floor(j / 2) + 2, 1, 1, '#25231e');
        }
    }
}

// Grey-green grass that stands in water. That is only drawn: who walks through it is as fast as elsewhere
function drawParish(p) {
    const { ground, rect } = flatGround('#35423c');
    for (let i = 0; i < 46; i++) {
        const color = pick(['#303c37', '#3a4840', '#404e42']);
        eachPatchRow(groundPlace(), groundPlace(), randomInt(14, 46), (x, y, w) => rect(x, y, w, 1, color));
    }
    drawSunkenPaving(rect);
    drawFlood(rect);
    drawReeds(upright(p, drawGround(p, ground)));
}

const BACKDROPS = {
    vale: drawVale,
    crypt: drawCrypt,
    parish: drawParish,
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
