// Draws the pixel art of the pages, black iron and worn brass before a city at night, into src/assets/. The images are checked in; run
// `node scripts/generate-art.js` from frontend/ after changing this file.
const fs = require('fs');
const path = require('path');

const { BAYER, Picture, createRandom } = require('./pixel-art');

const OUT_DIR = path.join(__dirname, '../src/assets');

const { random, randomInt, pick } = createRandom(7);

// ---------------------------------------------------------------- landing page

// A gothic city at night. The moon stands at the right, clear of the menu in the middle. The sky above it is dark, as the
// title lies there, or in some windows over the moon (see src/pages/LandingPage.css)
const MOON = { x: 540, y: 134, r: 61 };
const MIST = '#566270';
const FAR = { wall: '#2c3542', dark: '#252d39', rim: '#414d5d', hole: '#1c232d' };
const MIDDLE = { wall: '#1e2530', dark: '#181e28', rim: '#36414f', hole: '#10151c' };
const NEAR = { wall: '#11151d', dark: '#0d1017', rim: '#293341', hole: '#07090d' };

const channels = (hex) => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));

// Mixes a part of a color into what is drawn at (x, y), in steps of an eighth with a pattern between them
function blend(p, x, y, color, part) {
    if (x < 0 || y < 0 || x >= p.width || y >= p.height) return;
    const step = Math.min(Math.floor(part * 8 + (BAYER[y % 4][x % 4] + 0.5) / 16), 8) / 8;
    if (step <= 0) return;
    const at = (y * p.width + x) * 4;
    channels(color).forEach((value, i) => { p.data[at + i] = Math.round(p.data[at + i] * (1 - step) + value * step); });
}

// A sum of waves, for edges that wander
function createWaves(...waves) {
    const shifted = waves.map(([size, length]) => [size, length, random() * 7]);
    return (x) => shifted.reduce((sum, [size, length, shift]) => sum + size * Math.sin(x / length + shift), 0);
}

function drawSky(p) {
    const colors = ['#090b11', '#0c0f17', '#10141e', '#161c28', '#1e2632', '#28323f', '#33404d', '#3e4b58'];
    for (let y = 0; y < p.height; y++) {
        for (let x = 0; x < p.width; x++) {
            const glow = Math.max(0, 1 - Math.hypot(x - MOON.x, y - MOON.y) / 190) * Math.min(1, Math.max(0, y - 20) / 60);
            const t = Math.min(y / 250 + glow * 0.45, 1) * (colors.length - 1);
            const up = t % 1 > (BAYER[y % 4][x % 4] + 0.5) / 16 ? 1 : 0;
            p.set(x, y, colors[Math.min(Math.floor(t) + up, colors.length - 1)]);
        }
    }
    // Stars, so dark that the title can be read over them
    for (let i = 0; i < 70; i++) p.set(randomInt(0, p.width - 1), Math.floor(random() ** 1.4 * 120), pick(['#3f4854', '#3a4452', '#2c3644']));
}

function drawMoon(p) {
    const { x: cx, y: cy, r } = MOON;
    const seas = [[-22, -18, 17, 11], [-6, -27, 12, 7], [14, -10, 15, 9], [-30, 8, 10, 13], [6, 14, 20, 9], [28, 20, 9, 12], [-12, 34, 13, 6]];
    for (let y = -r; y <= r; y++) {
        for (let x = -r; x <= r; x++) {
            const distance = Math.hypot(x, y) / r;
            if (distance > 0.995) continue;
            p.set(cx + x, cy + y, '#d6d9d2');
            const sea = Math.max(...seas.map(([sx, sy, w, h]) => 1 - Math.hypot((x - sx) / w, (y - sy) / h)));
            if (sea > 0) blend(p, cx + x, cy + y, '#a3aaab', Math.min(1, sea * 2));
            blend(p, cx + x, cy + y, '#8f999f', Math.max(0, distance - 0.8) * 2.6);
        }
    }
    [[-34, -30], [22, -34], [38, -4], [-4, 2], [-40, 24], [18, 38]].forEach(([x, y]) => {
        p.rect(cx + x, cy + y, 3, 2, '#b3b9b7');
        p.rect(cx + x, cy + y - 1, 2, 1, '#e6e8e0');
    });
}

