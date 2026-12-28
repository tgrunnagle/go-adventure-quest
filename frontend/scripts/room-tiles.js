// The tiles of each room theme, drawn by generate-room-art.js. A tile is 10x10 art
// pixels: L, b and d are the light, base and dark colour of the block's material, and
// 1, 2 and 3 those of what lies on it. Other letters are a theme's own, dots are clear.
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
};

module.exports = { TILE_ART };
