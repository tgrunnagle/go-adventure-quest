// The joints of a figure and the clips of the hero. A pose says where the hips, the hands and the feet are and how chest and head
// are turned. Elbows and knees follow from that (jointsOf()). hero.js hangs the shapes of a body and what it holds on the joints.
//
// Places are [forward, right, up] in units, from the point on the ground between the feet of a hero that stands, and turns are in radians,
// to the right of the hero
const { CLIPS, CROSSING_FRAMES, frameCount, WHIRL_CROSSING_FRAMES } = require('../public/Clips.js');
const { WEAPONS } = require('../public/Weapons.js');

// How many pixels a unit is, over the ground to the side and up
const SCALE = 0.94;
// How many pixels to the side a pixel of the ground is, as in public/Camera.js
const PX_PER_GROUND_PX = 0.7 * Math.SQRT2;
// How far over its place on the ground a figure is drawn, in pixels, as all actors are: a foot that is in front of it has room there
const FEET_UP_PX = 4.5;
// The height over its place at which a blade strikes, in pixels: BODY_HEIGHT_PX of the page
const STRIKE_HEIGHT_PX = 18;
const STRIKE_UP = (STRIKE_HEIGHT_PX - FEET_UP_PX) / SCALE;
const unitsOfGround = (px) => px * PX_PER_GROUND_PX / SCALE;
// How far the right hand is from the middle of the hero while a blade crosses, whatever weapon it is
const HELD_AT = 8.6;
// From the right hand back along the handle to the left one, if both hold the weapon
const HANDS_APART = 4;

// From the hips to the chest, and on to the head
const SPINE = 7;
const NECK = 3.5;
const UPPER_ARM = 5.6;
const LOWER_ARM = 5.6;
const THIGH = 5.1;
const SHIN = 5.1;
const ANKLE_UP = 1.6;

// ------------------------------------------------------------------- places

const add = (a, b, times = 1) => [a[0] + b[0] * times, a[1] + b[1] * times, a[2] + b[2] * times];
const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
const lengthOf = (a) => Math.sqrt(dot(a, a));
const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
const unit = (a) => a.map(value => value / lengthOf(a));
// Sines and the like can differ in their last digit between machines, and with it a pixel. So nothing that is drawn has more digits than these
const settled = (value) => Math.round(value * 2 ** 24) / 2 ** 24;
const settledPlace = (place) => place.map(settled);

const around = (turn) => [[Math.cos(turn), Math.sin(turn), 0], [-Math.sin(turn), Math.cos(turn), 0], [0, 0, 1]];
// The axes of something that is turned to the right, then leans to its side and forward
function axesOf(turn, lean = 0, side = 0) {
    const [cosLean, sinLean, cosSide, sinSide] = [Math.cos(lean), Math.sin(lean), Math.cos(side), Math.sin(side)];
    return around(turn).map(([f, r, u]) => {
        const [aside, up] = [r * cosSide + u * sinSide, u * cosSide - r * sinSide];
        return [f * cosLean + up * sinLean, aside, up * cosLean - f * sinLean];
    });
}
const within = ({ at, axes }, [f, r, u]) => add(add(add(at, axes[0], f), axes[1], r), axes[2], u);

// Where an elbow or a knee is between two joints, with the lengths of both limbs, bent towards a way. The second joint comes nearer if it is
// out of reach: reached is where it is then
function bend(from, to, upper, lower, towards) {
    const way = add(to, from, -1);
    const whole = Math.max(lengthOf(way), 1e-6);
    const apart = Math.min(whole, upper + lower - 1e-6);
    const along = way.map(value => value / whole);
    const off = add(towards, along, -dot(towards, along));
    const share = (apart * apart + upper * upper - lower * lower) / (2 * apart);
    const out = Math.sqrt(Math.max(0, upper * upper - share * share));
    return { joint: add(add(from, along, share), unit(off), out), reached: add(from, along, apart) };
}

// ------------------------------------------------------------------- a pose

