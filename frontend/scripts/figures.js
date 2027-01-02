// The actors of the quest as small solid models, and the renderer that turns a model into a picture. So one model gives
// the pictures of all directions, with the light always from the same side. generate-quest-art.js puts them on the sheet.
//
// A model is a list of balls and limbs. Its places are [forward, right, up] in game pixels, from the point between its
// feet, where right is the right hand of the actor.
const { Picture } = require('./pixel-art');

const OUTLINE = '#0c0e13';
// The moon is behind the viewer's left shoulder: [right, towards the viewer, up] on the screen
const MOON = [-0.55, 0.3, 0.78];
const RIM = '#c4d2e4'; // of an edge that the moon hits
// From when on a surface turned to the moon by this much (the cosine) is lit, and has its plain colour
const LIT = 0.45;
const PLAIN = 0.05;

// The directions that are drawn, as the turn from looking at the viewer to looking to the right, and on to the back
const DEGREES = { Down: 0, DownSide: 45, Side: 90, UpSide: 135, Up: 180 };

// A ball with a radius for each axis. Of both shapes, cut(place) leaves out a part, and paint(place) may name another
// material for a place
const ball = (material, middle, radii, extra) => ({ material, middle, radii, ...extra });
// A round limb from one place to another, with the radius at each end
const limb = (material, from, to, fromRadius, toRadius = fromRadius, extra) => ({ material, from, to, fromRadius, toRadius, ...extra });

// Where the surface next to a place inside of a shape looks, or null for a place outside of it
function surfaceAt({ middle, radii, from, to, fromRadius, toRadius }, [f, r, u]) {
    if (radii) {
        const [x, y, z] = [(f - middle[0]) / radii[0], (r - middle[1]) / radii[1], (u - middle[2]) / radii[2]];
        return x * x + y * y + z * z > 1 ? null : [x / radii[0], y / radii[1], z / radii[2]];
    }
    const [wayF, wayR, wayU] = [to[0] - from[0], to[1] - from[1], to[2] - from[2]];
    const [x, y, z] = [f - from[0], r - from[1], u - from[2]];
    const share = Math.max(0, Math.min(1, (x * wayF + y * wayR + z * wayU) / (wayF * wayF + wayR * wayR + wayU * wayU)));
    const out = [x - share * wayF, y - share * wayR, z - share * wayU];
    const radius = fromRadius + (toRadius - fromRadius) * share;
    return out[0] * out[0] + out[1] * out[1] + out[2] * out[2] > radius * radius ? null : out;
}

// Renders a model into a picture of width by height, whose place [0, 0, 0] is in the middle and up px over the lower edge.
// scale is how many pixels a unit of the model gets. pitch turns it head over heels, around that place. materials has
// { lit, plain, dark } for each name, or { glow } for one that has the same colour in any light. Returns { base, tint }: the
// pixels of materials with isTint, which the client gives the colour of a player, are in a picture of their own
function render(model, materials, { width, height, up, pose, scale = 1, pitch = 0 }) {
    const turn = DEGREES[pose] * Math.PI / 180;
    const [cos, sin] = [Math.cos(turn), Math.sin(turn)];
    const [cosPitch, sinPitch] = [Math.cos(pitch), Math.sin(pitch)];
    // From [right, towards the viewer, up] on the screen to [forward, right, up] in the model
    const toModel = (place) => {
        const [x, near, z] = place.map(value => value / scale);
        const [f, r] = [cos * near + sin * x, sin * near - cos * x];
        return [cosPitch * f - sinPitch * z, r, sinPitch * f + cosPitch * z];
    };
    const moon = toModel(MOON.map(value => value * scale));
    const reach = Math.max(width, height) * 0.75;

    // The nearest surface at each pixel. A way over the ground to the viewer is half as long on the screen
    const lookAt = (column, row) => {
        for (let near = reach; near > -reach; near -= 0.25) {
            const place = toModel([column + 0.5 - width / 2, near, near / 2 + height - up - row - 0.5]);
            let hit = null;
            for (const shape of model) {
                const out = surfaceAt(shape, place);
                if (out && !shape.cut?.(place)) hit = { out, material: shape.paint?.(place) ?? shape.material };
            }
            if (!hit) continue;
            const light = hit.out.reduce((sum, value, i) => sum + value * moon[i], 0) / (Math.hypot(...hit.out) || 1);
            return { near, light, material: hit.material };
        }
        return null;
    };
    const seen = Array.from({ length: height }, (_, row) => Array.from({ length: width }, (_, column) => lookAt(column, row)));

    const [base, tint, outlined] = Array.from({ length: 3 }, () => new Picture(width, height));
    seen.forEach((line, row) => line.forEach((hit, column) => {
        if (!hit) return;
        outlined.set(column, row, OUTLINE);
        const { lit, plain, dark, glow, isTint } = materials[hit.material];
        const [above, left, ...others] = [[0, -1], [-1, 0], [0, 1], [1, 0]].map(([x, y]) => seen[row + y]?.[column + x]);
        // Beside something that is much nearer it is in shade
        const isShaded = [above, left, ...others].some(other => other && other.near - hit.near > 2.6);
        const isRim = !glow && !isShaded && (!above || !left) && hit.light > 0.3;
        const color = isRim ? RIM : isShaded || hit.light <= PLAIN ? dark : hit.light > LIT ? lit : plain;
        (isTint && !isRim ? tint : base).set(column, row, glow ?? color);
    }));
    outlined.outline(OUTLINE);
    for (let row = 0; row < height; row++) for (let column = 0; column < width; column++) {
        if (outlined.isSet(column, row) && !seen[row][column]) base.set(column, row, OUTLINE);
    }
    return { base, tint };
}

// ------------------------------------------------------------------- figures

const cloth = (lit, plain, dark) => ({ lit, plain, dark });
const BONE = cloth('#e8e0cb', '#b9ae95', '#6f6656');
const RAGS = cloth('#8f8778', '#5d564c', '#322e2a');
const IRON = cloth('#b4bac2', '#7d7f86', '#3f4148');
const RUST = cloth('#b98562', '#7f523b', '#452c22');

// Leaves out what hangs below a height, with a ragged hem
const ragged = (height, depth) => ([f, r, u]) => u < height + depth * Math.abs(Math.sin(4.3 * Math.atan2(r, f) + 0.7));

// Both legs in a step: one is forward and the other back, and up a little
function legs(material, foot, { step, hip = 11, apart = 3, reach = 3, radius = 1.9 }) {
    return [1, -1].flatMap((side) => {
        const forward = side * (step ? -1 : 1) * reach;
        const lift = forward < 0 ? 1 : 0;
        return [
            limb(material, [0, side * apart, hip], [forward * 0.6, side * apart, 4 + lift], radius, radius * 0.9),
            limb(foot, [forward * 0.6, side * apart, 4 + lift], [forward, side * apart, 1.6 + lift], radius),
            ball(foot, [forward + 1.2, side * apart, 1.5 + lift], [2.8, 1.9, 1.5]),
        ];
    });
}