// A long thin cloud, which is darker than the moon and lighter than the sky above it
function drawCloud(p, left, y, length, height, color) {
    const edge = createWaves([1.6, 9], [1.2, 4], [1, 23]);
    for (let x = left; x < left + length; x++) {
        const along = Math.sin(((x - left) / length) * Math.PI);
        const half = along * height / 2 + edge(x) * along * 0.7;
        for (let j = -Math.ceil(half); j <= half; j++) blend(p, x, y + j + Math.round(edge(x / 3) * 0.8), color, along * (1 - Math.abs(j) / (half + 1)) * 1.5);
    }
}

// A bank of mist that is thickest at y
function drawMist(p, y, height, strength, color = MIST) {
    const edge = createWaves([height * 0.35, 47], [height * 0.2, 19], [height * 0.1, 7]);
    for (let x = 0; x < p.width; x++) {
        const middle = y + edge(x);
        for (let j = Math.floor(middle - height); j < middle + height; j++) blend(p, x, j, color, strength * (1 - Math.abs(j - middle) / height));
    }
}

// The side of a building that the moon lights
const litSide = (x) => (x < MOON.x ? 1 : -1);

// A steep roof that is pointed like a needle, with small hooks along its edges
function drawSpire(p, cx, bottom, half, height, stone) {
    for (let j = 0; j < height; j++) {
        const reach = Math.round(half * ((j + 1) / height) ** 1.15);
        p.rect(cx - reach, bottom - height + j, reach * 2 + 1, 1, stone.wall);
        p.rect(litSide(cx) > 0 ? cx - reach : cx + 1, bottom - height + j, reach, 1, stone.dark);
        p.set(cx + litSide(cx) * reach, bottom - height + j, stone.rim);
        if (j % 7 === 5 && j > 8) [-1, 1].forEach(side => p.rect(cx + side * (reach + 1), bottom - height + j - 1, 1, 2, stone.wall));
    }
    p.rect(cx, bottom - height - 6, 1, 6, stone.wall);
    p.rect(cx - 1, bottom - height - 3, 3, 1, stone.wall);
}

// A narrow window with a pointed top. Only a lit one is warm
function drawLancet(p, x, y, height, stone, isLit) {
    p.rect(x, y + 1, 2, height, isLit ? '#d08a3c' : stone.hole);
    p.set(x + 1, y, isLit ? '#8a4f24' : stone.hole);
    if (!isLit) return;
    p.rect(x, y + height - 1, 2, 2, '#a85f2a');
    p.set(x, y + 2, '#f0c070');
}

// A square tower with buttresses and a spire. litFloor is the one with light in a window, from 0 at the top, or -1
function drawTower(p, cx, top, bottom, width, spire, stone, litFloor = -1) {
    const half = Math.floor(width / 2);
    const side = litSide(cx);
    p.rect(cx - half, top, half * 2 + 1, bottom - top, stone.wall);
    p.rect(side > 0 ? cx - half : cx + 1, top, half, bottom - top, stone.dark);
    p.rect(cx + side * half, top, 1, bottom - top, stone.rim);
    for (let y = top + 24; y < bottom; y += 26) { // ledges
        p.rect(cx - half - 1, y, half * 2 + 3, 2, stone.wall);
        p.rect(cx - half - 1, y, half * 2 + 3, 1, stone.rim);
    }
    for (let y = top + 6, floor = 0; y < bottom - 16; y += 26, floor++) {
        (width > 14 ? [-4, 3] : [0]).forEach((dx, i) => drawLancet(p, cx + dx, y, 11, stone, floor === litFloor && i === 0));
    }
    p.rect(cx - half - 2, top - 1, half * 2 + 5, 3, stone.wall);
    p.rect(cx - half - 2, top - 1, half * 2 + 5, 1, stone.rim);
    [-1, 1].forEach(at => drawSpire(p, cx + at * (half + 1), top, 2, Math.round(spire * 0.3), stone));
    drawSpire(p, cx, top, half, spire, stone);
}

// A narrow house with a steep gable and a chimney. litWindow is the one with light, from 0 at the top left, or -1
function drawHouse(p, left, top, bottom, width, stone, litWindow) {
    const half = width / 2;
    const roof = Math.round(width * 1.1);
    for (let j = 0; j < roof; j++) {
        const reach = ((j + 1) / roof) * (half + 1);
        p.rect(Math.round(left + half - reach), top - roof + j, Math.round(reach * 2), 1, stone.dark);
        p.set(Math.round(litSide(left) > 0 ? left + half + reach : left + half - reach), top - roof + j, stone.rim);
    }
    p.rect(left + 2, top - roof + 2, 3, roof, stone.dark);
    p.rect(left + 1, top - roof + 1, 5, 2, stone.wall);
    p.rect(left, top, width, bottom - top, stone.wall);
    p.rect(litSide(left) > 0 ? left + width - 1 : left, top, 1, bottom - top, stone.rim);
    for (let y = top + 4, n = 0; y < bottom - 10; y += 15) {
        for (let x = left + 3; x < left + width - 3; x += 6, n++) drawLancet(p, x, y, 6, stone, n === litWindow);
    }
}