// hips: their place; turn: that of the hips; twist: that of the chest; lean and side: of the chest over the hips; look and nod:
// of the head. right and left: the hands. rightFoot and leftFoot: the soles; stands: whether each of them, the right one first,
// is on the ground. hold: how what the right hand holds is turned: turn to where it points, rise over the level, and roll
// around that way. bow: the same for what the left hand holds. pull: how far the string of a bow is drawn, from 0 to 1. curl:
// how far the back is rounded, from 0 to 1. spin: how far all of it is turned. tuck: how far all of it is turned head over
// heels. isInBoth: whether the left hand holds the same as the right one
const REST = {
    hips: [0, 0, 11], turn: 0, twist: 0, lean: 0, side: 0, look: 0, nod: 0, spin: 0, tuck: 0, curl: 0,
    right: [3, 7, 11], left: [3, -7, 11], rightFoot: [0.6, 3, 0], leftFoot: [-0.6, -3, 0], stands: [true, true],
    hold: [0.55, -0.16, 0], bow: [-0.35, -0.1, 0.95], pull: 0, isInBoth: false,
};
const pose = (...changes) => Object.assign({}, REST, ...changes);

const mix = (a, b, share) => {
    if (Array.isArray(a)) return a.map((value, i) => mix(value, b[i], share));
    return typeof a === 'number' ? a + (b - a) * share : a && b;
};

// The way in which something points that is held, and the two other axes of it: its edge and its flat side
function axesOfHold([turn, rise, roll]) {
    const way = [Math.cos(rise) * Math.cos(turn), Math.cos(rise) * Math.sin(turn), Math.sin(rise)];
    const edge = [-Math.sin(turn), Math.cos(turn), 0];
    const flat = cross(way, edge);
    return [way, add(edge.map(value => value * Math.cos(roll)), flat, Math.sin(roll)), add(flat.map(value => value * Math.cos(roll)), edge, -Math.sin(roll))];
}
// Both hands at a handle, the left one behind the right one
const both = (right, hold) => ({ right, hold, left: add(right, axesOfHold(hold)[0], -HANDS_APART), isInBoth: true });
// The pose on the way from one to another, in which both hands stay at a handle that both poses hold with them
function between(a, b, share) {
    const mixed = Object.fromEntries(Object.keys(REST).map(key => [key, mix(a[key], b[key], share)]));
    return mixed.isInBoth ? { ...mixed, ...both(mixed.right, mixed.hold) } : mixed;
}

// All joints of a pose, as places, and the frames of what is turned, as { at, axes }. isStretched says whether a hand or a foot is out of reach
function jointsOf(taken) {
    const { curl } = taken;
    const chestAxes = axesOf(taken.twist, taken.lean + 1.2 * curl, taken.side);
    const hips = { at: taken.hips, axes: axesOf(taken.turn, taken.lean, taken.side) };
    const chest = { at: within(hips, [1.5 * curl, 0, SPINE - 3.5 * curl]), axes: chestAxes };
    const head = { at: within(chest, [0, 0, NECK - 2 * curl]), axes: axesOf(taken.look, taken.nod) };
    let isStretched = false;
    const limbTo = (from, to, upper, lower, towards) => {
        const { joint, reached } = bend(from, to, upper, lower, towards);
        if (lengthOf(add(reached, to, -1)) > 1e-3) isStretched = true;
        return { from, joint, to: reached };
    };
    const arms = [1, -1].map((side) => {
        const hand = side > 0 ? taken.right : taken.left;
        const outwards = add(add(chestAxes[1].map(value => value * side * 0.7), chestAxes[0], -0.8), [0, 0, -0.9]);
        return limbTo(within(chest, [0, side * 6, 0]), hand, UPPER_ARM, LOWER_ARM, outwards);
    });
    const ground = around(taken.turn);
    const feet = [taken.rightFoot, taken.leftFoot].map(at => ({ at, axes: ground }));
    const legs = feet.map(({ at }, i) => (
        limbTo(add(taken.hips, ground[1], i ? -3 : 3), add(at, [0, 0, ANKLE_UP]), THIGH, SHIN, add(ground[0], ground[1], i ? -0.15 : 0.15))));
    const [rightHand, leftHand] = [[arms[0].to, taken.hold], [arms[1].to, taken.bow]].map(([at, hold]) => ({ at, axes: axesOfHold(hold) }));

    // All of it is turned around its own middle, for a roll, or on the spot
    const spun = around(taken.spin);
    const middle = [0, 0, 8];
    const tucked = axesOf(0, taken.tuck);
    const turned = (way) => within({ at: [0, 0, 0], axes: spun }, within({ at: [0, 0, 0], axes: tucked }, way));
    const move = (place) => settledPlace(taken.tuck ? turned(add(place, middle, -1)).map((value, i) => value + middle[i]) : turned(place));
    const moveFrame = ({ at, axes }) => ({ at: move(at), axes: axes.map(axis => settledPlace(turned(axis))) });
    const moveLimb = ({ from, joint, to }) => ({ from: move(from), joint: move(joint), to: move(to) });
    return {
        hips: moveFrame(hips), chest: moveFrame(chest), head: moveFrame(head), rightHand: moveFrame(rightHand), leftHand: moveFrame(leftHand),
        arms: arms.map(moveLimb), legs: legs.map(moveLimb), feet: feet.map(moveFrame), curl, stands: taken.stands, pull: taken.pull, isStretched,
    };
}

