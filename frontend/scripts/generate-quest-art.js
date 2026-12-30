// Draws the actors, weapons, bolts and fires of the quest, the guard, stars and the reticle, into public/sprites/quest.png. Placeholders until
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

// A hero that has curled up for a roll to the right
const ROLL = [
    '....oooooo....', '..oohhhhhhoo..', '.ohhhhhhhhhho.', '.ohhhhhfffHho.', 'ohhhhhffffefho', 'ohhhhhfffffffo', 'oHhhtttaafffo.',
    'oHHttttaaaabbo', 'oTttttttaabbbo', 'oTTttttttobbbo', '.oTTttttobbbo.', '.oTTTTTobbbbo.', '..ooTTTobbbo..', '....oooooo....',
];

const HERO = { o: '#2b2233', f: '#f0c39a', e: '#2b2233', a: '#f0c39a', b: '#5a4636' };
// Grey, so that the client can tint them
const HERO_TINT = { h: '#e2e2e2', H: '#b4b4b4', t: '#cfcfcf', T: '#a0a0a0' };
const SKELETON = { o: '#3a3340', h: '#efe9d8', H: '#c8bfa8', f: '#efe9d8', e: '#a3202f', t: '#d9d1bb', T: '#8d8572', a: '#efe9d8', b: '#c8bfa8' };

// A skeleton in a hood, with eyes that glow
const ARCHER = { o: '#26303a', h: '#3f6b5c', H: '#2c4d44', f: '#d9d1bb', e: '#f0a030', t: '#4f7a68', T: '#35574b', a: '#d9d1bb', b: '#a89f88' };

// Somebody in a dark hood with a red scarf
const MARAUDER = { o: '#241c22', h: '#3b3038', H: '#a8322f', f: '#d9a27c', e: '#fff3c2', t: '#6b4632', T: '#4c3024', a: '#d9a27c', b: '#33272c' };

// Somebody in a violet hood
const HUNTER = { o: '#1f1a33', h: '#6b4fa0', H: '#4a3575', f: '#e8b48c', e: '#7ff0ff', t: '#8c7a4a', T: '#665733', a: '#e8b48c', b: '#3b3324' };

// Somebody in a steel helmet and a blue coat
const SHIELDBEARER = { o: '#1d2433', h: '#9fb0c4', H: '#6f8199', f: '#3a4558', e: '#ffd052', t: '#3f5f9e', T: '#2c4475', a: '#c8d2de', b: '#3b3f4d' };

