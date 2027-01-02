// Draws the actors, NPCs, weapons, bolts and fires of the quest, the guard, stars and the reticle, into public/sprites/quest.png.
// The image is checked in; run `node scripts/generate-quest-art.js` from frontend/ after changing this file or
// figures.js, which has the actors and the NPCs. It takes half a minute. FRAMES in public/Sprites.js says where each frame is.
const path = require('path');

const { FIGURES, NPCS, OUTLINE, drawFigure, drawNPC, drawRoll } = require('./figures');
const { Picture } = require('./pixel-art');
const { ACTOR_POSES, FRAMES, ROLL_FRAMES } = require('../public/Sprites.js');

const frames = Object.values(FRAMES).filter(({ sheet }) => sheet === 'quest');
const sheet = new Picture(Math.max(...frames.map(({ x, w }) => x + w)), Math.max(...frames.map(({ y, h }) => y + h)));

// Draws a frame by itself, so that it cannot reach into another
function drawFrame(name, draw) {
    const { x, y, w, h } = FRAMES[name];
    const picture = new Picture(w, h);
    draw(picture);
    sheet.paste(picture, x, y);
}

// ------------------------------------------------------------------- actors

Object.keys(FIGURES).forEach((figure) => ACTOR_POSES.forEach((pose) => [0, 1].forEach((step) => {
    const { base, tint } = drawFigure(figure, pose, step, FRAMES[figure + pose + step]);
    drawFrame(figure + pose + step, picture => picture.paste(base, 0, 0));
    if (figure === 'hero') drawFrame(`heroTint${pose}${step}`, picture => picture.paste(tint, 0, 0));
})));
ACTOR_POSES.forEach((pose) => {
    for (let quarters = 0; quarters < ROLL_FRAMES; quarters++) {
        const { base, tint } = drawRoll(pose, quarters, FRAMES[`heroRoll${pose}${quarters}`]);
        drawFrame(`heroRoll${pose}${quarters}`, picture => picture.paste(base, 0, 0));
        drawFrame(`heroTintRoll${pose}${quarters}`, picture => picture.paste(tint, 0, 0));
    }
});

Object.keys(NPCS).forEach(name => drawFrame(name, picture => picture.paste(drawNPC(name, FRAMES[name]), 0, 0)));

// ------------------------------------------------------------------ weapons

// All point to the right. The upper edge is in the moonlight, and each has a dark outline
const drawWeapon = (name, draw) => drawFrame(name, (picture) => {
    draw(picture);
    picture.outline(OUTLINE);
});
// Rows of colours, one over the other, from a column to before another, each 1 high
const bars = (p, from, to, top, colors) => colors.forEach((color, i) => p.rect(from, top + i, to - from, 1, color));
const GRIP = ['#8c6a4b', '#5a4230'];
const BRASS = ['#d9b878', '#96733c'];
const STEEL = ['#f1f5fa', '#c3ccd8', '#7d8896', '#59626f'];
const OLD_IRON = ['#c9ced4', '#8e8f95', '#6c5f58', '#4c4240'];
const OLD_BONE = ['#f3ecd9', '#d9cfb6', '#ab9f84', '#7a705c'];

// A blade that gets thin at its tip, in the middle of 10 rows
function drawSword(p, { guardAt, tip, guard, blade }) {
    bars(p, 1, guardAt, 4, GRIP);
    p.rect(1, 3, 2, 4, guard[0]); // the pommel
    p.rect(1, 5, 2, 2, guard[1]);
    bars(p, guardAt + 2, tip - 3, 3, blade);
    bars(p, tip - 3, tip - 1, 4, blade.slice(0, 2));
    p.set(tip - 1, 4, blade[0]);
    p.rect(guardAt, 1, 2, 4, guard[0]);
    p.rect(guardAt, 5, 2, 4, guard[1]);
}
drawWeapon('sword', p => drawSword(p, { guardAt: 6, tip: 27, guard: BRASS, blade: STEEL }));
drawWeapon('longsword', (p) => {
    drawSword(p, { guardAt: 8, tip: 35, guard: ['#a9b6c6', '#5b6675'], blade: ['#ffffff', '#a9c6e2', '#6d8db0', '#4b6382'] });
    p.rect(12, 5, 16, 1, '#38506e'); // a groove
});