// A row of houses, with a tower here and there, from one x to another. Their tops are around the row that topAt gives, and
// litShare of them may have a light
function drawDistrict(p, from, to, topAt, bottom, stone, { litShare = 0, towers = 0.3, size = 1 } = {}) {
    for (let x = from; x < to;) {
        const top = Math.round(topAt(x)) + randomInt(-10, 10);
        if (random() < towers) {
            const width = Math.round(randomInt(11, 17) * size);
            drawTower(p, x + (width >> 1), top - randomInt(14, 34), bottom, width, Math.round(randomInt(38, 64) * size), stone, random() < litShare ? randomInt(0, 1) : -1);
            x += width + 1;
        } else {
            const width = Math.round(randomInt(15, 24) * size);
            drawHouse(p, x, top, bottom, width, stone, random() < litShare ? randomInt(0, 4) : -1);
            x += width - 1;
        }
    }
}

// The ruin before the moon: one tower has its spire, the other one is broken off, and the sky shows through the round window
function drawCathedral(p, cx, ground) {
    const stone = { wall: '#1a202a', dark: '#131820', rim: '#4a5767', hole: '#0b0e13' };
    const top = ground - 78;
    // The nave, whose gable has fallen in
    const broken = createWaves([3, 5], [2, 2.3]);
    for (let x = -24; x <= 24; x++) {
        const y = Math.round(top + Math.max(Math.abs(x) * 0.9 - 24, -14) + (x > 2 ? broken(x) + (x - 2) * 0.35 : 0));
        p.rect(cx + x, y, 1, ground - y, stone.wall);
        p.set(cx + x, y, stone.rim);
    }
    for (let y = -11; y <= 11; y++) {
        for (let x = -11; x <= 11; x++) {
            const distance = Math.hypot(x, y);
            if (distance > 11) continue;
            const isBar = distance > 9.6 || Math.abs(distance - 3.5) < 0.6 || ((x === 0 || y === 0 || Math.abs(x) === Math.abs(y)) && distance > 3 && x + y < 9);
            p.set(cx + x, top + 15 + y, isBar ? stone.wall : '#aab1b0');
        }
    }
    [-18, -11, 10, 17].forEach(dx => drawLancet(p, cx + dx, top + 32, 14, stone));
    // Flying buttresses
    [-1, 1].forEach((side) => {
        for (let i = 0; i < 26; i++) p.rect(cx + side * (40 + i), Math.round(ground - 52 + (i * i) / 22), 1, 3, stone.wall);
        p.rect(cx + side * 64 - 2, ground - 34, 5, 34, stone.wall);
        drawSpire(p, cx + side * 64, ground - 34, 2, 15, stone);
    });
    drawTower(p, cx - 31, top - 16, ground, 19, 66, stone);
    // The stump of the other tower
    for (let x = -10; x <= 10; x++) {
        const y = Math.round(top + 2 + Math.abs(x + 9) * 1.5 + broken(x * 2) * 1.3);
        p.rect(cx + 31 + x, y, 1, ground - y, x < 0 ? stone.wall : stone.dark);
        p.set(cx + 31 + x, y, stone.rim);
    }
    p.rect(cx + 21, top + 8, 1, ground - top - 8, stone.rim);
    [26, 34].forEach(dx => drawLancet(p, cx + dx, top + 48, 13, stone));
    // The rock that it stands on
    for (let y = ground; y < p.height; y++) {
        const half = Math.round(70 + (y - ground) * 0.3 + broken(y / 3));
        p.rect(cx - half, y, half * 2, 1, '#161b24');
    }
    // The gate, to which the bridge leads
    for (let j = 0; j < 30; j++) {
        const half = Math.round(Math.min(9, 9 * Math.sqrt(j / 13)));
        p.rect(cx - half - 2, ground - 32 + j, half * 2 + 5, 1, stone.rim);
        p.rect(cx - half, ground - 30 + j, half * 2 + 1, 1, stone.hole);
    }
}