const SWORD = ['..o...........', 'aao...........', 'aaosssssssssS.', 'aaoSSSSSSSSS..', '..o...........'];
const SWORD_COLORS = { a: '#7a4a2b', o: '#e0b040', s: '#f2f6fa', S: '#a9b6c6' };
const LONGSWORD = ['...o..............', '...o..............', 'aaaosssssssssssssS', '...oSSSSSSSSSSSSS.', '...o..............'];
const LONGSWORD_COLORS = { a: '#2f3f6b', o: '#a9b6c6', s: '#dff1ff', S: '#7f9cc0' };
const CLUB = ['.......bbbbb..', 'aa...bbbbbbbb.', 'aabbbbbbbbbbbB', 'aa...BBBBBBBB.', '.......BBBBB..'];
const CLUB_COLORS = { a: '#c8bfa8', b: '#efe9d8', B: '#b4aa91' };
const MAUL = ['..........ooooo.', '.........osssSSo', 'aa.......osssSSo', 'aaaaaaaaaosssSSo', 'aa.......osssSSo', '.........osssSSo', '..........ooooo.'];
const MAUL_COLORS = { a: '#6b4a34', o: '#2b2233', s: '#8f8a96', S: '#625d6b' };
const AXE = ['........ooo....', '.......ossSo...', '......osssSSo..', 'aa....ossssSSo.', 'aaaaaaaasssSSSo', 'aa....ossssSSo.', '......osssSSo..', '.......ossSo...', '........ooo....'];
const AXE_COLORS = { a: '#7a4a2b', o: '#241c22', s: '#c9ced6', S: '#8b93a1' };
const MACE = ['.........osso.', '........osssSo', 'aaaaaaaassssSS', '........osssSo', '.........oSSo.'];
const MACE_COLORS = { a: '#6b4a34', o: '#1d2433', s: '#c3ccd8', S: '#8492a6' };
// The shield of the shieldbearer: held up in front of it, seen from above, and let down at its side
const SHIELD = [
    '.oo...', '.obo..', '.obbo.', '.obyo.', 'aobbbo', 'aobbbo', 'aobyyo', 'aobyyo',
    'aobyyo', 'aobyyo', 'aobbbo', 'aobbbo', '.obyo.', '.obbo.', '.obo..', '.oo...',
];
const SHIELD_DOWN = ['oooooo', 'oBBBBo', 'oByyBo', 'oByyBo', 'oBBBBo', 'oBBBBo', '.oBBo.', '..oo..'];
const SHIELD_COLORS = { a: '#6b4a34', o: '#1d2433', b: '#5f86d6', B: '#3f5f9e', y: '#e0b040' };
const BOLT = ['i.........I.', 'ii.......III', '.sssssssssII', 'ii.......III', 'i.........I.'];
const BOLT_COLORS = { i: '#e6e0cf', s: '#7a4a2b', I: '#c8324a' };
// Where a player aims
const RETICLE = [
    '.......o.......', '.....ooroo.....', '....orrrrro....', '...oroorooro...', '..oro..o..oro..',
    '.oro.......oro.', '.oro...o...oro.', 'orrro.oro.orrro', '.oro...o...oro.', '.oro.......oro.',
    '..oro..o..oro..', '...oroorooro...', '....orrrrro....', '.....ooroo.....', '.......o.......',
];
const RETICLE_COLORS = { o: '#2b2233', r: '#d64545' };

const BRUTE_WIDTH = 24;
const BRUTE_HEIGHT = 26;
const BRUTE = { o: '#2e1f26', hide: '#a8604a', hideShade: '#7f4438', head: '#bd7455', headShade: '#93533f', horn: '#efe9d8', eye: '#ffd052', leg: '#5a3730' };

// Stars that circle over somebody who is staggered: the ones in front are larger
const STARS = [
    ['.......s........', '......ses......s', '.......s......se', 's..............s', 'se....sss.......', 's....seeeS......', '......sSS.......'],
    ['...s............', '..ses........s..', '...s........ses.', '.............s..', 's..........sss..', 'es........seeeS.', 's..........sSS..'],
];
const STAR_COLORS = { s: '#ffd052', e: '#fff3c2', S: '#c98a2a' };

const LOGS = ['..............', '..kk......kk..', '..lkkk..kkkl..', '...llkkkkll...', '.gggllkkllggg.', 'ggGgGGllGGgGgg', '.gggggggggggg.'];
const FLAMES = [
    ['......r.......', '......rr......', '.....rro......', '....rroor.....', '....roooor....', '...rrooyorr...', '...rooyyoor...', '...royyyyor...', '....oyywyo....'],
    ['.......r......', '......rr..r...', '...r..ror.....', '...rrroor.....', '....rooorr....', '...rooyoor....', '...rooyyoor...', '...royyyyor...', '....oywyyo....'],
];
const FIRE_COLORS = { k: '#7a5236', l: '#57392a', g: '#aaa598', G: '#827d73', r: '#d8442e', o: '#f08a34', y: '#ffd052', w: '#fff3c2' };

const bottom = 4 * FRAME_HEIGHT;
const bruteTop = bottom + 16;
const heroTop = bruteTop + 2 * BRUTE_HEIGHT;
const marauderTop = heroTop + 16;
const hunterTop = marauderTop + FRAME_HEIGHT;
const rollTop = hunterTop + FRAME_HEIGHT;
const guardTop = rollTop + ROLL.length;
const GUARD_HEIGHT = 22;
const shieldbearerTop = guardTop + GUARD_HEIGHT;
const sheet = new Picture(6 * BRUTE_WIDTH, shieldbearerTop + FRAME_HEIGHT);