// A blade as wide as a hand, in 14 rows, with a broken edge
drawWeapon('greatsword', (p) => {
    bars(p, 1, 11, 6, GRIP);
    p.rect(1, 5, 2, 4, BRASS[0]);
    p.rect(1, 7, 2, 2, BRASS[1]);
    bars(p, 13, 42, 3, ['#ffffff', STEEL[0], STEEL[1], STEEL[1], STEEL[2], STEEL[2], STEEL[3], STEEL[3]]);
    p.rect(16, 6, 22, 1, '#59626f');
    [[42, 4, 6], [43, 5, 4], [44, 6, 2]].forEach(([x, y, h]) => p.rect(x, y, 1, h, STEEL[0]));
    p.rect(11, 1, 2, 6, BRASS[0]);
    p.rect(11, 7, 2, 6, BRASS[1]);
});

// The long blade of the Warden on a pole, with a hook at its back
drawWeapon('glaive', (p) => {
    bars(p, 1, 32, 8, GRIP);
    bars(p, 1, 4, 7, [BRASS[0], BRASS[0], BRASS[1], BRASS[1]]);
    bars(p, 29, 33, 6, [BRASS[0], BRASS[0], BRASS[0], BRASS[1], BRASS[1], BRASS[1]]);
    for (let x = 33; x < 51; x++) {
        const at = (x - 33) / 17;
        const [top, bottom] = [Math.round(5 + 4 * at ** 3 - 2 * Math.sin(Math.PI * at)), Math.round(12 - 3 * at ** 2 + 3 * Math.sin(Math.PI * at))];
        p.rect(x, top, 1, bottom - top, STEEL[1]);
        p.rect(x, top, 1, 2, STEEL[0]);
        if (bottom - top > 4) p.rect(x, bottom - 2, 1, 2, STEEL[2]);
    }
    [[33, 3], [32, 2], [31, 1]].forEach(([x, y]) => p.rect(x, y, 2, 2, STEEL[1]));
});

// A church bell on a pole, whose mouth is at the tip
drawWeapon('bellMace', (p) => {
    bars(p, 1, 28, 8, GRIP);
    bars(p, 1, 4, 7, [BRASS[0], BRASS[0], BRASS[1], BRASS[1]]);
    bars(p, 24, 28, 6, [STEEL[0], STEEL[1], STEEL[1], STEEL[2], STEEL[2], STEEL[3]]);
    [3, 5, 6, 6, 6, 6, 6, 6, 6, 6, 6, 7, 7, 8, 8, 8, 8].forEach((reach, i) => {
        const x = 28 + i;
        p.rect(x, 9 - reach, 1, 2 * reach, BRASS[1]);
        p.rect(x, 9 - reach, 1, Math.ceil(reach * 0.9), BRASS[0]);
        p.rect(x, 9 - reach, 1, 2, '#f6e2ac');
        p.rect(x, 7 + reach, 1, 2, '#4f6b58'); // verdigris
        if (i === 4 || i === 12) p.rect(x, 11 - reach, 1, 2 * reach - 4, '#6b5228');
    });
});

// The thigh of something large
drawWeapon('boneClub', (p) => {
    bars(p, 1, 20, 3, OLD_BONE);
    bars(p, 1, 4, 2, [OLD_BONE[0], OLD_BONE[1], OLD_BONE[1], OLD_BONE[2], OLD_BONE[3], OLD_BONE[3]]);
    p.rect(18, 1, 7, 3, OLD_BONE[0]);
    p.rect(20, 4, 6, 1, OLD_BONE[1]);
    p.rect(18, 5, 8, 3, OLD_BONE[2]);
    p.rect(18, 8, 6, 1, OLD_BONE[3]);
    [[8, 4], [13, 5], [22, 6]].forEach(([x, y]) => p.rect(x, y, 2, 1, OLD_BONE[3]));
});

// A block of iron on a pole
drawWeapon('maul', (p) => {
    bars(p, 1, 20, 6, GRIP);
    bars(p, 6, 8, 5, [OLD_IRON[0], OLD_IRON[1], OLD_IRON[2], OLD_IRON[3]]);
    p.rect(18, 1, 13, 12, OLD_IRON[1]);
    p.rect(18, 1, 13, 3, OLD_IRON[0]);
    p.rect(18, 10, 13, 3, OLD_IRON[3]);
    p.rect(18, 1, 2, 11, OLD_IRON[0]);
    p.rect(29, 3, 2, 9, OLD_IRON[2]);
    [[22, 6], [26, 8]].forEach(([x, y]) => p.rect(x, y, 2, 2, '#8a4a34'));
});

