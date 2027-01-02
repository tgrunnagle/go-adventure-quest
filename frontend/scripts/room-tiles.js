// The surfaces of the walls of each room theme, seen straight on. generate-room-art.js slants them. A character is a
// game pixel: L, b, d and s are the colours of the rock from light to dark, and 1 and 2 those of what lies on it. n is the
// dark of a niche. What grows here must not pass for something in play, so all of it is dull and still
const { createRandom } = require('./pixel-art');

const TOP = 20; // the side of the top of a cell of a wall
const [SIDE_WIDTH, SIDE_HEIGHT] = [14, 56]; // of a side that faces the viewer

// A surface of one character, and what draws on it: rectangles, of which what is past an edge is left out
function surface(width, height, fill) {
    const rows = Array.from({ length: height }, () => new Array(width).fill(fill));
    const rect = (x, y, w, h, c) => {
        for (let j = Math.max(0, y); j < Math.min(height, y + h); j++) for (let i = Math.max(0, x); i < Math.min(width, x + w); i++) rows[j][i] = c;
    };
    return { rect, done: () => rows.map(row => row.join('')) };
}

// A crack that wanders down from a place
function crack({ randomInt }, rect, x, y, length, c) {
    for (let i = 0; i < length; i++) {
        rect(x, y + i, 1, 1, c);
        if (randomInt(0, 2) === 0) x += randomInt(0, 1) ? 1 : -1;
    }
}

// Weathered rock: chips that catch the moon, pits and cracks, and dead moss on some. Without an edge, as each cell has
// others beside it
const rockTop = (seed, { cracks = 0, moss = 0 } = {}) => {
    const random = createRandom(seed);
    const { randomInt } = random;
    const { rect, done } = surface(TOP, TOP, 'b');
    for (let i = 0; i < 7; i++) {
        const [x, y, w] = [randomInt(1, TOP - 5), randomInt(1, TOP - 4), randomInt(2, 4)];
        rect(x, y, w, 1, 'L');
        rect(x + 1, y + 1, w, 1, 'd');
    }
    for (let i = 0; i < 5; i++) rect(randomInt(1, TOP - 3), randomInt(1, TOP - 3), 2, 1, 'd');
    for (let i = 0; i < cracks; i++) crack(random, rect, randomInt(4, TOP - 5), randomInt(1, 6), randomInt(8, 12), 's');
    for (let i = 0; i < moss; i++) {
        const [x, y] = [randomInt(2, TOP - 7), randomInt(2, TOP - 6)];
        rect(x, y + 1, 5, 3, '2');
        rect(x + 1, y, 3, 1, '2');
        rect(x + 1, y + 1, 2, 1, '1');
        rect(x + 3, y + 3, 1, 1, '1');
    }
    return done();
};

// Layers of broken stones, which go on in the cells beside it, with a light edge at the top and dead grass at the foot
const rockSide = (seed) => {
    const random = createRandom(seed);
    const { randomInt } = random;
    const { rect, done } = surface(SIDE_WIDTH, SIDE_HEIGHT, 'd');
    const LAYER = 8;
    for (let top = 0; top < SIDE_HEIGHT; top += LAYER) {
        const joint = randomInt(2, SIDE_WIDTH - 3);
        rect(0, top, SIDE_WIDTH, 1, 'b');
        rect(joint, top, 1, LAYER, 's');
        rect(joint + 1, top + 1, 1, LAYER - 3, 'b');
        rect(0, top + LAYER - 1, SIDE_WIDTH, 1, 's');
        rect(randomInt(0, SIDE_WIDTH - 4), top + LAYER - 2, randomInt(2, 5), 1, 's');
        for (let i = 0; i < 2; i++) rect(randomInt(0, SIDE_WIDTH - 3), top + randomInt(2, 5), 2, 1, i ? 's' : 'b');
    }
    crack(random, rect, randomInt(3, 10), randomInt(6, 20), 14, 's');
    rect(0, 0, SIDE_WIDTH, 1, 'L');
    for (let x = 0; x < SIDE_WIDTH; x++) {
        const height = randomInt(1, 4);
        rect(x, SIDE_HEIGHT - height, 1, height, randomInt(0, 2) ? '2' : '1');
    }
    return done();
};