// Both arms, which swing against the legs around where the hands are at rest
function arms(sleeve, hand, { step, shoulder, at, radius = 1.8, swing = 1.5 }) {
    return [1, -1].flatMap((side) => {
        const end = [at[0] + side * (step ? 1 : -1) * swing, side * at[1], at[2]];
        const elbow = [(shoulder[0] + end[0]) / 2 - 1, side * (Math.max(shoulder[1], at[1]) + 0.6), (shoulder[2] + end[2]) / 2];
        return [
            limb(sleeve, [shoulder[0], side * shoulder[1], shoulder[2]], elbow, radius * 1.15, radius),
            limb(sleeve, elbow, end, radius, radius * 0.9),
            ball(hand, end, [radius, radius, radius]),
        ];
    });
}

const eyes = (forward, apart, up, size = 0.9) => [1, -1].map(side => ball('eye', [forward, side * apart, up], [size, size, size]));

// A hunter in a long coat with a short cape, and a hat with a wide brim. What has the colour of its player is grey
const HERO = {
    coat: { ...cloth('#ffffff', '#c6c6c6', '#777777'), isTint: true },
    hat: cloth('#958a80', '#4d4542', '#292527'),
    band: cloth('#d8cdb4', '#a3977e', '#5f5748'),
    skin: cloth('#ecc9a8', '#bd9276', '#6d5148'),
    mask: cloth('#6b6570', '#3f3b45', '#25232b'),
    leather: cloth('#a88664', '#5d4634', '#33271f'),
    eye: { glow: '#12141a' },
};
const heroModel = (step) => [
    ...legs('leather', 'leather', { step }),
    // The coat is open in front, below the belt
    limb('coat', [0, 0, 19], [-0.6, 0, 7], 4.9, 6.6, { cut: ([f, r, u]) => u < 5.5 || (f > 1 && Math.abs(r) < 1.5 && u < 10) }),
    ball('leather', [0, 0, 12.5], [5.9, 5.9, 1.1]),
    ball('coat', [-0.4, 0, 18.5], [6.1, 7.4, 3.6]),
    ...arms('coat', 'leather', { step, shoulder: [0, 6, 18], at: [3, 7, 11] }),
    ball('mask', [0.4, 0, 21.8], [4.4, 4.8, 2]),
    ball('skin', [0.8, 0, 24.6], [4.3, 4.3, 4.3], { paint: ([f, , u]) => (f > 1 && u < 22.8 ? 'mask' : null) }),
    ...eyes(4.4, 1.7, 24.4),
    ball('hat', [-1, 0, 27.8], [7.2, 7.4, 1.2]),
    limb('hat', [-0.6, 0, 28], [-1, 0, 29.6], 4.1, 3, { paint: ([, , u]) => (u < 29.8 ? 'band' : null) }),
];
// Curled up, around its own middle
const HERO_ROLLED = [
    ball('coat', [-1, 0, 0], [9.6, 8, 9.6]),
    ball('leather', [-1, 0, 0], [9.9, 1.1, 9.9]),
    ball('hat', [4.5, 0, 6.6], [5.4, 6.4, 4]),
    ball('skin', [7.2, 0, 3.4], [3.2, 3.8, 3]),
    ...[1, -1].flatMap(side => [
        ball('leather', [7.4, side * 3.6, -3], [3, 2.6, 3.4]),
        ball('leather', [2.4, side * 4, -8.2], [4, 2.4, 2.4]),
    ]),
];

// Bare bones, bent forward, with a rag around the hips
const SKELETON = { bone: BONE, gap: { glow: '#1b1716' }, rag: cloth('#94605a', '#6a3634', '#3a2021'), eye: { glow: '#e2503c' } };
const skeletonModel = (step) => [
    ...legs('bone', 'bone', { step, radius: 1.3, reach: 3.4 }),
    ball('bone', [-0.6, 0, 11.5], [3.4, 4.2, 2]),
    limb('rag', [-0.6, 0, 11], [-0.4, 0, 7.5], 4, 4.6, { cut: ragged(5.5, 4) }),
    limb('bone', [-1.6, 0, 12], [0, 0, 17], 1.4),
    // Ribs, with the dark between them
    ball('bone', [0.6, 0, 16.6], [4, 5.4, 4.3], { paint: ([, , u]) => (Math.floor(u * 0.8) % 2 ? 'gap' : null) }),
    ...arms('bone', 'bone', { step, shoulder: [0.6, 6, 19.4], at: [4, 7.4, 11], radius: 1.3, swing: 2 }),
    ball('bone', [2.4, 0, 25], [4.9, 4.6, 4.7]),
    ball('bone', [5, 0, 21.8], [2.6, 2.9, 2.2], { paint: ([f, r]) => (f > 5.6 && Math.floor(Math.abs(r) * 1.2) % 2 ? 'gap' : null) }),
    ...[1, -1].map(side => ball('gap', [6, side * 2, 24.8], [1.9, 1.4, 1.5])),
    ...eyes(7, 2, 24.6),
];

// A long thin body in moss-coloured rags, with a pointed hood and a quiver on its back
const ARCHER = {
    rag: cloth('#a3ab98', '#5f6a5c', '#333b33'),
    dark: { glow: '#141a1a' },
    bone: BONE,
    leather: cloth('#a3825f', '#694c35', '#38291f'),
    eye: { glow: '#ffb13d' },
};
const archerModel = (step) => [
    ...legs('leather', 'leather', { step, radius: 1.4 }),
    limb('rag', [0, 0, 18.5], [-0.4, 0, 8], 3.9, 5.2, { cut: ragged(4.5, 5) }),
    ball('leather', [0, 0, 12.4], [4.8, 4.8, 0.9]),
    ball('rag', [-0.2, 0, 19], [4.6, 5.8, 2.6]),
    limb('leather', [-5, -1.5, 12], [-5, 2.5, 21], 1.8),
    ...[2, 3.2, 4.4].map((r, i) => limb('bone', [-5.4 + i * 0.5, r - 0.6, 21], [-5.6 + i * 0.5, r, 25], 0.7)),
    ...arms('rag', 'bone', { step, shoulder: [0, 5, 18.6], at: [4, 6, 11.6], radius: 1.4 }),
    ball('rag', [0, 0, 24.6], [4.9, 4.7, 4.9]),
    limb('rag', [-1.4, 0, 27.4], [-5, 0, 29], 3, 0.8),
    ball('dark', [2.8, 0, 24], [2.8, 3.2, 3.4]),
    ball('bone', [4, 0, 22], [1.9, 1.7, 1.7]),
    ...eyes(4.7, 1.5, 24.6),
];