// Two blades, each as far to a side as `reach` says for its column, from the handle on
drawWeapon('axe', (p) => {
    bars(p, 1, 27, 8, GRIP);
    [2, 4, 5, 6, 7, 7, 8, 8, 8, 7, 6].forEach((reach, i) => {
        const x = 16 + i;
        p.rect(x, 9 - reach, 1, 2 * reach, i > 7 ? OLD_IRON[0] : OLD_IRON[1]);
        p.set(x, 9 - reach, OLD_IRON[0]);
        p.set(x, 8 + reach, OLD_IRON[2]);
        if (i < 5) p.rect(x, 10, 1, Math.max(0, reach - 2), OLD_IRON[2]);
    });
    [[19, 6], [21, 12]].forEach(([x, y]) => p.rect(x, y, 2, 1, '#8a4a34'));
});

// A ball with ridges
drawWeapon('mace', (p) => {
    bars(p, 1, 19, 4, GRIP);
    [2, 3, 4, 4, 4, 4, 3, 2].forEach((reach, i) => {
        p.rect(18 + i, 5 - reach, 1, 2 * reach, i % 3 === 1 ? OLD_IRON[3] : OLD_IRON[1]);
        p.rect(18 + i, 5 - reach, 1, 2, OLD_IRON[0]);
    });
    p.rect(26, 4, 1, 2, OLD_IRON[0]);
});

// A bow that points to the right: its string at rest, half drawn and fully drawn, with a bolt on it
const drawBow = (name, [light, plain, dark]) => [0, 4, 8].forEach((pull, i) => drawWeapon(name + i, (p) => {
    for (let row = 1; row < 29; row++) {
        const fromTip = Math.min(row - 1, 28 - row) / 13.5;
        p.set(9 - Math.round(pull * fromTip), row, '#e6e0cf');
        const wood = 8 + Math.round(8 * Math.sqrt(fromTip));
        p.set(wood, row, dark);
        p.set(wood + 1, row, plain);
        p.set(wood + 2, row, light);
    }
    if (pull) {
        p.rect(9 - pull, 14, 9 + pull, 1, '#c9ad86');
        p.rect(9 - pull, 15, 9 + pull, 1, '#8c6a4b');
        p.rect(18, 14, 1, 2, '#f1f5fa');
    }
}));
drawBow('archerBow', ['#c4a57c', '#a98760', '#5a4230']);
drawBow('heroBow', ['#e6c78a', '#b08a4e', '#6d5128']);
drawBow('hunterBow', ['#b9ade0', '#8c7dbb', '#453b6b']);

// The shield of the shieldbearer: held up in front of it, seen from above, and let down at its side
drawWeapon('shield', (p) => {
    p.rect(4, 13, 4, 6, GRIP[0]);
    for (let row = 1; row < 31; row++) {
        const x = 2 + Math.round(6 * Math.sqrt(1 - ((row - 15.5) / 15) ** 2));
        const isRivet = row % 7 === 2;
        ['#54698f', '#95a8c8', isRivet ? BRASS[0] : '#95a8c8', '#dce6f2'].forEach((color, i) => { if (x + i < 11) p.set(x + i, row, color); });
    }
});
drawWeapon('shieldDown', (p) => {
    for (let row = 1; row < 15; row++) {
        const inset = row < 9 ? 0 : Math.floor((row - 8) * 0.8);
        p.rect(1 + inset, row, 10 - 2 * inset, 1, '#54698f');
        p.set(1 + inset, row, '#dce6f2');
        p.set(2 + inset, row, '#95a8c8');
        p.set(10 - inset, row, OLD_IRON[3]);
    }
    p.rect(1, 1, 10, 1, '#dce6f2');
    p.rect(2, 2, 8, 1, '#95a8c8');
    p.rect(5, 3, 2, 9, BRASS[0]);
    p.rect(3, 5, 6, 2, BRASS[0]);
});

// The door of a church that Mother Osk holds as a shield: seen from above, and let down at her side
const PLANKS = ['#c3b594', '#93805f', '#5c4c38'];
drawWeapon('oskShield', (p) => {
    p.rect(2, 19, 4, 8, GRIP[0]);
    for (let row = 1; row < 45; row++) {
        const x = 5 + Math.round(3 * Math.sqrt(1 - ((row - 22.5) / 22) ** 2));
        const isBand = [9, 10, 35, 36].includes(row);
        [PLANKS[2], isBand ? OLD_IRON[2] : PLANKS[1], isBand ? OLD_IRON[0] : PLANKS[0], isBand ? OLD_IRON[0] : row % 11 === 0 ? PLANKS[1] : PLANKS[0]]
            .forEach((color, i) => p.set(x + i, row, color));
    }
});
drawWeapon('oskShieldDown', (p) => {
    for (let row = 1; row < 25; row++) {
        // Its upper end is round
        const inset = row < 7 ? Math.round(7 - Math.sqrt(49 - (7 - row) ** 2)) : 0;
        for (let x = 1 + inset; x < 17 - inset; x++) p.set(x, row, x % 5 === 0 ? PLANKS[2] : x % 5 === 1 ? PLANKS[0] : PLANKS[1]);
        p.set(1 + inset, row, '#e2d8bd');
    }
    [[7, OLD_IRON[0]], [8, OLD_IRON[2]], [19, OLD_IRON[0]], [20, OLD_IRON[2]]].forEach(([row, color]) => p.rect(1, row, 16, 1, color));
    p.rect(12, 13, 2, 3, BRASS[0]);
});

