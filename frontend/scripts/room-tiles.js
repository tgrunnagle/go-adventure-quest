// The tiles of each room theme, drawn by generate-room-art.js. A tile is 10x10 art
// pixels: L, b and d are the light, base and dark colour of the block's material, and
// 1, 2 and 3 those of what lies on it. Other letters are a theme's own, dots are clear.
//
// What grows beside blocks must not pass for something in play: nothing sharp,
// which looks deadly, and nothing small and red, like the fletching of a bolt.

const ROCK = [
    ['bbbbbbbbbb', 'bbLbbbbbbb', 'bLLbbbbbbb', 'bbbbbbbbbb', 'bbbbbbdbbb', 'bbbbbddbbb', 'bbbbbbbbbb', 'bbbbbbbbLb', 'bdbbbbbbbb', 'bbbbbbbbbb'],
    ['bbbbbbbbbb', 'bbbbbLLbbb', 'bbbbLLbbbb', 'bbbbbbbbbb', 'bdbbbbbbbb', 'bddbbbbbbb', 'bbbbbbbbbb', 'bbbbbbbLbb', 'bbbbbbbbbb', 'bbbdbbbbbb'],
    ['bbbbbbbbbb', 'b2bbbbbbbb', '2112bbbbbb', 'b222bbbbbb', 'bb2bbb2bbb', 'bbbbb212bb', 'bbbbbb2bbb', 'bLbbbbbbbb', 'bbbbbbbbbb', 'bbbbbdbbbb'],
];
const ROCK_FRONT = [
    ['LLLLLLLLLL', 'dddddddddd', 'dsdddddsdd', 'dsddddddds', 'ddddsddddd', 'ddddsddsdd', 'dsdddddsdd', 'dssddddddd', 'ssssssssss', 'ssssssssss'],
    ['LLLLLLLLLL', 'dddddddddd', 'dddsdddddd', 'dddsddddsd', 'dddddddssd', 'dsdddddddd', 'dsddsddddd', 'ddddssddds', 'ssssssssss', 'ssssssssss'],
];
// Dressed stone: the tops of large blocks, and their front with joints and a niche
const MASONRY = [
    ['LLLLLLLLLd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'dddddddddd'],
    ['LLLLLLLLLd', 'Lbbbbbbbbd', 'Lbbdbbbbbd', 'Lbbddbbbbd', 'Lbbbdbbbbd', 'Lbbbddbbbd', 'Lbbbbdbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'dddddddddd'],
    ['LLLLLLLLLd', 'Lbbbbbbbbd', 'LbbbLLbbbd', 'LbbLddLbbd', 'LbbLddLbbd', 'LbbbLLbbbd', 'LbbbLLbbbd', 'LbbbLLbbbd', 'Lbbbbbbbbd', 'dddddddddd'],
];
const MASONRY_FRONT = [
    ['LLLLLLLLLL', 'dddddddddd', 'ddddsddddd', 'ddddsddddd', 'ddddsddddd', 'ssssssssss', 'dsdddddddd', 'dsdddddddd', 'ssssssssss', 'ssssssssss'],
    ['LLLLLLLLLL', 'dddddddddd', 'dddssssddd', 'ddsnnnnsdd', 'ddsnnnnsdd', 'ddsnnnnsdd', 'ddsnnnnsdd', 'dddddddddd', 'ssssssssss', 'ssssssssss'],
];
// fills: the top of a block. tops: the front of a block, over the first fill, where the ground below it
// is free. plants: grow behind a block, from the bottom of the cell above. hang: the shadow of a block on
// the ground, from the top of the cell below.
const TILE_ART = {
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
    crypt: {
        colors: { L: '#8d86a0', b: '#6f6884', d: '#565069', s: '#403b52', n: '#2c283a', 1: '#8d86a0', g: '#7d93a0', w: '#f0ead8', f: '#ffd98a', c: '#d8d0bc', o: '#8f899b' },
        fills: MASONRY,
        tops: MASONRY_FRONT,
        plants: [ // candles, and a cobweb
            ['..f....f..', '..f....f..', '..w....w..', '..w..f.w..', '.ccc.w.cc.'],
            ['g........g', '.g.gggg.g.', 'g.g....g.g', '.g......g.'],
        ],
        hang: ['oooooooooo', 'oooooooooo', '.o.o.o.o.o'],
    },
};

module.exports = { TILE_ART };