// A beast that walks upright: shaggy, with a snout, ears and a red scarf
const MARAUDER = {
    fur: cloth('#a58c7c', '#6a5349', '#372a27'),
    scarf: cloth('#dd6a55', '#9d3330', '#521d21'),
    leather: RUST,
    claw: BONE,
    eye: { glow: '#ffe9a0' },
};
const shaggy = ([f, r, u]) => Math.sin(5.1 * Math.atan2(r, f) + 0.9 * u) > 0.86;
const marauderModel = (step) => [
    ...legs('fur', 'claw', { step, hip: 10, apart: 3.4, radius: 2.3, reach: 3.4 }),
    limb('leather', [-0.8, 0, 13], [-0.4, 0, 8.4], 5.2, 5.6, { cut: ragged(6, 4) }),
    ball('fur', [0, 0, 16.4], [5.6, 7.4, 5], { cut: shaggy }),
    ball('scarf', [1, 0, 19.8], [5.4, 5.8, 2.2]),
    limb('scarf', [-4, 2, 20], [-6.4, 3, 12], 1.6, 2),
    ...arms('fur', 'claw', { step, shoulder: [0.6, 7, 18.2], at: [4, 8.4, 9.6], radius: 2, swing: 2 }),
    ball('fur', [2, 0, 24.2], [4.7, 4.8, 4.2]),
    limb('fur', [4.6, 0, 22.8], [8, 0, 21.8], 2.4, 1.7),
    ball('claw', [9.2, 0, 21], [1, 1.5, 0.9]),
    ...[1, -1].map(side => limb('fur', [0.4, side * 3, 27], [-1.2, side * 4.6, 29.8], 1.7, 0.6)),
    ...eyes(5.5, 2.2, 25.2),
];

// A stalker under a violet hood, with a mask of bone and two short antlers
const HUNTER = {
    cloak: cloth('#a99bca', '#675a88', '#363049'),
    bone: BONE,
    dark: { glow: '#15111f' },
    leather: cloth('#a08a63', '#66553a', '#372e22'),
    eye: { glow: '#8df0ff' },
};
const hunterModel = (step) => [
    ...legs('leather', 'leather', { step, radius: 1.5 }),
    limb('cloak', [0, 0, 19], [-1.4, 0, 6], 4.4, 6.8, { cut: (place) => ragged(3, 4)(place) || (place[0] > 1.5 && Math.abs(place[1]) < 2 && place[2] < 13) }),
    ball('leather', [0.2, 0, 14], [4.7, 4.7, 4]),
    ball('cloak', [-0.4, 0, 19.2], [5.4, 6.6, 2.8]),
    ...arms('cloak', 'leather', { step, shoulder: [0, 5.6, 18.6], at: [4, 6.4, 11.6], radius: 1.6 }),
    ball('cloak', [-0.4, 0, 24.6], [5.2, 5, 5]),
    ball('dark', [2.4, 0, 24], [2.9, 3.6, 3.6]),
    ball('bone', [3.4, 0, 23.6], [2.5, 2.6, 3.8]),
    ...[1, -1].flatMap(side => [
        limb('bone', [1.6, side * 2.6, 27.6], [0.4, side * 5.4, 29.4], 1),
        limb('bone', [0.8, side * 4.6, 29], [2.4, side * 6, 30], 0.8),
    ]),
    ...eyes(5.1, 1.3, 24.4),
];

// A knight long dead, in a rusted helmet with a slit and a torn blue coat
const SHIELDBEARER = {
    iron: IRON,
    rust: RUST,
    coat: cloth('#95a8c8', '#54698f', '#2b3750'),
    dark: { glow: '#0f1218' },
    eye: { glow: '#ffd052' },
};
const shieldbearerModel = (step) => [
    ...legs('iron', 'rust', { step, apart: 3.2, radius: 2.1 }),
    limb('coat', [0, 0, 18], [-0.2, 0, 7.4], 5, 6.4, { cut: ragged(4.6, 4) }),
    ball('rust', [0, 0, 12.6], [6, 6, 1]),
    ball('iron', [0, 0, 17.8], [5.2, 6.4, 3.6]),
    ...[1, -1].map(side => ball('rust', [0, side * 6.8, 19.4], [3, 2.8, 2.6])),
    ...arms('iron', 'rust', { step, shoulder: [0, 7, 18.4], at: [3.6, 7.6, 11] }),
    limb('iron', [0.4, 0, 23], [0.2, 0, 26.6], 4.6, 4.2, {
        paint: ([f, r, u]) => (f > 2 && Math.abs(u - 24.6) < 0.9 ? 'dark' : Math.abs(r) < 0.8 || u > 29.6 ? 'rust' : null),
    }),
    limb('rust', [-1, 0, 29.6], [-3, 0, 30.6], 1.2, 0.8),
    ...eyes(4.5, 1.7, 24.6, 0.9),
];

// Larger than all others: a horned beast with a hump, half of its hide gone from its ribs. For its charge it lowers its head
const BRUTE = {
    hide: cloth('#b48c7d', '#74504a', '#3e2729'),
    bone: BONE,
    gap: { glow: '#2a1514' },
    rag: RAGS,
    mouth: { glow: '#5d1a1a' },
    eye: { glow: '#ffd052' },
};
function bruteModel(step, isLow) {
    const head = isLow ? [10, 0, 19] : [5, 0, 31];
    const chest = isLow ? [2, 0, 21] : [0, 0, 24];
    const onHead = (f, r, u) => [head[0] + f, r, head[2] + u];
    return [
        ...legs('hide', 'bone', { step, hip: 15, apart: 5.6, radius: 3.6, reach: 4 }),
        limb('rag', [-1, 0, 16], [-0.6, 0, 11], 7.6, 8.2, { cut: ragged(7, 6) }),
        ball('hide', chest, [8.8, 11.4, 9], {
            paint: ([f, r, u]) => (f > chest[0] + 1 && r > 1 && Math.abs(u - chest[2] + 1) < 5 ? (Math.floor(u * 0.62) % 2 ? 'gap' : 'bone') : null),
        }),
        ball('hide', [chest[0] - 4, 0, chest[2] + 5], [6.6, 8.6, 5.6]),
        ...[-3, 0, 3].map(i => limb('bone', [chest[0] - 8 + Math.abs(i) * 0.3, i * 1.6, chest[2] + 7], [chest[0] - 11, i * 1.9, chest[2] + 11], 1.2, 0.5)),
        ...arms('hide', 'bone', { step, shoulder: [chest[0] + 1, 11, chest[2] + 3], at: [6, 13, 13], radius: 3.4, swing: 2.5 }),
        ball('hide', head, [5.8, 5.6, 5.6]),
        limb('hide', onHead(3.6, 0, -2), onHead(7, 0, -3), 3.8, 3),
        ball('mouth', onHead(7.6, 0, -4.6), [2.6, 2.6, 1]),
        ...[1, -1].flatMap(side => [
            ball('bone', onHead(9, side * 1.7, -3.8), [0.8, 0.8, 1.4]),
            limb('bone', onHead(0, side * 5, 2), onHead(1, side * 9.4, isLow ? 4.4 : 2.6), 2, 1.6),
            limb('bone', onHead(1, side * 9.4, isLow ? 4.4 : 2.6), onHead(isLow ? 7 : 4.4, side * 10.4, isLow ? 6 : 5.8), 1.6, 0.6),
        ]),
        ...eyes(head[0] + 4.9, 2.7, head[2] + 1.4, 1.2),
    ];
}