// ------------------------------------------------------------------- clips

// Shares from more than 0 up to 1, one for each frame: a move that is fast at first
const easeOut = (count) => Array.from({ length: count }, (_, i) => 1 - (1 - (i + 1) / count) ** 2);
// From one pose to another in so many frames, of which the first has begun and the last is there
const moving = (from, to, count) => easeOut(count).map(share => between(from, to, share));
const turnsOf = (count) => Array.from({ length: count }, (_, i) => 2 * Math.PI * i / count);

// Breathes: chest and hands go up and down a bit
const standing = (at) => turnsOf(4).map((turn) => {
    const up = 0.35 * Math.sin(turn);
    const raised = (place) => add(place, [0, 0, up]);
    return pose(at, { hips: add(at.hips ?? REST.hips, [0, 0, up * 0.7 - 0.25]), right: raised(at.right ?? REST.right), left: raised(at.left ?? REST.left), nod: (at.nod ?? 0) - 0.05 * Math.sin(turn) });
});

// One step with each foot: the right one is on the ground in the first half, goes back in it, and comes forward through the air in the
// other. The hips are lowest as the feet are apart. swing is how far the free hands go along
function walking(at, { reach = 5, swing = 2.6 } = {}) {
    const footAt = (turn, aside) => {
        const isDown = Math.sin(turn) >= -1e-9;
        return { place: [reach * Math.cos(turn), aside, isDown ? 0 : -2.6 * Math.sin(turn)], isDown };
    };
    return turnsOf(8).map((turn) => {
        const [right, left] = [footAt(turn, 2.8), footAt((turn + Math.PI) % (2 * Math.PI), -2.8)];
        const sway = Math.cos(turn);
        const taken = pose(at, {
            hips: add(at.hips ?? REST.hips, [0, 0, -0.5 - 0.8 * sway * sway]),
            rightFoot: right.place, leftFoot: left.place, stands: [right.isDown, left.isDown],
            turn: -0.16 * sway, twist: (at.twist ?? 0) + 0.14 * sway, lean: (at.lean ?? 0) + 0.06,
        });
        const along = (place, side) => add(place, [-side * swing * sway, 0, 0.5 * Math.abs(sway) - 0.5]);
        return { ...taken, right: along(taken.right, 1), left: along(taken.left, -1), hold: add(taken.hold, [0, -0.06 * sway, 0]) };
    });
}

// A blade that crosses: level, with the right hand between the middle of the hero and the tip, at a share of its half arc to
// the right. The chest turns with it, and the hero steps into the blow
function crossing(halfArc, share, hands, free) {
    const angle = halfArc * share;
    const way = [Math.cos(angle), Math.sin(angle), 0];
    const right = [HELD_AT * way[0], HELD_AT * way[1], STRIKE_UP];
    const isLeft = angle < 0;
    return pose({
        ...(hands === 2 ? both(right, [angle, 0, 0]) : { right, hold: [angle, 0, 0], left: free }),
        twist: angle * (isLeft ? 1.08 : 0.45), turn: angle * 0.3, lean: 0.14, side: angle * (isLeft ? 0.2 : 0.08), look: angle * 0.25, nod: 0.1,
        hips: [0.8, angle * 0.4, 9.9], rightFoot: [-3.6, 3.4, 0], leftFoot: [3.8, -3, 0], share,
    });
}
// Where a blade is in its arc in the frames in which it crosses, from 1 at one edge to -1 at the other
const sharesOf = (count) => Array.from({ length: count }, (_, i) => 1 - 2 * i / (count - 1));

