// The tiles of each room theme, drawn by generate-room-art.js. A tile is 10x10 art
// pixels: L, b and d are the light, base and dark colour of the block's material, and
// 1, 2 and 3 those of what lies on it. Other letters are a theme's own, dots are clear.
//
// A theme seen from above uses the same columns: fills are the top of a rock, tops its front, plants grow
// behind it, and hang is its shadow on the ground.
//
// What stands on blocks must not pass for something in play: nothing sharp,
// which looks deadly, and nothing small and red, like an arrow's feathers.

const BRICK = [
    'LLLLLLLLLd',
    'Lbbbbbbbbd',
    'Lbbbbbbbbd',
    'bbbbbbbbbd',
    'dddddddddd',
    'LLLLdLLLLL',
    'bbbdLbbbbb',
    'bbbdLbbbbb',
    'bbbdbbbbbb',
    'dddddddddd',
];
const CRACKED_BRICK = [
    'LLLLdLLLLd',
    'LbbbdLbbbd',
    'Lbbdbbbbbd',
    'bbbbdbbbbd',
    'dddddddddd',
    'LLLLdLLLLL',
    'bbbdLbbdbb',
    'bbbdLbbbdb',
    'bbbdbbbdbb',
    'dddddddddd',
];
const MOSSY_BRICK = [
    'LLLLLLLLLd',
    'Lbbbbb22bd',
    'Lbbbb2232d',
    'bbbbbb33bd',
    'dddddddddd',
    'L22LdLLLLL',
    '2232Lbbbbb',
    '233dLbbbbb',
    'bbbdbbbbbb',
    'dddddddddd',
];
const ROCK = [
    ['bbbbbbbbbb', 'bbLbbbbbbb', 'bLLbbbbbbb', 'bbbbbbbbbb', 'bbbbbbdbbb', 'bbbbbddbbb', 'bbbbbbbbbb', 'bbbbbbbbLb', 'bdbbbbbbbb', 'bbbbbbbbbb'],
    ['bbbbbbbbbb', 'bbbbbLLbbb', 'bbbbLLbbbb', 'bbbbbbbbbb', 'bdbbbbbbbb', 'bddbbbbbbb', 'bbbbbbbbbb', 'bbbbbbbLbb', 'bbbbbbbbbb', 'bbbdbbbbbb'],
    ['bbbbbbbbbb', 'b2bbbbbbbb', '2112bbbbbb', 'b222bbbbbb', 'bb2bbb2bbb', 'bbbbb212bb', 'bbbbbb2bbb', 'bLbbbbbbbb', 'bbbbbbbbbb', 'bbbbbdbbbb'],
];
const ROCK_FRONT = [
    ['LLLLLLLLLL', 'dddddddddd', 'dsdddddsdd', 'dsddddddds', 'ddddsddddd', 'ddddsddsdd', 'dsdddddsdd', 'dssddddddd', 'ssssssssss', 'ssssssssss'],
    ['LLLLLLLLLL', 'dddddddddd', 'dddsdddddd', 'dddsddddsd', 'dddddddssd', 'dsdddddddd', 'dsddsddddd', 'ddddssddds', 'ssssssssss', 'ssssssssss'],
];
const GRASS = [
    ['1111111111', '2122122212', '2222222222', '3233223233', '.3..33.3..'],
    ['1111111111', '2212221221', '2222222222', '2332232332', '3..3.3..3.'],
];

// fills: inside a block. tops: what covers the top of the first fill on a block's top
// edge. plants: stands on a block, from the bottom of the cell above. hang: hangs from
// a block, from the top of the cell below.
const TILE_ART = {
    meadow: {
        colors: { L: '#bfc4d0', b: '#a9aebb', d: '#868c9c', 1: '#8fdc5a', 2: '#5fb53f', 3: '#3f8a35', p: '#f2789b', y: '#ffd84f', w: '#ffffff' },
        fills: [BRICK, CRACKED_BRICK, MOSSY_BRICK],
        tops: GRASS,
        plants: [
            ['..p.......', '.pyp...w..', '..p...wyw.', '..3....w..', '.232...3..', '..3...23..'],
            ['.....1....', '..1..2..1.', '..2.12.12.', '.12.2212..', '..222222..'],
        ],
        hang: ['2..3..2..3', '3..2..3..2', '...3.....3', '...2.....2', '...3......', '...2......'],
    },
    vale: {
        colors: { L: '#b9b3a4', b: '#958f82', d: '#6f6a62', s: '#524e4b', 1: '#8fbf5a', 2: '#6f9f48', g: '#7fae55', G: '#5f8f42', w: '#fff6d8', y: '#f0c84f', o: '#8fb06a' },
        fills: ROCK,
        tops: ROCK_FRONT,
        plants: [
            ['...G......', '.G.g..G...', '.g.gG.g.G.', 'GgGggGgGgG'],
            ['..w.......', '.wyw..w...', '..w..wyw..', '..G...w...', 'GgGgGgGgGG'],
        ],
        hang: ['oooooooooo', 'oooooooooo', 'o.o.o.o.o.'],
    },
};

module.exports = { TILE_ART };