// Dressed stone: the top of a large block, plain, cracked or with a cross that is cut into it
const blockTop = (seed, draw = () => {}) => {
    const random = createRandom(seed);
    const { rect, done } = surface(TOP, TOP, 'b');
    for (let i = 0; i < 8; i++) rect(random.randomInt(2, TOP - 5), random.randomInt(2, TOP - 3), 2, 1, i % 3 ? 'd' : 'L');
    draw(rect, random);
    rect(0, TOP - 1, TOP, 1, 'd');
    rect(TOP - 1, 0, 1, TOP, 'd');
    rect(0, 0, TOP - 1, 1, 'L');
    rect(0, 0, 1, TOP - 1, 'L');
    return done();
};
const drawCross = (rect) => [['L', 1], ['s', 0]].forEach(([c, off]) => {
    rect(9 + off, 4 + off, 2, 12, c);
    rect(6 + off, 7 + off, 8, 2, c);
});

// Courses of blocks with joints, one with a dark pointed niche
const courses = (seed, hasNiche = false) => {
    const { randomInt } = createRandom(seed);
    const { rect, done } = surface(SIDE_WIDTH, SIDE_HEIGHT, 'd');
    const COURSE = 14;
    for (let i = 0; i < SIDE_HEIGHT / COURSE; i++) {
        const top = i * COURSE;
        rect(0, top, SIDE_WIDTH, 1, 'b');
        rect(0, top + COURSE - 1, SIDE_WIDTH, 1, 's');
        rect(i % 2 ? 3 : 10, top, 1, COURSE, 's');
        rect(i % 2 ? 4 : 11, top + 1, 1, COURSE - 3, 'b');
        for (let j = 0; j < 4; j++) rect(randomInt(0, SIDE_WIDTH - 3), top + randomInt(3, COURSE - 4), 2, 1, j % 2 ? 's' : 'b');
    }
    if (hasNiche) {
        [1, 2, 3, 3, 4].forEach((half, i) => {
            rect(7 - half - 1, 15 + i, 2 * half + 2, 1, 's');
            rect(7 - half, 16 + i, 2 * half, 1, 'n');
        });
        rect(2, 20, 10, 15, 's');
        rect(3, 20, 8, 15, 'n');
        rect(1, 35, 12, 1, 'b');
        rect(1, 36, 12, 1, 's');
    }
    rect(0, 0, SIDE_WIDTH, 1, 'L');
    return done();
};

// Shingles of a roof in rows, some of them gone, with moss where the rain stays
const shingles = (seed, moss = 0) => {
    const { randomInt } = createRandom(seed);
    const { rect, done } = surface(TOP, TOP, 'b');
    const [ROW, WIDTH] = [5, 5];
    for (let row = 0; row < TOP / ROW; row++) {
        for (let column = 0; column <= TOP / WIDTH; column++) {
            const [x, y] = [column * WIDTH - (row % 2 ? 2 : 0), row * ROW];
            const isGone = randomInt(0, 9) === 0;
            rect(x, y, WIDTH, ROW, isGone ? 's' : randomInt(0, 2) ? 'b' : 'd');
            if (!isGone) rect(x, y, WIDTH - 1, 1, 'L');
            rect(x + WIDTH - 1, y, 1, ROW, 's');
        }
        rect(0, row * ROW + ROW - 1, TOP, 1, 's');
    }
    for (let i = 0; i < moss; i++) {
        const [x, y] = [randomInt(1, TOP - 7), randomInt(1, TOP - 5)];
        rect(x, y + 1, 6, 3, '2');
        rect(x + 1, y, 4, 2, '1');
    }
    return done();
};