// The largest of all: a gaunt knight in blackened steel, with a plume on its tall helmet and a torn cape the red of dried
// blood. For its charge it bends forward
const WARDEN = {
    steel: cloth('#a9b3c0', '#69717f', '#2f3540'),
    brass: cloth('#d9b878', '#96733c', '#4f3b20'),
    cape: cloth('#bb7a6e', '#7d2f30', '#3f191e'),
    dark: { glow: '#0f1218' },
    eye: { glow: '#a4f2ea' },
};
function wardenModel(step, isLow) {
    const head = isLow ? [13, 0, 29] : [2, 0, 41];
    const chest = isLow ? [5, 0, 25] : [0, 0, 29];
    const onHead = (f, r, u) => [head[0] + f, r, head[2] + u];
    const onChest = (f, r, u) => [chest[0] + f, r, chest[2] + u];
    return [
        ...legs('steel', 'steel', { step, hip: 19, apart: 5.4, radius: 3.5, reach: 4.4 }),
        ...[1, -1].map(side => ball('brass', [1.4 + side * (step ? -2.4 : 2.4), side * 5.4, 9.4], [3.4, 3.4, 2])),
        limb('cape', [0, 0, 19], [-0.6, 0, 12], 7.4, 8.8, { cut: ragged(8, 5) }),
        // The cape, which hangs from the shoulders behind the legs
        limb('cape', onChest(-4, 0, 6), [-9, 0, 9], 8, 11.6, { cut: (place) => ragged(3, 6)(place) || place[0] > -3 }),
        ball('steel', chest, [8.4, 10.6, 9.4], {
            paint: ([f, r, u]) => (f > chest[0] + 2 && u < chest[2] - 5 && Math.floor(u * 0.7) % 2 ? 'dark' : f > chest[0] + 2 && (Math.abs(r) < 0.8 || Math.abs(u - chest[2] + 4) < 0.8) ? 'brass' : null),
        }),
        ball('brass', [chest[0] * 0.3, 0, 19.4], [8.6, 8.8, 1.5]),
        ...arms('steel', 'brass', { step, shoulder: onChest(0, 11.6, 4), at: [chest[0] + 7, 12.8, 18], radius: 2.9, swing: 2.4 }),
        ...[1, -1].flatMap(side => [
            ball('steel', onChest(0, side * 11.6, 6), [5.8, 5.2, 4.6], { paint: ([, , u]) => (u < chest[2] + 4.4 ? 'brass' : null) }),
            limb('steel', onChest(0, side * 13.4, 9), onChest(-1, side * 16, 13), 1.7, 0.5),
        ]),
        ball('steel', onHead(-1, 0, -5), [5, 5.4, 2.6]),
        limb('steel', onHead(0, 0, -1), onHead(-0.6, 0, 4.4), 5.2, 4.4, {
            paint: ([f, r, u]) => {
                if (f > head[0] + 1.6 && Math.abs(u - head[2] - 1) < 1.2) return 'dark';
                if (f > head[0] + 1.6 && u < head[2] - 0.2 && Math.abs(r) > 1 && Math.floor(Math.abs(r) * 0.9) % 2) return 'dark';
                return Math.abs(r) < 0.9 ? 'brass' : null;
            },
        }),
        limb('cape', onHead(1, 0, 8.6), onHead(-4.4, 0, 9), 1.3, 2),
        limb('cape', onHead(-4.4, 0, 9), onHead(-9, 0, 2), 2, 1.2),
        ...eyes(head[0] + 4.7, 1.9, head[2] + 1, 0.9),
    ];
}

// As large as the Warden: a drowned woman in the habit and the veil of her order, swollen and green, hung with weeds, with a
// pale face. For her charge she bends forward
const OSK = {
    habit: cloth('#8fb0a4', '#4c6a64', '#263a3a'),
    veil: cloth('#d5ded2', '#93a69b', '#51635d'),
    weed: cloth('#9db36a', '#5f7440', '#333f26'),
    skin: cloth('#dfe8dc', '#a9bbb0', '#62736c'),
    brass: cloth('#d9b878', '#96733c', '#4f3b20'),
    dark: { glow: '#10191a' },
    eye: { glow: '#d8ff9a' },
};
function oskModel(step, isLow) {
    const head = isLow ? [14, 0, 35] : [3, 0, 42];
    const chest = isLow ? [5, 0, 27] : [0, 0, 29];
    const onHead = (f, r, u) => [head[0] + f, r, head[2] + u];
    const onChest = (f, r, u) => [chest[0] + f, r, chest[2] + u];
    const swing = step ? 1 : -1;
    return [
        // Her feet show under the hem as she walks
        ...[1, -1].map(side => ball('skin', [4 + side * swing * 4, side * 5, 2], [4, 2.8, 2])),
        limb('habit', [chest[0] * 0.5, 0, 22], [-1, 0, 5], 10, 13.4, {
            cut: ragged(2.4, 3), paint: ([f, r, u]) => (u < 12 && Math.sin(5 * Math.atan2(r, f) + swing) > 0.55 ? 'weed' : null),
        }),
        ball('habit', chest, [10.6, 13, 10.4]),
        ball('brass', [chest[0] * 0.6, 0, 20], [11, 11.6, 1.5]),
        ...arms('habit', 'skin', { step, shoulder: onChest(0, 12.4, 4), at: [chest[0] + 7, 13.6, 18], radius: 3.6, swing: 2 }),
        // The veil, over her shoulders and down her back
        limb('veil', onHead(-2, 0, 2), onChest(-5, 0, 1), 6.4, 10.4, { cut: (place) => place[0] > head[0] - 0.5 || ragged(chest[2] - 8, 6)(place) }),
        ball('veil', onChest(0, 0, 9), [8.6, 11, 3.6]),
        ball('skin', onHead(0.6, 0, 0), [5.4, 5.2, 6]),
        ball('veil', onHead(-0.8, 0, 1.6), [6.2, 6.4, 6.8], { cut: ([f, r, u]) => f > head[0] + 1 && Math.abs(r) < 4.4 && u < head[2] + 4 }),
        // Weeds that hang over her, and a pectoral bell
        ...[-7, 5, 9].map((r, i) => limb('weed', onChest(5, r, 8), onChest(9 - i, r * 1.1, -4 - i), 1.5, 0.8)),
        ball('brass', onChest(10.4, 0, -1), [1.8, 2, 2.2]),
        ...[1, -1].map(side => ball('dark', onHead(5, side * 2.2, 0.8), [1.5, 1.5, 1.7])),
        ball('dark', onHead(5.4, 0, -3.4), [1.1, 1.6, 1.2]),
        ...eyes(head[0] + 6, 2.2, head[2] + 0.8, 0.9),
    ];
}

