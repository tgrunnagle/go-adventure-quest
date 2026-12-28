// Draws the actors, weapons and fires of the quest into public/sprites/quest.png. Placeholders until
// the game has its own look. The image is checked in; run `node scripts/generate-quest-art.js` from
// frontend/ after changing this file. FRAMES in public/Sprites.js says where each frame is.
const path = require('path');

const { Picture } = require('./pixel-art');

const FRAME_WIDTH = 16;
const FRAME_HEIGHT = 18;

// Actors are drawn in rows of text, 16 art pixels wide, without their legs, which walk.
// o outline, h hood or skull, H its shade, f face, e eyes, t tunic or ribs, T its shade, a hands
const BODY = {
    Down: [
        '.....oooooo.....', '....ohhhhhho....', '...ohhhhhhhho...', '...ohhffffhho...', '...ohfeffefho...', '...ohffffffho...',
        '...oHHffffHHo...', '....oHHHHHHo....', '...otttttttto...', '..otttttttttto..', '..oattttttttao..', '..oaTttttttTao..',
        '...oTTTTTTTTo...', '...oTTTTTTTTo...',
    ],
    Up: [
        '.....oooooo.....', '....ohhhhhho....', '...ohhhhhhhho...', '...ohhhhhhhho...', '...ohhhhhhhho...', '...ohhhhhhhho...',
        '...oHhhhhhhHo...', '....oHHHHHHo....', '...otttttttto...', '..otttttttttto..', '..oattttttttao..', '..oaTttttttTao..',
        '...oTTTTTTTTo...', '...oTTTTTTTTo...',
    ],
    Side: [
        '.....oooooo.....', '....ohhhhhho....', '...ohhhhhhhho...', '...ohhhhhfffo...', '...ohhhhffefo...', '...oHhhhffffo...',
        '...oHHhhhffo....', '....oHHHHHo.....', '....otttttto....', '....ottttttto...', '....ottaattto...', '....oTtaattTo...',
        '....oTTTTTTo....', '....oTTTTTTo....',
    ],
};
// The legs under it, for both frames of a step
const LEGS = {
    Down: [['....obbo.obbo...', '....obbo.obbo...', '....obbo.oooo...', '....oooo........'], ['...obbo.obbo....', '...obbo.obbo....', '...oooo.obbo....', '........oooo....']],
    Side: [['....obbo.obbo...', '...obbo...obbo..', '...obbo...obbo..', '...oooo...oooo..'], ['.....obbbbo.....', '.....obbbbo.....', '......obbo......', '......oooo......']],
};
LEGS.Up = LEGS.Down;

const HERO = { o: '#2b2233', f: '#f0c39a', e: '#2b2233', a: '#f0c39a', b: '#5a4636' };
// Grey, so that the client can tint them
const HERO_TINT = { h: '#e2e2e2', H: '#b4b4b4', t: '#cfcfcf', T: '#a0a0a0' };
const SKELETON = { o: '#3a3340', h: '#efe9d8', H: '#c8bfa8', f: '#efe9d8', e: '#a3202f', t: '#d9d1bb', T: '#8d8572', a: '#efe9d8', b: '#c8bfa8' };

const SWORD = ['..o...........', 'aao...........', 'aaosssssssssS.', 'aaoSSSSSSSSS..', '..o...........'];
const SWORD_COLORS = { a: '#7a4a2b', o: '#e0b040', s: '#f2f6fa', S: '#a9b6c6' };
const CLUB = ['.......bbbbb..', 'aa...bbbbbbbb.', 'aabbbbbbbbbbbB', 'aa...BBBBBBBB.', '.......BBBBB..'];
const CLUB_COLORS = { a: '#c8bfa8', b: '#efe9d8', B: '#b4aa91' };

const LOGS = ['..............', '..kk......kk..', '..lkkk..kkkl..', '...llkkkkll...', '.gggllkkllggg.', 'ggGgGGllGGgGgg', '.gggggggggggg.'];
const FLAMES = [
    ['......r.......', '......rr......', '.....rro......', '....rroor.....', '....roooor....', '...rrooyorr...', '...rooyyoor...', '...royyyyor...', '....oyywyo....'],
    ['.......r......', '......rr..r...', '...r..ror.....', '...rrroor.....', '....rooorr....', '...rooyoor....', '...rooyyoor...', '...royyyyor...', '....oywyyo....'],
];
const FIRE_COLORS = { k: '#7a5236', l: '#57392a', g: '#aaa598', G: '#827d73', r: '#d8442e', o: '#f08a34', y: '#ffd052', w: '#fff3c2' };

const sheet = new Picture(6 * FRAME_WIDTH, 3 * FRAME_HEIGHT + 16);

function stamp(x, y, rows, colors) {
    rows.forEach((row) => { if (/[^\x20-\x7e]/.test(row)) throw new Error(`not ASCII: ${row}`); });
    sheet.stamp(x, y, rows, colors);
}

['Down', 'Up', 'Side'].forEach((pose, i) => {
    [0, 1].forEach((step) => {
        const rows = [...BODY[pose], ...LEGS[pose][step]];
        [HERO, HERO_TINT, SKELETON].forEach((colors, kind) => {
            stamp((i * 2 + step) * FRAME_WIDTH, kind * FRAME_HEIGHT, rows, colors);
        });
    });
});

const bottom = 3 * FRAME_HEIGHT;
stamp(0, bottom, SWORD, SWORD_COLORS);
stamp(14, bottom, CLUB, CLUB_COLORS);
stamp(32, bottom + 9, LOGS, FIRE_COLORS);
FLAMES.forEach((flame, i) => {
    stamp(46 + i * 14, bottom + 9, LOGS, FIRE_COLORS);
    stamp(46 + i * 14, bottom + 1, flame, FIRE_COLORS);
});
sheet.save(path.join(__dirname, '../public/sprites/quest.png'));