// The wall of a house: beams with plaster between them, with a dark window or without one, and green up to where the
// water has stood
const houseSide = (seed, hasWindow = false) => {
    const { randomInt } = createRandom(seed);
    const { rect, done } = surface(SIDE_WIDTH, SIDE_HEIGHT, 'b');
    for (let i = 0; i < 16; i++) rect(randomInt(1, SIDE_WIDTH - 4), randomInt(3, SIDE_HEIGHT - 6), randomInt(2, 4), 1, i % 2 ? 'd' : 'L');
    for (const top of [0, 26]) {
        rect(0, top, SIDE_WIDTH, 4, 'd');
        rect(0, top + 3, SIDE_WIDTH, 1, 's');
    }
    rect(0, 0, 2, SIDE_HEIGHT, 'd');
    rect(2, 4, 1, SIDE_HEIGHT - 4, 's');
    if (hasWindow) {
        rect(5, 8, 7, 13, 's');
        rect(6, 9, 5, 11, 'n');
        rect(8, 9, 1, 11, 's');
        rect(5, 21, 7, 1, 'L');
    }
    const waterline = SIDE_HEIGHT - 17;
    for (let x = 0; x < SIDE_WIDTH; x++) {
        const top = waterline + randomInt(-2, 2);
        rect(x, top, 1, SIDE_HEIGHT - top, x < 3 ? 's' : 'd');
        rect(x, top, 1, 1, '1');
        if (randomInt(0, 1)) rect(x, top + randomInt(3, 9), 1, randomInt(3, 7), '2');
    }
    rect(0, 0, SIDE_WIDTH, 1, 'L');
    return done();
};

// tops: the top of a cell of a wall. sides: those that face the viewer. shades: the colours of the sides, of which the
// right one is turned away from the moon
const TILE_ART = {
    vale: {
        colors: { L: '#8894a6', b: '#5c6675', d: '#4a5361', s: '#2d343f', 1: '#6d6a58', 2: '#4d4e45' },
        shades: {
            Left: { L: '#a5b2c6', b: '#697587', d: '#4b5564', s: '#2a303b', 1: '#6d6a58', 2: '#4d4e45' },
            Right: { L: '#6c7788', b: '#454f5d', d: '#313945', s: '#1c2129', 1: '#4d4b40', 2: '#383a35' },
        },
        tops: [rockTop(11), rockTop(23, { cracks: 1 }), rockTop(37, { moss: 2 })],
        sides: [rockSide(41), rockSide(53)],
    },
    crypt: {
        colors: { L: '#807c93', b: '#565267', d: '#444054', s: '#2a2736' },
        shades: {
            Left: { L: '#a09bb5', b: '#676279', d: '#4b475c', s: '#2c2939', n: '#0d0c13' },
            Right: { L: '#69647b', b: '#454155', d: '#322f40', s: '#1d1b27', n: '#09080d' },
        },
        tops: [
            blockTop(61),
            blockTop(67, (rect, random) => crack(random, rect, 9, 2, 15, 's')),
            blockTop(71, drawCross),
        ],
        sides: [courses(73), courses(79, true)],
    },
    parish: {
        colors: { L: '#87968f', b: '#5b6a66', d: '#4a5855', s: '#2c3836', 1: '#74804f', 2: '#505c3c' },
        shades: {
            Left: { L: '#b3bcae', b: '#7f8a80', d: '#55615a', s: '#2b3633', n: '#0e1514', 1: '#74804f', 2: '#48563a' },
            Right: { L: '#727f77', b: '#525e58', d: '#37433f', s: '#1d2725', n: '#090e0e', 1: '#505a38', 2: '#343f2c' },
        },
        tops: [shingles(83), shingles(89, 1), shingles(97, 3)],
        sides: [houseSide(101), houseSide(103, true)],
    },
};

module.exports = { TILE_ART };
