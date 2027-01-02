// The hero on its joints (poses.js): the shapes of its body, and what it can hold or wear. Each thing is a layer: pictures of its
// own in the poses of the body, without what the body hides of it. generate-actor-art.js writes the sheets of them
const { cloth } = require('./figures');
const { FEET_UP_PX, HELD_AT, POSES, SCALE, STRIKE_UP, add, jointsOf, settled, unit, unitsOfGround } = require('./poses');
const { ball, blade, limb, look, paint } = require('./solids');
const { CLIPS } = require('../public/Clips.js');
const { HERO_RADIUS_PX, WEAPONS } = require('../public/Weapons.js');

// Shapes in the frame of a joint
const hang = (frame, shapes) => shapes.map(shape => ({ ...shape, frame }));
const limbs = (material, { from, joint, to }, radius, end = radius) => [limb(material, from, joint, radius, (radius + end) / 2), limb(material, joint, to, (radius + end) / 2, end)];

// ------------------------------------------------------------------- the body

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
const FOOT = [1.2, 0, 1.5];
const FOOT_RADII = [2.8, 1.9, 1.5];
const bodyShapes = ({ hips, chest, head, arms, legs, feet, curl }) => [
    ...legs.flatMap(leg => limbs('leather', leg, 1.9)),
    ...feet.flatMap(foot => hang(foot, [ball('leather', FOOT, FOOT_RADII)])),
    ...hang(hips, [
        // The coat is open in front, below the belt
        limb('coat', [0, 0, 8 - 6 * curl], [-0.6, 0, -4 + 3 * curl], 4.9 + 2 * curl, 6.6 + 0.8 * curl, { cut: ([f, r, u]) => u < -5.5 || (f > 1 && Math.abs(r) < 1.5 && u < -1) }),
        ball('leather', [0, 0, 1.5], [5.9, 5.9, 1.1]),
    ]),
    ...hang(chest, [ball('coat', [-0.4, 0, 0.5], [6.1, 7.4, 3.6])]),
    ...arms.flatMap(arm => [...limbs('coat', arm, 2, 1.7), ball('leather', arm.to, [1.8, 1.8, 1.8])]),
    ...hang(head, [
        ball('mask', [0.4, 0, 0.3], [4.4, 4.8, 2]),
        ball('skin', [0.8, 0, 3.1], [4.3, 4.3, 4.3], { paint: ([f, , u]) => (f > 1 && u < 1.3 ? 'mask' : null) }),
        ...[1, -1].map(side => ball('eye', [4.4, side * 1.7, 2.9], [0.9, 0.9, 0.9])),
        ball('hat', [-1, 0, 6.3], [7.2, 7.4, 1.2]),
        limb('hat', [-0.6, 0, 6.5], [-1, 0, 8.1], 4.1, 3, { paint: ([, , u]) => (u < 8.3 ? 'band' : null) }),
    ]),
];

// ------------------------------------------------------------------- what it holds

const STEEL = cloth('#f6f9fd', '#c8d1dd', '#8f9bab');
const BLUE_STEEL = cloth('#ffffff', '#a9c6e2', '#7c9cc0');
const BRASS = cloth('#ecce90', '#c39a55', '#7d5f31');
const GRIP = cloth('#a98259', '#7d5b3e', '#4b3527');
const WOOD = cloth('#f0d39a', '#c39c5c', '#8e6c38');
const WEAPON_MATERIALS = {
    steel: STEEL, blue: BLUE_STEEL, brass: BRASS, grip: GRIP, wood: WOOD, pale: cloth('#c9d6e4', '#93a5ba', '#5b6675'), string: { glow: '#e6e0cf' }, feather: { glow: '#efe7d4' },
};