// Who keeps the fire: in a long dress and a shawl the colour of embers, with grey hair under a scarf and a poker in her hand
const MAREN = {
    dress: cloth('#a98a86', '#6f5358', '#3b2c33'),
    shawl: cloth('#f0a86a', '#b8683e', '#5f3426'),
    apron: cloth('#e2d6bd', '#b0a288', '#665c4d'),
    hair: cloth('#dcd8d2', '#a7a29d', '#615d5c'),
    skin: cloth('#ecc9a8', '#bd9276', '#6d5148'),
    iron: IRON,
    ember: { glow: '#ffb13d' },
    eye: { glow: '#12141a' },
};
const MAREN_MODEL = [
    limb('dress', [0, 0, 18], [0, 0, 4], 4.4, 7.4, {
        cut: ([, , u]) => u < 0, paint: ([f, r, u]) => (f > 1 && Math.abs(r) < 3 && u < 13 && u > 3 ? 'apron' : null),
    }),
    ...arms('shawl', 'skin', { step: 0, shoulder: [0, 5.6, 18], at: [4, 6.6, 12], swing: 0 }),
    ball('shawl', [-0.2, 0, 18.4], [5.6, 7, 4.2]),
    limb('shawl', [4, 0, 17], [5, 1, 12], 2, 0.8),
    ball('skin', [0.8, 0, 24.6], [4.1, 4.2, 4.3]),
    ball('hair', [0.4, 0, 26], [4.4, 4.6, 3.6], { cut: ([f, r, u]) => f > 1.5 && Math.abs(r) < 3 && u < 27 }),
    ball('shawl', [-0.8, 0, 26.2], [4.9, 4.9, 4.4], { cut: ([f]) => f > 1 }),
    ...eyes(4.5, 1.7, 24.4),
    limb('iron', [5, -7.6, 1.4], [3.6, -6.6, 20], 0.8),
    ball('ember', [5.2, -7.8, 1.2], [1.3, 1.3, 1.3]),
];

// The gravedigger: broad, with a beard, a flat cap and a spade that he leans on
const TOBB = {
    coat: cloth('#8fa08a', '#566352', '#2f382f'),
    vest: cloth('#a98b66', '#6e553c', '#3b2e24'),
    boot: cloth('#7d6a58', '#4c4038', '#2a2422'),
    cap: cloth('#a08f83', '#5f534d', '#332d2c'),
    beard: cloth('#d9c6a5', '#a08a68', '#5c4d3c'),
    skin: cloth('#e6bd9a', '#b3866a', '#664a3f'),
    wood: RUST,
    iron: IRON,
    eye: { glow: '#12141a' },
};
const TOBB_MODEL = [
    ...legs('boot', 'boot', { step: 0, apart: 3.4, reach: 0.6, radius: 2.3 }),
    limb('coat', [0, 0, 18], [0, 0, 8], 6, 7, {
        cut: ([, , u]) => u < 6, paint: ([f, r]) => (f > 2 && Math.abs(r) < 2.6 ? 'vest' : null),
    }),
    ball('coat', [-0.2, 0, 18], [6.2, 8.2, 4.2]),
    ...arms('coat', 'skin', { step: 0, shoulder: [0, 7.4, 18], at: [4.4, 8, 13.4], swing: 0, radius: 2.1 }),
    ball('skin', [0.8, 0, 24.4], [4.4, 4.6, 4.3]),
    ball('beard', [2.6, 0, 21.8], [3.4, 3.8, 3.4]),
    ball('skin', [5, 0, 24], [1.2, 1.1, 1.1]),
    ...eyes(4.7, 1.9, 25.2),
    ball('cap', [0.4, 0, 27.8], [5.4, 5.2, 2.2]),
    ball('cap', [4.4, 0, 27], [2.8, 4, 0.9]),
    limb('wood', [5, -8.6, 7], [4.4, -8.6, 24], 0.9),
    limb('wood', [4.4, -6.8, 24.4], [4.4, -10.4, 24.4], 0.9),
    ball('iron', [5.2, -8.6, 4.4], [0.9, 3.2, 4.4]),
];

// A man on his rope, who has hung there for long: pale, bent at the neck, with a smile. His gallows are a part of him
const HANGED_MAN = {
    wood: cloth('#a58a70', '#67523f', '#372c25'),
    rope: cloth('#e2cf9f', '#b09a68', '#665736'),
    shirt: cloth('#dcd6c6', '#a69f8e', '#5f594f'),
    trousers: cloth('#8c8fa0', '#565969', '#2f313d'),
    skin: cloth('#c9d3bd', '#98a48f', '#566054'),
    hair: cloth('#9a7a5c', '#5f4938', '#33271f'),
    mouth: { glow: '#3b1d1d' },
    eye: { glow: '#12141a' },
};
const HANGED_MAN_MODEL = [
    limb('wood', [-2, 19, 0], [-2, 19, 63], 2.3),
    limb('wood', [-2, 24, 1], [-2, 14, 1], 2),
    limb('wood', [-2, 21, 62], [-2, -5, 62], 2.2),
    limb('wood', [-2, 19, 48], [-2, 7, 61], 1.6),
    limb('rope', [-0.6, 0, 61], [-0.6, 0, 41], 0.9),
    ball('rope', [0, 0, 40], [3, 3, 1.3]),
    ...[1, -1].flatMap(side => [
        limb('trousers', [0, side * 2.4, 23], [0.4, side * 2.2, 13], 2.4, 1.9),
        limb('skin', [0.4, side * 2.2, 13], [1.8, side * 2.4, 9.4], 1.6, 1.3),
        limb('shirt', [0, side * 5.6, 36], [-0.4, side * 7, 28], 2.1, 1.8),
        limb('skin', [-0.4, side * 7, 28], [0.4, side * 6.6, 23], 1.5, 1.4),
    ]),
    limb('shirt', [0, 0, 35], [0, 0, 25], 5.2, 4.8, { cut: ragged(21, 3) }),
    ball('shirt', [0, 0, 35.6], [4.6, 6.4, 3.2]),
    // His head lies on his shoulder
    ball('skin', [1.4, -2, 43.6], [4.2, 4.3, 4.4]),
    ball('hair', [0, -2.4, 45.6], [4.5, 4.7, 3.6], { cut: ([f, , u]) => f > 2 && u < 46 }),
    ball('eye', [5.2, -4, 44.2], [0.9, 0.9, 0.9]),
    ball('eye', [5.2, -0.6, 43.2], [0.9, 0.9, 0.9]),
    ...[[-3.6, 41.7], [-2.6, 41], [-1.6, 40.9], [-0.6, 41.1]].map(([r, u]) => ball('mouth', [4.9, r, u], [0.9, 0.8, 0.6])),
];

