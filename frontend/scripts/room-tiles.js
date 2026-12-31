// The surfaces of the walls of each room theme, seen straight on. generate-room-art.js slants them. A character is 2x2
// game pixels: L, b, d and s are the colours of the rock from light to dark, and 1 and 2 those of what lies on it. n is the dark of a niche.

const ROCK = [
    ['bbbbbbbbbb', 'bbLbbbbbbb', 'bLLbbbbbbb', 'bbbbbbbbbb', 'bbbbbbdbbb', 'bbbbbddbbb', 'bbbbbbbbbb', 'bbbbbbbbLb', 'bdbbbbbbbb', 'bbbbbbbbbb'],
    ['bbbbbbbbbb', 'bbbbbLLbbb', 'bbbbLLbbbb', 'bbbbbbbbbb', 'bdbbbbbbbb', 'bddbbbbbbb', 'bbbbbbbbbb', 'bbbbbbbLbb', 'bbbbbbbbbb', 'bbbdbbbbbb'],
    ['bbbbbbbbbb', 'b2bbbbbbbb', '2112bbbbbb', 'b222bbbbbb', 'bb2bbb2bbb', 'bbbbb212bb', 'bbbbbb2bbb', 'bLbbbbbbbb', 'bbbbbbbbbb', 'bbbbbdbbbb'],
];
// The layers of stones in a side of a wall, with a light edge at the top and grass at the foot
const STONES = [
    ['bbbbbbb', 'dddsddd', 'dddsddd', 'ddddddd', 'sssssss', 'sdddddd', 'sdddbdd', 'sdddddd', 'sssssss', 'dddddsd', 'dbdddsd', 'dddddsd', 'sssssss', 'ddsdddd',
        'ddsdddd', 'ddsddbd', 'sssssss', 'ddddddd', 'ddddsdd', 'ddddsdd', 'sssssss', 'dsddddd', 'dsddddd', 'dsddddd', 'sssssss', 'dddddsd', 's1ddds2', '1122121'],
    ['bbbbbbb', 'ddddddd', 'dddddds', 'dddddds', 'sssssss', 'ddsdddd', 'ddsdddd', 'ddsdddd', 'sssssss', 'ddddddd', 'sddddbd', 'sdddddd', 'sssssss', 'dddddds',
        'dbdddds', 'dddddds', 'sssssss', 'dddsddd', 'dddsddd', 'dddsdbd', 'sssssss', 'ddddddd', 'ddddsdd', 'ddddsdd', 'sssssss', 'sdddddd', 'sdd1dd1', '2112112'],
];
// Dressed stone: the tops of large blocks, and courses of them with joints, some with a dark niche
const MASONRY = [
    ['LLLLLLLLLd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'dddddddddd'],
    ['LLLLLLLLLd', 'Lbbbbbbbbd', 'Lbbdbbbbbd', 'Lbbddbbbbd', 'Lbbbdbbbbd', 'Lbbbddbbbd', 'Lbbbbdbbbd', 'Lbbbbbbbbd', 'Lbbbbbbbbd', 'dddddddddd'],
    ['LLLLLLLLLd', 'Lbbbbbbbbd', 'LbbbLLbbbd', 'LbbLddLbbd', 'LbbLddLbbd', 'LbbbLLbbbd', 'LbbbLLbbbd', 'LbbbLLbbbd', 'Lbbbbbbbbd', 'dddddddddd'],
];
const COURSES = [
    ['bbbbbbb', 'bbbbbsb', 'dddddsd', 'dddddsd', 'dddddsd', 'dddddsd', 'dddddsd', 'sssssss', 'bsbbbbb', 'dsddddd', 'dsddddd', 'dsddddd', 'dsddddd', 'dsddddd',
        'sssssss', 'bbbbbsb', 'dddddsd', 'dddddsd', 'dddddsd', 'dddddsd', 'dddddsd', 'sssssss', 'bsbbbbb', 'dsddddd', 'dsddddd', 'dsddddd', 'dsddddd', 'dsddddd'],
    ['bbbbbbb', 'bbbbbsb', 'dddddsd', 'dddddsd', 'dddddsd', 'dddddsd', 'dddddsd', 'sssssss', 'ddsssdd', 'dsnnnsd', 'dsnnnsd', 'dsnnnsd', 'dsnnnsd', 'dsnnnsd',
        'dsnnnsd', 'dsnnnsd', 'dsnnnsd', 'dbbbbbd', 'dddddsd', 'dddddsd', 'dddddsd', 'sssssss', 'bsbbbbb', 'dsddddd', 'dsddddd', 'dsddddd', 'dsddddd', 'dsddddd'],
];
// tops: the top of a cell of a wall, 10x10. sides: those that face the viewer, 7x28. shades: the colours of the
// sides, of which the right one is turned away from the light
const TILE_ART = {
    vale: {
        colors: { L: '#b9b3a4', b: '#958f82', d: '#6f6a62', s: '#524e4b', 1: '#8fbf5a', 2: '#6f9f48' },
        shades: {
            Left: { b: '#b9b3a4', d: '#7d776d', s: '#5f5a55', 1: '#8fbf5a', 2: '#6f9f48' },
            Right: { b: '#958f82', d: '#5f5a55', s: '#474340', 1: '#6f9f48', 2: '#5f8f42' },
        },
        tops: ROCK,
        sides: STONES,
    },
    crypt: {
        colors: { L: '#8d86a0', b: '#6f6884', d: '#565069' },
        shades: {
            Left: { b: '#8d86a0', d: '#6f6884', s: '#4b465d', n: '#2c283a' },
            Right: { b: '#6f6884', d: '#4b465d', s: '#363146', n: '#221f2d' },
        },
        tops: MASONRY,
        sides: COURSES,
    },
};

module.exports = { TILE_ART };