// Where the middle of the bridge is at a row, and half of its width there
const BRIDGE_TOP = 226;
const bridgeAt = (y) => {
    const t = (y - BRIDGE_TOP) / (360 - BRIDGE_TOP);
    return { x: Math.round(MOON.x - t * 75), half: Math.round(7 + t * 62) };
};

function drawBridge(p, lantern) {
    for (let y = BRIDGE_TOP; y < p.height; y++) {
        const { x: cx, half } = bridgeAt(y);
        const scale = half / 40;
        // Rows of cobbles are closer to each other far away
        const row = Math.floor(Math.log(half) * 15);
        const isGap = row !== Math.floor(Math.log(bridgeAt(y - 1).half) * 15);
        for (let i = -half; i <= half; i++) {
            const stone = Math.floor(i / (6 * scale) + (row % 2) / 2);
            const isSeam = stone !== Math.floor((i - 1) / (6 * scale) + (row % 2) / 2);
            p.set(cx + i, y, isGap || isSeam ? '#151a22' : ['#2b333f', '#303946', '#272e39'][Math.abs(stone * 7 + row * 5) % 3]);
            if (!isGap && !isSeam && Math.abs(i) < half * 0.45) blend(p, cx + i, y, '#67737f', 0.32 * (1 - Math.abs(i) / (half * 0.45)));
        }
        // The walls at both sides
        const height = Math.round(3 + scale * 13);
        [-1, 1].forEach((side) => {
            const x = cx + side * half;
            const width = Math.max(2, Math.round(scale * 6));
            p.rect(side < 0 ? x - width : x, y - height, width, height + 1, '#10141b');
            p.rect(side < 0 ? x - width : x, y - height, width, 1, '#3b4654');
        });
    }
    // Mist lies on the far end, before which the traveller stands out
    for (let y = BRIDGE_TOP - 6; y < 284; y++) {
        const { x: cx, half } = bridgeAt(Math.max(y, BRIDGE_TOP));
        for (let i = -half; i <= half; i++) blend(p, cx + i, y, '#8b97a1', 0.62 * Math.min(1, (284 - y) / 34) * (1 - (Math.abs(i) / half) ** 2 * 0.6));
    }
    // Posts on the walls, from far to near
    [232, 241, 254, 273, 301, 342].forEach((y) => {
        const { x: cx, half } = bridgeAt(y);
        const scale = half / 40;
        [-1, 1].forEach((side) => {
            const x = cx + side * (half + Math.round(scale * 3));
            const width = Math.max(1, Math.round(scale * 4));
            const top = y - Math.round(scale * 30) - 3;
            p.rect(x - width, top, width * 2 + 1, y - top, '#0e1218');
            p.rect(x + width, top, 1, y - top, '#2c3542');
            p.rect(x - width - 1, top, width * 2 + 3, Math.max(1, Math.round(scale * 2)), '#3b4654');
            drawSpire(p, x, top, width, Math.round(scale * 14) + 2, { wall: '#10141b', dark: '#0c0f15', rim: '#3b4654' });
        });
    });
    // The light of the lantern on the stones
    for (let y = -16; y <= 16; y++) {
        for (let x = -34; x <= 34; x++) {
            const near = 1 - Math.hypot(x / 34, y / 16);
            const { x: cx, half } = bridgeAt(lantern.y + y);
            if (near > 0 && Math.abs(lantern.x + x - cx) <= half) blend(p, lantern.x + x, lantern.y + y, '#c07a34', near * 0.75);
        }
    }
}

// Seen from behind, in a long coat with a hood and a torn hem
function drawWanderer(p, cx, feet) {
    const hem = [0, 2, 1, 3, 0, 1, 3, 2, 0, 2, 1, 3, 1, 0, 2, 3, 1, 0, 2, 1, 0, 2, 1];
    [[-4, 3], [2, 3]].forEach(([dx, w]) => p.rect(cx + dx, feet - 5, w, 6, '#050608'));
    const halfAt = (j) => { // from the top of the hood down
        if (j < 11) return [1, 2, 3, 4, 4, 5, 5, 5, 5, 4, 4][j];
        if (j < 16) return 5 + (j - 10);
        return Math.round(9 - Math.min(2, (j - 15) / 5) + Math.max(0, j - 28) * 0.2);
    };
    for (let j = 0; j < 51; j++) {
        const half = halfAt(j);
        for (let x = -half; x <= half; x++) {
            if (j > 47 - hem[x + 11]) continue;
            const isFold = j > 17 && (x === -3 + Math.floor(j / 22) || x === 3 || x === 6 + Math.floor(j / 30));
            p.set(cx + x, feet - 51 + j, x === half || (x === half - 1 && j % 3) ? '#5d6b7c' : isFold ? '#07090c' : x < -half + 2 && j > 20 ? '#4a3522' : j < 11 ? '#0c0f14' : '#0e1117');
        }
    }
    // The seam of the hood, and the collar below it
    p.rect(cx, feet - 49, 1, 9, '#232b36');
    p.rect(cx - 5, feet - 40, 10, 1, '#07090c');
    // The arm that holds the lantern
    [[-9, -34, 3, 8], [-11, -28, 3, 6], [-13, -24, 3, 3]].forEach(([x, y, w, h]) => p.rect(cx + x, feet + y, w, h, '#14181f'));
}