// The smith: bare arms, a leather apron over a grey dress, red hair in a knot, and a hammer
const ILSE = {
    dress: cloth('#93a0ae', '#5b6673', '#323942'),
    apron: cloth('#a87a54', '#6f4c33', '#3d2a1e'),
    hair: cloth('#d0774a', '#96492d', '#542a20'),
    skin: cloth('#ecc9a8', '#bd9276', '#6d5148'),
    wood: RUST,
    iron: IRON,
    eye: { glow: '#12141a' },
};
const ILSE_MODEL = [
    limb('dress', [0, 0, 18], [0, 0, 4], 4.8, 7, {
        cut: ([, , u]) => u < 0, paint: ([f, r, u]) => (f > 1 && Math.abs(r) < 4.4 && u > 3 ? 'apron' : null),
    }),
    ball('dress', [-0.2, 0, 18.2], [5, 6.8, 4], { paint: ([f, r]) => (f > 2 && Math.abs(r) < 3 ? 'apron' : null) }),
    ...arms('skin', 'skin', { step: 0, shoulder: [0, 6.6, 18], at: [4.4, 7.4, 12.6], swing: 0, radius: 2 }),
    ball('skin', [0.8, 0, 24.6], [4.1, 4.2, 4.3]),
    ball('hair', [0, 0, 26], [4.5, 4.7, 3.8], { cut: ([f, r, u]) => f > 1.5 && Math.abs(r) < 3.2 && u < 27.4 }),
    ball('hair', [-1.4, 0, 30.2], [2.3, 2.3, 2]),
    ...eyes(4.5, 1.7, 24.4),
    limb('wood', [5, -7.6, 12], [5, -8.4, 3.6], 0.9),
    limb('iron', [5, -5.6, 3.4], [5, -11, 3.4], 2.1),
];

// The peddler: thin, in a patched coat of many colours and a tall hat that leans, with his hands held out
const PEDDLER = {
    coat: cloth('#8fb0a8', '#4f746d', '#2c403f'),
    patch: cloth('#e0b45c', '#a57a31', '#5c431f'),
    hat: cloth('#a884ae', '#69496f', '#3a293f'),
    band: cloth('#e0b45c', '#a57a31', '#5c431f'),
    boot: cloth('#7d6a58', '#4c4038', '#2a2422'),
    moustache: cloth('#b0a493', '#756a5d', '#433c35'),
    skin: cloth('#ecc9a8', '#bd9276', '#6d5148'),
    eye: { glow: '#12141a' },
};
const PEDDLER_MODEL = [
    ...legs('boot', 'boot', { step: 0, apart: 2.8, reach: 0.6, radius: 1.8 }),
    limb('coat', [0, 0, 18], [0, 0, 7], 4.4, 6.2, {
        cut: ([, , u]) => u < 4.6,
        paint: ([, r, u]) => ((r > 1.4 && r < 4.4 && u > 9 && u < 12.4) || (r < -2 && u > 5.4 && u < 8.4) ? 'patch' : null),
    }),
    ball('coat', [-0.2, 0, 18], [4.6, 6, 3.6]),
    ...[1, -1].flatMap(side => [
        limb('coat', [0, side * 5.6, 18.4], [1.4, side * 9.4, 14.4], 2, 1.8),
        limb('coat', [1.4, side * 9.4, 14.4], [4, side * 12, 18], 1.8, 1.6),
        ball('skin', [4.6, side * 12.8, 19.4], [1.7, 1.7, 1.7]),
    ]),
    ball('skin', [0.8, 0, 23.8], [3.8, 3.8, 4.2]),
    ball('skin', [4.8, 0, 23.4], [1.3, 1, 1]),
    ...[1, -1].map(side => limb('moustache', [4.4, side * 0.6, 21.8], [3.6, side * 3.6, 22.4], 1, 0.6)),
    ...eyes(4.3, 1.7, 24.8),
    ball('hat', [0.4, 0, 27], [5.8, 6, 1.2]),
    limb('hat', [0.2, 0, 28], [-0.6, -1.8, 33.4], 3.6, 3, { paint: ([, , u]) => (u < 29.6 ? 'band' : null) }),
];

// His cart, on its side: the bed stands up, one wheel is still on it and the other lies in front, among pots and a ribbon
const CART = {
    wood: cloth('#b48a62', '#775638', '#402d20'),
    pale: cloth('#d0ab7c', '#94704a', '#523c29'),
    iron: IRON,
    cloth: cloth('#e2d6bd', '#b0a288', '#665c4d'),
    pot: cloth('#cf8660', '#964f36', '#532c22'),
    ribbon: cloth('#e0708a', '#a23c56', '#5a2433'),
};
// What is left out of a disc for it to be a wheel: all but the rim, the hub and six spokes. x and y are from its middle
const isBetweenSpokes = (x, y, radius) => {
    const off = Math.hypot(x, y);
    return off < radius * 0.72 && off > radius * 0.24 && Math.abs(Math.sin(3 * Math.atan2(y, x))) * off > 1.9;
};
const CART_MODEL = [
    ...[3, 7.4, 11.8, 16.2, 20.6].map((u, i) => limb(i % 2 ? 'pale' : 'wood', [-13, -16, u], [-13, i === 4 ? 9 : 18, u], 2.2)),
    ...[-14, 0, 14].map(r => limb('wood', [-10.6, r, 2], [-10.6, r, 20], 1.3)),
    limb('wood', [-12, -16, 6], [-4, -29, 1.6], 1.4),
    limb('wood', [-12, -16, 17], [-6, -30, 12], 1.4),
    limb('iron', [-11, 12, 12], [-5, 12, 12], 1.2),
    ball('wood', [-5, 12, 12], [1.5, 10.4, 10.4], { cut: ([, r, u]) => isBetweenSpokes(r - 12, u - 12, 10.4) }),
    ball('wood', [1, -15, 1.6], [9, 9, 1.6], { cut: ([f, r]) => isBetweenSpokes(f - 1, r + 15, 9) }),
    ball('cloth', [-6, -3, 1.6], [6, 7, 4]),
    ball('pot', [3, 4, 3], [3.4, 3.4, 3.2]),
    ball('pot', [3, 4, 6.2], [2.2, 2.2, 1]),
    ball('pot', [5, 13, 2.2], [2.6, 3.4, 2.6]),
    limb('ribbon', [0, -4, 1], [4, -1, 0.8], 0.9),
    limb('ribbon', [4, -1, 0.8], [8, -4, 0.8], 0.9),
];