function striking(rest, raised, { halfArc, hands, free }) {
    const crossed = sharesOf(CROSSING_FRAMES).map(share => crossing(halfArc, share, hands, free));
    const back = crossed.at(-1);
    return [...moving(rest, raised, 4), ...crossed, ...[0.35, 0.7, 0.95].map(share => between(back, rest, share))];
}

const LEVEL = { lean: 0.08 };
// Both hands at the weapon, which lies on the right shoulder
const REST_TWO = pose(both([4.2, 2.8, 12.4], [2.5, 0.7, 0.3]), { twist: 0.5, turn: 0.1 });
// Across in front of the chest
const GUARDING = pose(both([7.6, 0.6, 13.6], [1.45, 0.24, 0]), { hips: [0, 0, 10.2], lean: 0.1, twist: 0.1, bow: [0, 0, 1.25] });
// Up and back to the right, with the other arm ahead
const RAISED = pose({
    right: [-1.2, 10.4, 21.4], hold: [2.2, 0.85, 0.4], left: [7, -5, 15], twist: 0.75, turn: 0.3, lean: -0.08, side: 0.08,
    hips: [-1, 0.6, 10.4], rightFoot: [-3.6, 3.4, 0], leftFoot: [3, -3, 0],
});
// Drawn back to the right, far from the shoulder
const RAISED_TWO = pose(both([0.4, 9, 14.6], [2.2, 0.1, 0.2]), {
    twist: 0.95, turn: 0.35, lean: -0.05, side: 0.1, hips: [-1, 0.6, 10.3], rightFoot: [-3.8, 3.4, 0], leftFoot: [3.2, -3, 0],
});
// Over the head, for a blow with all its weight
const RAISED_HIGH = pose(both([6, 2.3, 22.2], [2.9, 1.15, 0]), {
    twist: 0.15, lean: -0.06, nod: -0.12, hips: [-0.6, 0, 10.7], rightFoot: [-3.8, 3.4, 0], leftFoot: [3.4, -3, 0],
});

// The half arcs of the blades, for the body: of those for one hand, which share a clip, that of the sword. In Bash, which all
// of them share, it is between those
const ONE_HAND_ARC = WEAPONS.get('sword').sweep.halfArcRad;
const TWO_HANDS_ARC = WEAPONS.get('greatsword').sweep.halfArcRad;
const BASH_ARC = (ONE_HAND_ARC + TWO_HANDS_ARC) / 2;

// The left hand holds the bow out ahead, at the side of the cheek, and the right one pulls the string back
const aiming = (pull) => pose({
    left: [12.8, -0.8, 17], right: [8 - 7.2 * pull, 0.4 + 1.6 * pull, 17.2], bow: [0, 0, 0.5], pull, twist: 0.95, turn: 0.5, look: 0.1,
    rightFoot: [-3, 3.4, 0], leftFoot: [3.2, -2.6, 0], hips: [0, 0, 10.5],
});
const shooting = () => {
    const released = { ...aiming(0), right: [-1.6, 4.8, 17.6] };
    return [
        between(REST, aiming(0.15), 0.6), aiming(0.3), aiming(0.62), aiming(0.86), aiming(1),
        released, between(released, REST, 0.45), between(released, REST, 0.85),
    ];
};

// On the spot, with the blade straight ahead of a body that turns
const whirling = () => {
    const ahead = pose(crossing(0, 0, 2), { share: undefined, rightFoot: [-2.4, 3.6, 0], leftFoot: [2.4, -3.6, 0] });
    const coiled = { ...ahead, spin: 2.3, lean: 0.2, hips: [0, 0, 9.4] };
    const from = pose(both([7, 1.6, 12], [0.5, 0, 0]));
    const crossed = sharesOf(WHIRL_CROSSING_FRAMES).map(share => ({ ...ahead, spin: Math.PI * share }));
    // It has gone round once, and turns on to where it looks
    return [...moving(from, coiled, 4), ...crossed, { ...between(ahead, from, 0.6), spin: 0.35 }];
};