function stamp(x, y, rows, colors) {
    rows.forEach((row) => { if (/[^\x20-\x7e]/.test(row)) throw new Error(`not ASCII: ${row}`); });
    sheet.stamp(x, y, rows, colors);
}

['Down', 'Up', 'Side'].forEach((pose, i) => {
    [0, 1].forEach((step) => {
        const rows = [...BODY[pose], ...LEGS[pose][step]];
        [HERO, HERO_TINT, SKELETON, ARCHER].forEach((colors, kind) => {
            stamp((i * 2 + step) * FRAME_WIDTH, kind * FRAME_HEIGHT, rows, colors);
        });
        stamp((i * 2 + step) * FRAME_WIDTH, marauderTop, rows, MARAUDER);
        stamp((i * 2 + step) * FRAME_WIDTH, hunterTop, rows, HUNTER);
        stamp((i * 2 + step) * FRAME_WIDTH, shieldbearerTop, rows, SHIELDBEARER);
    });
});

// Turned a quarter further to the right each time
const turnRight = (rows) => rows.map((_, y) => rows.map((_, x) => rows[rows.length - 1 - x][y]).join(''));
for (let turn = 0, rows = ROLL; turn < 4; turn++, rows = turnRight(rows)) {
    [HERO, HERO_TINT].forEach((colors, i) => stamp((i * 4 + turn) * ROLL.length, rollTop, rows, colors));
}

stamp(0, bottom, SWORD, SWORD_COLORS);
stamp(14, bottom, CLUB, CLUB_COLORS);
stamp(32, bottom + 9, LOGS, FIRE_COLORS);
FLAMES.forEach((flame, i) => {
    stamp(46 + i * 14, bottom + 9, LOGS, FIRE_COLORS);
    stamp(46 + i * 14, bottom + 1, flame, FIRE_COLORS);
});

// A bow pointing right: its string at rest, half drawn and fully drawn with a bolt
const bow = (left, y, light, dark) => [0, 2, 4].forEach((pull, i) => {
    const x = left + i * 10;
    for (let j = 0; j < 15; j++) {
        const fromTip = Math.min(j, 14 - j);
        sheet.set(x + 4 - Math.round(pull * fromTip / 7), y + j, '#efe9d8');
        const wood = x + 4 + Math.round(4 * Math.sqrt(fromTip / 7));
        sheet.set(wood, y + j, light);
        sheet.set(wood + 1, y + j, dark);
    }
    if (pull) {
        sheet.rect(x + 4 - pull, y + 7, 5 + pull, 1, '#7a4a2b');
        sheet.set(x + 9, y + 7, '#c8324a');
    }
});
// Of the archer, of a hero, and of the hunter
bow(74, bottom, '#8a5530', '#5e3820');
bow(18, heroTop, '#d9a441', '#8f5f24');
bow(6 * FRAME_WIDTH, hunterTop, '#7d6bd6', '#3d2f7a');
stamp(0, heroTop, LONGSWORD, LONGSWORD_COLORS);
stamp(104, bottom, MAUL, MAUL_COLORS);
stamp(120, bottom, BOLT, BOLT_COLORS);
stamp(6 * FRAME_WIDTH, marauderTop, AXE, AXE_COLORS);
stamp(6 * FRAME_WIDTH, shieldbearerTop, MACE, MACE_COLORS);
stamp(110, shieldbearerTop, SHIELD, SHIELD_COLORS);
stamp(116, shieldbearerTop, SHIELD_DOWN, SHIELD_COLORS);

// What a guard to the right covers: an arc, light on its outer side
for (let j = 0; j < GUARD_HEIGHT; j++) {
    const fromMiddle = Math.abs(j - (GUARD_HEIGHT - 1) / 2) / (GUARD_HEIGHT / 2);
    const x = Math.round(5 * Math.sqrt(1 - fromMiddle ** 2));
    sheet.set(x, guardTop + j, '#7f9cc0');
    sheet.set(x + 1, guardTop + j, '#dff1ff');
    if (fromMiddle < 0.75) sheet.set(x + 2, guardTop + j, '#ffffff');
}
STARS.forEach((rows, i) => stamp(8 + i * 16, guardTop, rows, STAR_COLORS));