// The child of the camp: small, with hair on end, a tunic that is too large and a scarf
const PELL = {
    tunic: cloth('#8fb56e', '#557a45', '#2c4029'),
    scarf: cloth('#e0785a', '#a44433', '#56251f'),
    boot: cloth('#7d6a58', '#4c4038', '#2a2422'),
    hair: cloth('#e6c37a', '#b08a45', '#5e4826'),
    skin: cloth('#f0cfae', '#c3987b', '#6f534a'),
    eye: { glow: '#12141a' },
};
const PELL_MODEL = [
    ...legs('boot', 'boot', { step: 0, hip: 7, apart: 2.2, reach: 0.6, radius: 1.5 }),
    limb('tunic', [0, 0, 12], [0, 0, 5], 3.4, 5, { cut: ([, , u]) => u < 3.6 }),
    ...arms('tunic', 'skin', { step: 0, shoulder: [0, 4, 12], at: [2.6, 5.4, 8], swing: 0, radius: 1.5 }),
    ball('scarf', [0.2, 0, 13.6], [3.8, 4.4, 1.7]),
    limb('scarf', [3.4, 1.6, 13], [4, 2.2, 8.4], 1.2, 0.9),
    ball('skin', [0.8, 0, 18.4], [3.9, 4.1, 4]),
    ball('hair', [0, 0, 20], [4.3, 4.6, 3.5], { cut: ([f, r, u]) => f > 1.5 && Math.abs(r) < 3 && u < 21 }),
    ...[[-2.6, 24.4], [0, 25.4], [2.6, 24.2]].map(([r, u]) => limb('hair', [0, r * 0.7, 22], [-0.4, r, u], 1.5, 0.5)),
    ...eyes(4.3, 1.6, 18.2),
];

// A hero who gave up: unshaven, in a worn blue cloak over mail, with a mug in his hand and no weapon
const DACE = {
    mail: IRON,
    cloak: cloth('#7f95b8', '#465a7c', '#252f45'),
    boot: cloth('#a87a54', '#6f4c33', '#3d2a1e'),
    hair: cloth('#a08468', '#67503c', '#372a20'),
    skin: cloth('#ecc9a8', '#bd9276', '#6d5148'),
    mug: cloth('#d0ab7c', '#94704a', '#523c29'),
    eye: { glow: '#12141a' },
};
const DACE_MODEL = [
    ...legs('boot', 'boot', { step: 0, apart: 3, reach: 0.6, radius: 2.1 }),
    limb('cloak', [-1, 0, 18], [-1.4, 0, 5], 5, 7.4, { cut: (place) => ragged(4, 3)(place) || place[0] > 1.6 }),
    limb('mail', [0.4, 0, 18], [0.4, 0, 9], 4.6, 5.2, { cut: ([, , u]) => u < 7, paint: ([, , u]) => (u > 10 && u < 12 ? 'boot' : null) }),
    ball('cloak', [-0.4, 0, 19], [5.4, 7.4, 3.4]),
    ...arms('cloak', 'skin', { step: 0, shoulder: [0, 6.6, 18], at: [4.4, 7, 13], swing: 0 }),
    ball('skin', [0.8, 0, 24.6], [4.1, 4.2, 4.3]),
    ball('hair', [0, 0, 26.4], [4.6, 4.8, 3.6], { cut: ([f, r, u]) => f > 1.5 && Math.abs(r) < 3 && u < 27.4 }),
    ball('hair', [2, 0, 21.6], [3, 3.6, 2]),
    ...eyes(4.6, 1.7, 24.8),
    limb('mug', [6, -7, 12.4], [6, -7, 16], 2.2),
];

// A knight who is sure of himself: in plate that was polished, with a large white moustache, a red plume and his sword held up
const ALDOUS = {
    plate: cloth('#dbe2ea', '#98a3b1', '#48505c'),
    brass: cloth('#d9b878', '#96733c', '#4f3b20'),
    tabard: cloth('#e0785a', '#a44433', '#56251f'),
    white: cloth('#f2eee4', '#c4bdb0', '#6e6960'),
    skin: cloth('#ecc9a8', '#bd9276', '#6d5148'),
    steel: cloth('#f1f5fa', '#c3ccd8', '#59626f'),
    eye: { glow: '#12141a' },
};
const ALDOUS_MODEL = [
    ...legs('plate', 'plate', { step: 0, apart: 3.2, reach: 0.6, radius: 2.3 }),
    limb('plate', [0, 0, 18], [0, 0, 9], 5, 5.8, {
        cut: ([, , u]) => u < 6.6, paint: ([f, r]) => (f > 1 && Math.abs(r) < 3.4 ? 'tabard' : null),
    }),
    ball('plate', [-0.2, 0, 18.4], [5.2, 7, 3.8], { paint: ([f, r]) => (f > 2 && Math.abs(r) < 3.4 ? 'tabard' : null) }),
    ...[1, -1].map(side => ball('brass', [0, side * 7, 19.6], [3, 2.8, 2.4])),
    ...arms('plate', 'brass', { step: 0, shoulder: [0, 7, 18], at: [4.6, 8, 14], swing: 0 }),
    ball('skin', [0.8, 0, 25], [4.1, 4.2, 4.3]),
    ball('plate', [0, 0, 27], [4.9, 5, 4], { cut: ([f, r, u]) => f > 1.5 && Math.abs(r) < 3.4 && u < 27.6 }),
    limb('tabard', [0.4, 0, 30], [-2.6, 0, 32.4], 1.4, 1.9),
    limb('tabard', [-2.6, 0, 32.4], [-6, 0, 29.4], 1.9, 1),
    ...[1, -1].map(side => limb('white', [4.8, side * 0.6, 23], [4, side * 4.4, 22], 1.3, 0.7)),
    ...eyes(4.6, 1.7, 25.4),
    limb('steel', [5.4, -8.4, 15], [5.4, -9.4, 34], 1.1, 0.7),
    limb('brass', [5.4, -6, 15], [5.4, -11, 15.4], 0.9),
];

// What Pell has hidden. A wooden horse on wheels, seen from its side
const WOODEN_HORSE = {
    wood: cloth('#d9b27e', '#a0784a', '#573f29'),
    mane: cloth('#e0785a', '#a44433', '#56251f'),
    wheel: cloth('#b48a62', '#775638', '#402d20'),
    eye: { glow: '#12141a' },
};
const WOODEN_HORSE_MODEL = [
    limb('wheel', [0, -9, 2.6], [0, 9, 2.6], 1.2),
    ...[1, -1].map(side => ball('wheel', [2.6, side * 7.4, 2.6], [1.2, 2.8, 2.8])),
    ...[1, -1].map(side => limb('wood', [0, side * 5, 10], [0, side * 6, 3.4], 1.7, 1.3)),
    limb('wood', [0, -5, 11.4], [0, 5.4, 11.4], 3.4, 3.6),
    limb('wood', [0, 5.4, 12], [0, 8.6, 18], 2.8, 2.2),
    limb('wood', [0, 8.6, 18.4], [0, 12.6, 16], 2.3, 1.6),
    limb('wood', [0.4, 8, 19.6], [0.4, 7.4, 22], 1, 0.5),
    limb('mane', [0.4, 6.6, 19.6], [0.4, 3.8, 13.6], 1.4, 1.2),
    limb('mane', [0, -8, 12.4], [0, -11.4, 7.4], 1.5, 0.8),
    ball('eye', [2.3, 9.4, 18.8], [0.8, 0.8, 0.8]),
];