function drawLantern(p, x, y) {
    for (let j = -15; j <= 15; j++) {
        for (let i = -15; i <= 15; i++) blend(p, x + i, y + j, '#d08a3c', Math.max(0, 1 - Math.hypot(i, j) / 15) * 0.5);
    }
    p.rect(x - 1, y - 7, 3, 1, '#07090c');
    p.rect(x, y - 6, 1, 2, '#07090c');
    p.rect(x - 2, y - 4, 5, 1, '#07090c');
    p.rect(x - 3, y - 3, 7, 8, '#07090c');
    p.rect(x - 2, y - 2, 5, 6, '#e09a42');
    p.rect(x - 1, y - 1, 3, 4, '#ffdf9a');
    p.rect(x, y - 2, 1, 6, '#8a4f24');
    p.rect(x - 2, y + 5, 5, 1, '#07090c');
}

function drawLandingScene() {
    const p = new Picture(640, 360);
    const feet = 288;
    const wanderer = bridgeAt(feet).x + 8;
    drawSky(p);
    drawMoon(p);
    [[20, 104, 190, 7], [180, 86, 150, 5], [250, 128, 170, 8], [430, 158, 190, 7], [500, 112, 150, 5], [455, 92, 90, 3]].forEach(([x, y, length, height]) => {
        drawCloud(p, x, y, length, height, '#3b4755');
    });
    const skyline = createWaves([10, 31], [7, 13]);
    drawDistrict(p, -8, 650, x => 196 + skyline(x), 360, FAR, { towers: 0.42, size: 0.8, litShare: 0.05 });
    drawMist(p, 226, 34, 0.75);
    drawDistrict(p, -12, 452, x => 212 + x / 30 + skyline(x + 90), 360, MIDDLE, { towers: 0.34, litShare: 0.22 });
    drawDistrict(p, 616, 650, () => 214, 360, MIDDLE, { litShare: 0.3 });
    drawCathedral(p, MOON.x, BRIDGE_TOP + 4);
    drawMist(p, 262, 36, 0.8);
    drawDistrict(p, -16, 385, x => 264 + x / 9 + skyline(x + 200) * 0.7, 360, NEAR, { towers: 0.24, size: 1.35, litShare: 0.3 });
    drawMist(p, 322, 34, 0.6, '#3f4a57');
    drawMist(p, 358, 26, 0.9, '#1a202a');
    const lantern = { x: wanderer - 13, y: feet - 15 };
    drawBridge(p, { x: lantern.x, y: feet });
    drawWanderer(p, wanderer, feet);
    drawLantern(p, lantern.x, lantern.y);
    p.save(path.join(OUT_DIR, 'city.png'));
}

// -------------------------------------------------------------------- controls

// Frames for CSS border-image: 16x16, of which the outer 5 pixels are the border
function drawFrame(name, { outline, light, base, dark, pressed = false }) {
    const p = new Picture(16, 16);
    p.rect(1, 0, 14, 16, outline);
    p.rect(0, 1, 16, 14, outline);
    p.rect(1, 1, 14, 14, base);
    const [top, bottom] = pressed ? [dark, light] : [light, dark];
    p.rect(1, 1, 14, 1, top);
    p.rect(1, 1, 1, 13, top);
    p.rect(1, pressed ? 14 : 13, 14, pressed ? 1 : 2, bottom);
    p.rect(14, 2, 1, 13, bottom);
    p.save(path.join(OUT_DIR, name));
}