drawWeapon('bolt', (p) => {
    p.rect(3, 4, 16, 1, '#c9ad86');
    p.rect(3, 5, 16, 1, '#8c6a4b');
    // Its feathers and its head
    [[1, 1], [2, 2], [3, 3]].forEach(([x, y]) => {
        p.rect(x, y, 4, 1, '#efe7d4');
        p.rect(x, 9 - y, 4, 1, '#b9ae95');
    });
    [3, 3, 2, 1].forEach((reach, i) => {
        p.rect(18 + i, 5 - reach, 1, reach, '#f1f5fa');
        p.rect(18 + i, 5, 1, reach, '#c96a55');
    });
    p.set(22, 4, '#f1f5fa');
});

// That of Heavy Shot, as thick as three of them
drawWeapon('heavyBolt', (p) => {
    bars(p, 4, 29, 6, ['#dcc096', '#c9ad86', '#8c6a4b', '#6d4f38']);
    [[1, 1], [2, 2], [3, 3], [4, 4], [5, 5]].forEach(([x, y]) => {
        p.rect(x, y, 6, 1, '#efe7d4');
        p.rect(x, 15 - y, 6, 1, '#b9ae95');
    });
    [6, 6, 5, 4, 4, 3, 2, 1].forEach((reach, i) => {
        p.rect(28 + i, 8 - reach, 1, reach, '#f1f5fa');
        p.rect(28 + i, 8, 1, reach, '#c96a55');
    });
    p.set(36, 7, '#f1f5fa');
});

// A ball of fire that flies to the right, with its tail behind it: radius is that of the ball
const drawFire = (name, radius) => drawFrame(name, (p) => {
    const [middleX, middleY] = [p.width - 2 - radius, (p.height - 1) / 2];
    [['#d8542e', 1], ['#f39a3c', 0.76], ['#ffd36b', 0.5], ['#fff3cf', 0.26]].forEach(([color, share]) => {
        const length = (middleX - 1) * (0.3 + 0.7 * share);
        for (let y = 0; y < p.height; y++) for (let x = 0; x < p.width; x++) {
            const behind = (middleX - x) / length;
            // It gets thin towards its end, in tongues
            const tail = radius * share * (1 - behind) * (1 + 0.25 * Math.sin(x * 1.1));
            const isBall = Math.hypot(x - middleX, y - middleY) <= radius * share;
            if (isBall || (behind > 0 && behind < 1 && Math.abs(y - middleY) <= tail)) p.set(x, y, color);
        }
    });
    p.outline('#8a2f1c');
});
drawFire('firebolt', 5.5);
drawFire('fireball', 9.5);

// A shard of ice that flies to the right, light above and dark below, with flakes behind it
drawFrame('icebolt', (p) => {
    [[1, 7], [4, 4], [5, 9], [8, 6]].forEach(([x, y]) => p.rect(x, y, 2, 1, '#bfe6fb'));
    for (let x = 9; x < 31; x++) {
        // Broken off behind, widest before the middle, and then to a point
        const reach = x < 16 ? 2 + (x - 9) * 0.5 : 5.5 * (31 - x) / 15;
        for (let y = 0; y < p.height; y++) {
            const off = y - (p.height - 1) / 2;
            if (Math.abs(off) > reach) continue;
            p.set(x, y, off < -reach * 0.35 ? '#f2fbff' : off < reach * 0.3 ? '#a9dcf7' : '#5b9fd8');
        }
    }
    p.outline('#28558c');
});

// A zigzag of lightning that flies to the right, thin behind
drawFrame('lightning', (p) => {
    const corners = [[1, 6], [9, 3], [15, 8], [23, 3], [29, 8], [37, 4], [44, 6]];
    const line = (half, color) => corners.slice(1).forEach(([toX, toY], i) => {
        const [fromX, fromY] = corners[i];
        for (let x = fromX; x <= toX; x++) {
            const middle = fromY + (toY - fromY) * (x - fromX) / (toX - fromX);
            const thick = half * (0.5 + 0.5 * Math.min(1, x / 24));
            for (let y = 0; y < p.height; y++) if (Math.abs(y - middle) <= thick) p.set(x, y, color);
        }
    });
    line(2.3, '#ffd94a');
    line(1, '#fffbe0');
    p.outline('#6a55c8');
});