// A rag doll that sits with her arms crossed
const RAG_DOLL = {
    dress: cloth('#c79ad0', '#8a5b96', '#472f50'),
    cloth: cloth('#f0e4cc', '#c0b196', '#6b6150'),
    hair: cloth('#e0785a', '#a44433', '#56251f'),
    eye: { glow: '#12141a' },
};
const RAG_DOLL_MODEL = [
    limb('dress', [0, 0, 9.4], [0.6, 0, 2.6], 2.8, 5.4, { cut: ([, , u]) => u < 0 }),
    ...[1, -1].flatMap(side => [
        limb('cloth', [2, side * 2.2, 1.6], [8, side * 3.4, 1.4], 1.5),
        limb('cloth', [0, side * 3, 9.6], [3.6, side * 3.4, 7.6], 1.3),
        limb('cloth', [3.6, side * 3.4, 7.6], [4.4, side * -1.6, 7.4 + side * 0.6], 1.3, 1.1),
    ]),
    ball('cloth', [0.6, 0, 15], [3.9, 4.4, 4.2]),
    ball('hair', [-0.4, 0, 16.6], [4.3, 4.9, 3.6], { cut: ([f, , u]) => f > 1.4 && u < 17.6 }),
    ...[1, -1].map(side => limb('hair', [0, side * 4.4, 15.6], [0.4, side * 6, 11.4], 1.5, 1)),
    ...eyes(4.2, 1.6, 15.2),
];

// A tin whistle with a red ribbon, which leans on a stone
const TIN_WHISTLE = {
    tin: cloth('#eef2f6', '#a9b4c1', '#525b67'),
    ribbon: cloth('#e0785a', '#a44433', '#56251f'),
    stone: cloth('#a3a6ae', '#686b75', '#353842'),
    hole: { glow: '#1b1f27' },
};
const TIN_WHISTLE_MODEL = [
    ball('stone', [-2, -6, 3], [5, 5.6, 5]),
    limb('tin', [3, 11, 1.6], [3, -7, 9.4], 1.9, 2.1, { paint: ([f, r]) => (f > 3.6 && r > -3 && r < 9 && Math.floor(r + 20) % 3 === 0 ? 'hole' : null) }),
    ball('ribbon', [4.4, -4.4, 8.4], [1.7, 2, 2]),
    limb('ribbon', [4.6, -4.4, 7.4], [5.4, -6, 1.6], 1.1, 0.8),
    limb('ribbon', [4.6, -4, 7.4], [5.8, -1.4, 1.8], 1.1, 0.8),
];

// A slab of the wall with worn letters, of which a part is broken off
const INSCRIPTION = {
    stone: cloth('#c0c4cc', '#8b909c', '#444853'),
    letter: { glow: '#23262e' },
};
// Rows of short strokes, with gaps where they have worn away
const isLetter = (r, u) => {
    const [row, column] = [Math.floor((u - 5) / 4.2), Math.floor((r + 30) / 1.3)];
    return row >= 0 && row < 5 && Math.abs(r) < 12.5 && u - 5 - row * 4.2 > 1.6 && (column * 7 + row * 5) % 11 % 3 !== 0;
};
const INSCRIPTION_MODEL = [
    ...[-12, -4, 4, 12].map((r, i) => limb('stone', [-1, r, 2], [-1, r, [23, 26, 25, 18][i]], 4.6, 4.6, {
        cut: ([f]) => f > 2, paint: ([f, r, u]) => (f > 1.2 && isLetter(r, u) ? 'letter' : null),
    })),
    ball('stone', [5, 13, 1.6], [3.4, 3.8, 2.6]),
    ball('stone', [5.4, -14, 1], [2.4, 2.4, 1.8]),
];

// The NPCs, by the names of their frames, each in the one pose in which it stands
const NPCS = {
    maren: { materials: MAREN, model: MAREN_MODEL, pose: 'Down' },
    tobb: { materials: TOBB, model: TOBB_MODEL, pose: 'Down' },
    hangedMan: { materials: HANGED_MAN, model: HANGED_MAN_MODEL, pose: 'Down' },
    ilse: { materials: ILSE, model: ILSE_MODEL, pose: 'Down' },
    peddler: { materials: PEDDLER, model: PEDDLER_MODEL, pose: 'Down' },
    cart: { materials: CART, model: CART_MODEL, pose: 'Down' },
    pell: { materials: PELL, model: PELL_MODEL, pose: 'Down' },
    dace: { materials: DACE, model: DACE_MODEL, pose: 'Down' },
    aldous: { materials: ALDOUS, model: ALDOUS_MODEL, pose: 'Down' },
    woodenHorse: { materials: WOODEN_HORSE, model: WOODEN_HORSE_MODEL, pose: 'Down' },
    ragDoll: { materials: RAG_DOLL, model: RAG_DOLL_MODEL, pose: 'Down' },
    tinWhistle: { materials: TIN_WHISTLE, model: TIN_WHISTLE_MODEL, pose: 'Down' },
    inscription: { materials: INSCRIPTION, model: INSCRIPTION_MODEL, pose: 'Down' },
};
const drawNPC = (name, { w: width, h: height }) => {
    const { materials, model, pose } = NPCS[name];
    return render(model, materials, { width, height, up: 5, pose, scale: 0.94 }).base;
};

// By the names of their frames, with where the ground is and how large a unit is (see render()), so that each fills its frame. The brute has one more, with its head down, and the Warden and Mother Osk one each that is bent forward
const FIGURES = {
    hero: { materials: HERO, model: heroModel },
    skeleton: { materials: SKELETON, model: skeletonModel, up: 4, scale: 1.02 },
    archer: { materials: ARCHER, model: archerModel },
    marauder: { materials: MARAUDER, model: marauderModel },
    hunter: { materials: HUNTER, model: hunterModel },
    shieldbearer: { materials: SHIELDBEARER, model: shieldbearerModel },
    brute: { materials: BRUTE, model: (step) => bruteModel(step, false), up: 6.4, scale: 1.05 },
    bruteLow: { materials: BRUTE, model: (step) => bruteModel(step, true), up: 6.4, scale: 1.05 },
    warden: { materials: WARDEN, model: (step) => wardenModel(step, false), up: 6.4, scale: 1.05 },
    wardenLow: { materials: WARDEN, model: (step) => wardenModel(step, true), up: 9, scale: 1.05 },
    osk: { materials: OSK, model: (step) => oskModel(step, false), up: 6.4, scale: 1.05 },
    oskLow: { materials: OSK, model: (step) => oskModel(step, true), up: 9, scale: 1.05 },
};

// The pictures of a figure in a pose and a step, as { base, tint }, of the size of a frame
function drawFigure(name, pose, step, { w: width, h: height }) {
    const { materials, model, up = 4.5, scale = 0.94 } = FIGURES[name];
    return render(model(step), materials, { width, height, up, pose, scale });
}

// Those of the hero in a roll, after some quarters of a turn forward
const drawRoll = (pose, quarters, { w: width, h: height }) => (
    render(HERO_ROLLED, HERO, { width, height, up: height / 2, pose, pitch: quarters * Math.PI / 2 }));

module.exports = { FIGURES, NPCS, OUTLINE, drawFigure, drawNPC, drawRoll };