// 24x24, of which the outer 8 pixels are the border: a black iron plate with a thin line of worn brass, and a stud in each
// corner. The inside is --iron of src/index.css, as texts lie on it
function drawPanel() {
    const p = new Picture(24, 24);
    p.rect(0, 0, 24, 24, '#050609');
    p.rect(1, 1, 22, 22, '#262a33');
    p.rect(1, 1, 22, 1, '#5b6474');
    p.rect(1, 1, 1, 22, '#434a58');
    p.rect(2, 22, 21, 1, '#16181e');
    p.rect(22, 2, 1, 21, '#16181e');
    p.rect(3, 3, 18, 18, '#050609');
    p.rect(4, 4, 16, 16, '#6b5a3e');
    p.rect(5, 5, 14, 14, '#050609');
    p.rect(6, 6, 12, 12, '#14161b');
    // The brass is worn off in places
    [[10, 4], [13, 19], [4, 11], [19, 14]].forEach(([x, y]) => p.set(x, y, '#3b3327'));
    [0, 17].forEach(x => [0, 17].forEach((y) => {
        p.rect(x + 1, y + 1, 5, 5, '#262a33');
        [[3, 0, 1], [2, 1, 3], [1, 2, 5], [0, 3, 7], [1, 4, 5], [2, 5, 3], [3, 6, 1]].forEach(([dx, dy, w]) => p.rect(x + dx, y + dy, w, 1, '#050609'));
        [[3, 1, 1], [2, 2, 3], [1, 3, 5], [2, 4, 3], [3, 5, 1]].forEach(([dx, dy, w]) => p.rect(x + dx, y + dy, w, 1, '#8a7148'));
        p.set(x + 3, y + 1, '#d3b27a');
        p.rect(x + 2, y + 2, 2, 1, '#d3b27a');
        p.set(x + 3, y + 3, '#4a3d29');
    }));
    p.save(path.join(OUT_DIR, 'panel.png'));
}

function drawFormMarks() {
    // Points right for a closed list of controls, down for a select
    const down = new Picture(7, 4);
    const right = new Picture(4, 7);
    for (let i = 0; i < 4; i++) {
        down.rect(i, i, 7 - 2 * i, 1, '#b8945c');
        right.rect(i, i, 1, 7 - 2 * i, '#dcb877');
    }
    down.save(path.join(OUT_DIR, 'arrow-down.png'));
    right.save(path.join(OUT_DIR, 'arrow-right.png'));
}

// ---------------------------------------------------------------- game

// Stamps rows of text, one character per pixel, at (left, top) with a one pixel outline around
// every filled pixel, so that it shows on light and dark. The outline needs a pixel of room on
// each side
function stampOutlined(p, left, top, shape, colors, outline) {
    const filled = (x, y) => shape[y]?.[x] in colors;
    for (let y = -1; y <= shape.length; y++) {
        for (let x = -1; x <= shape[0].length; x++) {
            if (filled(x, y)) {
                p.set(left + x + 1, top + y + 1, colors[shape[y][x]]);
            } else if ([[1, 0], [-1, 0], [0, 1], [0, -1]].some(([dx, dy]) => filled(x + dx, y + dy))) {
                p.set(left + x + 1, top + y + 1, outline);
            }
        }
    }
}

fs.mkdirSync(OUT_DIR, { recursive: true });
drawLandingScene();
drawPanel();
// Each base is a surface of src/index.css, with a text on it
const GOLD = { outline: '#050609', light: '#d3b27a', base: '#a8874f', dark: '#5f4a2a' };
const GREY = { outline: '#050609', light: '#6a7384', base: '#3c4250', dark: '#22262f' };
const RED = { outline: '#050609', light: '#a8443f', base: '#6e1f22', dark: '#3a1013' };
Object.entries({ gold: GOLD, stone: GREY, red: RED }).forEach(([name, colors]) => {
    drawFrame(`button-${name}.png`, colors);
    drawFrame(`button-${name}-pressed.png`, { ...colors, pressed: true });
});
drawFrame('button-disabled.png', { outline: '#050609', light: '#3c4250', base: '#262a33', dark: '#16181e' });
drawFrame('field.png', { outline: '#6b5a3e', light: '#2b303b', base: '#1d2028', dark: '#0c0d11', pressed: true });
drawFrame('field-disabled.png', { outline: '#3c4250', light: '#1d2028', base: '#14161b', dark: '#0c0d11', pressed: true });
drawFrame('plaque.png', { outline: '#050609', light: '#434a58', base: '#14161b', dark: '#0c0d11' });
drawFormMarks();