const CASTING = pose(both([6.8, 1.4, 17.6], [0.2, 1.3, 0]), { lean: -0.06, hips: [-0.6, 0, 10.6], bow: [0, 0.1, 0.1] });
const CAST = pose(both([9, 1, 16], [0.02, 0.62, 0]), { lean: 0.2, hips: [0.8, 0, 10], rightFoot: [-3, 3.2, 0], leftFoot: [3.6, -3, 0], bow: [0, 0.1, 0.1] });
const LIFTED = pose(both([6.4, 1.4, 24.2], [0.1, 1.42, 0]), { lean: -0.1, nod: -0.22, hips: [-0.5, 0, 10.9], bow: [0, 0.2, 0.1] });
const SWUNG_DOWN = pose(both([8.6, 1, 15], [0, 1.1, 0]), { lean: 0.16, hips: [0, 0, 9.6], rightFoot: [-1.4, 4, 0], leftFoot: [1.4, -4, 0], bow: [0, 0.1, 0.1] });
const HELD = pose(both([6.4, 2.6, 12.6], [0.45, 0.2, 0]));

// Curled up
const TUCKED = pose({
    hips: [-3.4, 0, 6.2], lean: 0.3, curl: 1, nod: 1.75, right: [5.4, 4.4, 4.6], left: [5.4, -4.4, 4.6], rightFoot: [1.2, 3, 0], leftFoot: [1.2, -3, 0],
});
const RISING = pose({
    hips: [-1.8, 0, 7.4], lean: 0.25, curl: 0.45, nod: 0.5, right: [6, 5.4, 7], left: [6, -5.4, 7], rightFoot: [-1, 3, 0], leftFoot: [1.8, -3, 0],
});
// The feet are off the ground once it turns
const rolling = () => turnsOf(8).map(turn => ({ ...TUCKED, tuck: turn, stands: [turn === 0, turn === 0] }));

// It reels, back and to the sides, with its weapon down
const staggering = () => turnsOf(4).map((turn) => {
    const [aside, back] = [Math.sin(turn), Math.cos(turn)];
    return pose(both([5.6 - 0.6 * back, 2.4 + 1.6 * aside, 10.8], [0.5 + 0.2 * aside, -0.12, 0]), {
        hips: [-0.8 * back, 1.2 * aside, 10], lean: -0.2 - 0.12 * back, side: 0.2 * aside, nod: 0.3, look: 0.25 * aside, twist: -0.15 * aside,
        rightFoot: [1.6, 3.8, 0], leftFoot: [-1.8, -3.8, 0], bow: [-0.2, -0.1, 0.9],
    });
});

// The poses of each frame of each clip of CLIPS. share is where a blade that crosses is in its arc, from 1 to
// -1, as weapons whose arcs differ share the Bash of the body
const POSES = {
    stand: standing({}),
    walk: walking(LEVEL),
    standTwo: standing(REST_TWO),
    walkTwo: walking(REST_TWO, { swing: 0 }),
    guard: walking(GUARDING, { reach: 3.6, swing: 0 }),
    strike: striking(REST, RAISED, { halfArc: ONE_HAND_ARC, hands: 1, free: [-2.6, -9, 13] }),
    strikeTwo: striking(REST_TWO, RAISED_TWO, { halfArc: TWO_HANDS_ARC, hands: 2 }),
    shot: shooting(),
    bash: striking(HELD, RAISED_HIGH, { halfArc: BASH_ARC, hands: 2 }),
    whirl: whirling(),
    cast: [...moving(HELD, CASTING, 4), CAST, CAST, between(CAST, HELD, 0.45), between(CAST, HELD, 0.85)],
    raise: [...moving(HELD, LIFTED, 4), between(LIFTED, SWUNG_DOWN, 0.6), SWUNG_DOWN, between(SWUNG_DOWN, HELD, 0.45), between(SWUNG_DOWN, HELD, 0.85)],
    roll: rolling(),
    crouch: [TUCKED, RISING],
    stagger: staggering(),
};
for (const [name, clip] of Object.entries(CLIPS)) {
    if (POSES[name]?.length !== frameCount(clip)) throw new Error(`${name} has ${POSES[name]?.length} poses, not ${frameCount(clip)}`);
}

module.exports = { FEET_UP_PX, HELD_AT, POSES, SCALE, STRIKE_UP, add, jointsOf, settled, unit, unitsOfGround, within };