// ------------------------------------------------------------------ effects

// What a guard to the right covers: an arc, light on its outer side
drawFrame('guard', (p) => {
    for (let row = 0; row < p.height; row++) {
        const fromMiddle = Math.abs(row - (p.height - 1) / 2) / (p.height / 2);
        const x = Math.round(11 * Math.sqrt(1 - fromMiddle ** 2));
        p.set(x, row, '#7f95b0');
        p.rect(x + 1, row, 2, 1, '#c4d2e4');
        if (fromMiddle < 0.75) p.rect(x + 3, row, 1, 1, '#ffffff');
    }
});

// Pale lights that circle over somebody who is staggered: the ones in front are larger
[[[2, 4, 1], [13, 2, 2], [28, 4, 1], [22, 10, 2], [8, 10, 3]], [[6, 2, 2], [23, 2, 1], [29, 7, 2], [15, 10, 3], [2, 8, 1]]].forEach((stars, i) => {
    drawWeapon(`stars${i}`, p => stars.forEach(([x, y, size]) => {
        p.rect(x - size + 1, y, 2 * size - 1, 1, '#ffcf6b');
        p.rect(x, y - size + 1, 1, 2 * size - 1, '#ffcf6b');
        p.set(x, y, '#fff6dc');
    }));
});

// Where a player aims: a thin ring with four marks and a dot. Everything but the outline is light
drawWeapon('reticle', (p) => {
    const [light, middle] = ['#ffe2b0', 14.5];
    for (let y = 0; y < 30; y++) for (let x = 0; x < 30; x++) {
        const [offX, offY] = [Math.abs(x - middle), Math.abs(y - middle)];
        const isRing = Math.abs(Math.hypot(offX, offY) - 9.5) < 0.8 && Math.min(offX, offY) > 2;
        const isMark = Math.min(offX, offY) < 1 && Math.max(offX, offY) > 6 && Math.max(offX, offY) < 13.6;
        if (isRing || isMark || Math.max(offX, offY) < 1) p.set(x, y, light);
    }
});

// The fire of a checkpoint: branches in a ring of stones. Lit, its flames show in two frames
function drawLogs(p, isLit) {
    const [light, dark] = isLit ? ['#a8653c', '#5a3423'] : ['#6b625c', '#3b3634'];
    for (let i = 0; i < 18; i++) {
        const y = 20 + Math.round(i * 0.35);
        [[5 + i, y], [22 - i, y]].forEach(([x, at]) => {
            p.rect(x, at, 1, 2, light);
            p.rect(x, at + 2, 1, 1, dark);
        });
    }
    // The stones in front of the branches, warm on the side of a fire
    for (let i = 0; i < 9; i++) {
        const angle = Math.PI * i / 8;
        const [x, y] = [Math.round(13.5 - 11 * Math.cos(angle)), Math.round(24 + 4 * Math.sin(angle))];
        p.rect(x - 1, y - 1, 4, 3, '#646d7b');
        p.rect(x - 1, y - 1, 3, 1, isLit ? '#e8b070' : '#97a2b2');
        p.rect(x - 1, y + 1, 4, 1, '#3a414c');
    }
}
// Tongues of [middle, half of the width, top], from red outside to white inside
const FLAMES = [
    [[14, 7, 3], [8, 4, 11], [19, 4, 9]],
    [[13, 7, 5], [19, 4, 7], [8, 4, 9]],
];
function drawFlames(p, tongues) {
    [['#d8542e', 1], ['#f39a3c', 0.74], ['#ffd36b', 0.48], ['#fff3cf', 0.24]].forEach(([color, share]) => {
        tongues.forEach(([middle, half, top]) => {
            const [bottom, height] = [23, (23 - top) * (0.35 + 0.65 * share)];
            for (let up = 0; up < height; up++) {
                const at = up / height;
                const width = half * share * Math.sqrt(1 - at) * (0.75 + 0.6 * at * (1 - at) * 2);
                const sway = Math.round(1.4 * Math.sin(at * 5 + middle));
                for (let x = Math.ceil(middle - width); x <= middle + width; x++) p.set(x + sway, bottom - up, color);
            }
        });
    });
}
drawWeapon('fireOut', p => drawLogs(p, false));
FLAMES.forEach((tongues, i) => drawWeapon(`fireLit${i}`, (p) => {
    drawLogs(p, true);
    drawFlames(p, tongues);
}));

sheet.save(path.join(__dirname, '../public/sprites/quest.png'));