// A filled oval with an outline, darker in its lower part
function blob(cx, cy, rx, ry, color, shade) {
    const isInside = (x, y) => ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 <= 1;
    for (let y = Math.floor(cy - ry); y <= cy + ry; y++) {
        for (let x = Math.floor(cx - rx); x <= cx + rx; x++) {
            if (!isInside(x, y)) continue;
            const isEdge = !(isInside(x - 1, y) && isInside(x + 1, y) && isInside(x, y - 1) && isInside(x, y + 1));
            sheet.set(x, y, isEdge ? BRUTE.o : y > cy + ry * 0.35 ? shade : color);
        }
    }
}

// A horn as points from the head on, two pixels thick
const horn = (x, y, points) => points.forEach(([dx, dy]) => sheet.rect(x + dx, y + dy, 2, 2, BRUTE.horn));

// The brute, which is larger than the others and has horns. Its second row has the head down, for the
// wind-up of its charge and the charge itself
function drawBrute(left, top, pose, step, isLow) {
    const legs = pose === 'Side' ? [[5, step], [13, 1 - step]] : [[5, step], [14, 1 - step]];
    legs.forEach(([x, lift]) => {
        sheet.rect(left + x, top + 19, 5, 7 - lift, BRUTE.o);
        sheet.rect(left + x + 1, top + 19, 3, 6 - lift, BRUTE.leg);
    });
    const torso = (x, y, rx = 10.2, ry = 7.2) => blob(left + x, top + y, rx, ry, BRUTE.hide, BRUTE.hideShade);
    const head = (x, y, rx = 5.2, ry = 5.2) => blob(left + x, top + y, rx, ry, BRUTE.head, BRUTE.headShade);
    const eyes = (y, ...columns) => columns.forEach(x => sheet.rect(left + x, top + y, 2, 1, BRUTE.eye));
    const pair = (y, points) => {
        horn(left + 16, top + y, points);
        horn(left + 6, top + y, points.map(([dx, dy]) => [-dx, dy]));
    };
    if (pose === 'Down') {
        torso(11.5, 14);
        if (isLow) {
            head(11.5, 17);
            pair(16, [[0, 0], [2, 1], [3, 3], [3, 5], [2, 7]]);
            eyes(20, 8, 14);
        } else {
            head(11.5, 7);
            pair(5, [[0, 0], [2, -1], [3, -3], [3, -5]]);
            eyes(7, 8, 14);
        }
    } else if (pose === 'Up') {
        if (isLow) {
            head(11.5, 7.5, 5.2, 4.2);
            pair(5, [[0, 0], [1, -2], [1, -4], [0, -5]]);
            torso(11.5, 14);
        } else {
            torso(11.5, 14);
            pair(5, [[0, 0], [2, -1], [3, -3], [3, -5]]);
            head(11.5, 7);
        }
    } else if (isLow) {
        torso(9.5, 13, 9.7);
        head(17, 16, 4.7, 4.7);
        horn(left + 18, top + 12, [[0, 0], [2, 0], [4, 1]]);
        eyes(16, 18);
    } else {
        torso(10.5, 14, 9.2);
        head(15.5, 7, 4.7, 5.2);
        horn(left + 16, top + 3, [[0, 0], [2, -1], [4, -2]]);
        eyes(7, 17);
    }
}

['Down', 'Up', 'Side'].forEach((pose, i) => [0, 1].forEach((step) => [false, true].forEach((isLow) => {
    drawBrute((i * 2 + step) * BRUTE_WIDTH, bruteTop + (isLow ? BRUTE_HEIGHT : 0), pose, step, isLow);
})));
// In the row of the marauder, beside its axe
stamp(112, marauderTop, RETICLE, RETICLE_COLORS);

sheet.save(path.join(__dirname, '../public/sprites/quest.png'));