// A sword along the first axis, whose tip is as far from the hand as its reach says. handle is how far its grip goes back from the hand, and
// guard how far its guard goes to each side
const swordShapes = ({ steel, guard, handle, width, thick, hilt = 'brass' }) => (length) => [
    limb('grip', [-handle, 0, 0], [2, 0, 0], 0.95),
    ball(hilt, [-handle - 0.9, 0, 0], [1.5, 1.5, 1.5]),
    limb(hilt, [2.6, -guard, 0], [2.6, guard, 0], 1),
    blade(steel, 2.6, length, width, thick, width * 2.6),
    // So that its tip is never less than a pixel
    ball(steel, [length - 0.8, 0, 0], [0.8, 0.8, 0.8]),
];
// A bow whose arrow flies along the first axis, with its limbs along the third. Its string is drawn back by a share, and has an arrow on it then
function bowShapes(pull) {
    const [tipBack, half] = [-5.6 - 1.2 * pull, 12.6 - 1.2 * pull];
    const nock = -5.6 - 6.4 * pull;
    return [
        ...[1, -1].flatMap(side => [
            limb('wood', [0, 0, side * 1.4], [-1.5, 0, side * 7.6], 1.05, 1),
            limb('wood', [-1.5, 0, side * 7.6], [tipBack, 0, side * half], 1, 0.75),
            limb('string', [tipBack, 0, side * half], [nock, 0, 0], 0.4),
        ]),
        limb('grip', [0, 0, -2], [0, 0, 2], 1.1),
        ...(pull ? [limb('wood', [nock, 0, 0], [7, 0, 0], 0.55), ball('pale', [7.6, 0, 0], [1.7, 1, 1]), ball('feather', [nock + 1.6, 0, 0], [1.9, 1.2, 1.2])] : []),
    ];
}

const SHARED = ['guard', 'bash', 'whirl', 'cast', 'raise', 'stagger'];
const tipOf = (weapon) => unitsOfGround(HERO_RADIUS_PX + WEAPONS.get(weapon).sweep.reachPx);

// Where a blade is, as { at, axes }: in the right hand, and while it crosses turned so that its tip is on the edge of what it hits, at
// its own share of its half arc
function frameOfBlade(weapon, taken, { rightHand }) {
    if (taken.share === undefined) return rightHand;
    const angle = WEAPONS.get(weapon).sweep.halfArcRad * taken.share;
    const tip = [tipOf(weapon) * Math.cos(angle), tipOf(weapon) * Math.sin(angle), STRIKE_UP];
    const way = unit(add(tip, rightHand.at, -1)).map(settled);
    return { at: rightHand.at, axes: [way, [-way[1], way[0], 0], [0, 0, 1]] };
}
const holdsBlade = (weapon, shapes) => ({
    hangsOn: 'hand',
    clips: CLIPS_OF[weapon],
    materials: WEAPON_MATERIALS,
    frame: (taken, joints) => frameOfBlade(weapon, taken, joints),
    shapes: (taken, joints) => hang(frameOfBlade(weapon, taken, joints), shapes(tipOf(weapon) - HELD_AT)),
    lying: shapes,
});
const CLIPS_OF = {
    sword: ['stand', 'walk', 'strike', ...SHARED],
    longsword: ['stand', 'walk', 'strike', ...SHARED],
    greatsword: ['standTwo', 'walkTwo', 'strikeTwo', ...SHARED],
    bow: ['stand', 'walk', 'shot', 'guard', 'cast', 'raise', 'stagger'],
};

// What a hero can have equipped, by the name of its layer. hangsOn is the joint on which it hangs: what hangs on a hand is
// drawn in two parts, one behind the body and one in front of it, and everything else in one, over the body and under what the
// hands hold. clips are the clips in which it shows, or all if it has none, materials the colours, and shapes(pose, joints) the
// shapes of it, each in the frame of its joint
const THINGS = {
    sword: holdsBlade('sword', swordShapes({ steel: 'steel', guard: 4.2, handle: 5.4, width: 1.9, thick: 0.9 })),
    longsword: holdsBlade('longsword', swordShapes({ steel: 'blue', guard: 5, handle: 7, width: 2, thick: 0.9, hilt: 'pale' })),
    greatsword: holdsBlade('greatsword', swordShapes({ steel: 'steel', guard: 6.6, handle: 9, width: 3.6, thick: 1.2 })),
    bow: {
        hangsOn: 'hand',
        clips: CLIPS_OF.bow,
        materials: WEAPON_MATERIALS,
        frame: (taken, { leftHand }) => leftHand,
        shapes: ({ pull }, { leftHand }) => hang(leftHand, bowShapes(pull)),
        lying: () => bowShapes(0),
    },
};
const clipsOf = ({ clips }) => clips ?? Object.keys(CLIPS);

// ------------------------------------------------------------------- pictures

// Room for the longest weapon to every side, in pixels, and the ground under it
const VIEW = { width: 192, height: 200, up: 64.5 };
// The place of the hero on the ground in it
const FEET = { x: VIEW.width / 2, y: VIEW.height - VIEW.up + FEET_UP_PX };
// A direction on the ground, of so many from the east on clockwise, as the turn from looking at the viewer: the south-east
const viewTo = (direction, directions) => {
    const turn = Math.PI / 4 - 2 * Math.PI * direction / directions;
    return { ...VIEW, scale: SCALE, turn: [settled(Math.cos(turn)), settled(Math.sin(turn))] };
};

// What is clear of a picture is cut off. Returns { picture, box, left, top }, where box is the part that is left, and left and
// top say where that is from the place of the hero on the ground, or null for an empty one
function cutOut(picture) {
    const shown = [];
    for (let y = 0; y < picture.height; y++) for (let x = 0; x < picture.width; x++) if (picture.isSet(x, y)) shown.push([x, y]);
    if (shown.length === 0) return null;
    const [xs, ys] = [0, 1].map(axis => shown.map(at => at[axis]));
    const [x, y] = [Math.min(...xs), ys[0]];
    const box = { x, y, w: Math.max(...xs) - x + 1, h: ys.at(-1) - y + 1 };
    if (x === 0 || y === 0 || x + box.w === picture.width || y + box.h === picture.height) throw new Error('The view has no room for a picture');
    return { picture: picture.part(box), box, left: x - FEET.x, top: y - FEET.y };
}

// The body in a frame of a clip, to one of its directions, as { base, tint, nears } (see paint())
function drawBody(clip, direction, frame) {
    const view = viewTo(direction, CLIPS[clip].directions);
    return paint(look(bodyShapes(jointsOf(POSES[clip][frame])), view), HERO);
}

// The parts of a layer in the same frame, by their names, given the body: behind and front for what a hand holds, and worn for
// everything else. Of a pixel the nearer one shows, that of the body or that of the thing. Beside the body it is behind if it is farther away
// than the middle of the hero
function drawThing({ hangsOn, materials, shapes }, clip, direction, frame, body = drawBody(clip, direction, frame)) {
    const taken = POSES[clip][frame];
    const view = viewTo(direction, CLIPS[clip].directions);
    const { base, nears } = paint(look(shapes(taken, jointsOf(taken)), view), materials);
    const isNearer = (at, without) => nears[at] >= (body.nears[at] ?? without);
    if (hangsOn !== 'hand') return { worn: base.only(at => isNearer(at, -Infinity)) };
    return { behind: base.only(at => !isNearer(at, 0)), front: base.only(at => isNearer(at, 0)) };
}

// The names of the parts that a layer has pictures of, and what the script draws of each in a frame. The body is a layer too, with the
// name of the figure, and its part is body: { base, tint }
const BODY = 'hero';
const partsOf = (layer) => (layer === BODY ? ['body'] : THINGS[layer].hangsOn === 'hand' ? ['behind', 'front'] : ['worn']);

// A weapon that lies with its tip to the right, as an item on the ground, in a picture of a size that it fills. So that
// it is no thin line there, a blade is as thick as the height has room for, and shorter than in the hand
function drawItem(name, { w: width, h: height }) {
    const { lying, materials } = THINGS[name];
    const isBow = name === 'bow';
    // Flat, seen from above: its first axis to the right of the viewer, and the second or, for a bow, the third one down
    const axes = isBow ? [[0, -1, 0], [1, 0, 0], [0, 0, 1]] : [[0, -1, 0], [0, 0, -1], [1, 0, 0]];
    const [least, most, half] = isBow ? [-6.4, 1.1, 13.3] : extentOf(lying(0));
    const scale = (height - 2) / (2 * half);
    const length = (width - 2) / scale + least;
    const [shapes, end] = isBow ? [lying(), most] : [lying(length), length];
    const at = [0, (least + end) / 2, 0];
    return paint(look(hang({ at, axes }, shapes), { width, height, up: height / 2, turn: [1, 0], scale }), materials).base;
}
// How far the hilt of a sword goes along its first axis, from and to, and to each side
function extentOf(shapes) {
    const [pommel, guard] = [shapes[1], shapes[2]];
    return [pommel.middle[0] - pommel.radii[0], 0, guard.to[1] + guard.toRadius];
}

module.exports = { BODY, FEET, THINGS, clipsOf, cutOut, drawBody, drawItem, drawThing, partsOf, viewTo };
