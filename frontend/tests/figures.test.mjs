// The poses of the hero, and what it holds and wears in them, as scripts/generate-actor-art.js draws them

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { project } from '../public/Camera.js';
import { CLIPS, CROSSING_FRAMES, frameCount, WHIRL_CROSSING_FRAMES } from '../public/Clips.js';
import { Constants } from '../public/Constants.js';
import { HERO_RADIUS_PX, WEAPONS } from '../public/Weapons.js';
import { cloth } from '../scripts/figures.js';
import actorArt from '../scripts/hero.js';
import generator from '../scripts/generate-actor-art.js';
import poses from '../scripts/poses.js';
import solids from '../scripts/solids.js';

const { THINGS, clipsOf, drawBody, drawThing, viewTo } = actorArt;
const { FEET_UP_PX, POSES, SCALE, jointsOf, within } = poses;

const apart = (a, b) => Math.hypot(...a.map((value, i) => value - b[i]));
const pxApart = (a, b) => SCALE * apart(a, b);
// Each frame of the clips that a weapon shows in, or of all
const framesOf = (clips = Object.keys(CLIPS)) => clips.flatMap(clip => POSES[clip].map((taken, frame) => (
    { clip, frame, taken, joints: jointsOf(taken), what: `frame ${frame} of ${clip}` })));
// Where a place of the model is on the screen in one of the directions of a clip, from the place of the hero on the ground
const shownAt = ([forward, right, up], direction, directions) => {
    const turn = 2 * Math.PI * direction / directions;
    const [x, y] = [forward * Math.cos(turn) - right * Math.sin(turn), forward * Math.sin(turn) + right * Math.cos(turn)];
    const at = project({ x, y });
    // The units are of the screen to the side: a pixel of the ground is 0.99 of them
    return { x: at.x * SCALE / (0.7 * Math.SQRT2), y: at.y * SCALE / (0.7 * Math.SQRT2) - SCALE * up - FEET_UP_PX };
};
const hypot = (a, b) => Math.hypot(a.x - b.x, a.y - b.y);

test('AC1.3: in every frame of every clip the feet that stand are on the ground and the hands are where the pose puts them, within a pixel', () => {
    let standing = 0;
    for (const { taken, joints, what } of framesOf()) {
        assert.equal(joints.isStretched, false, `${what}: a hand or a foot is out of reach`);
        const hands = [[taken.right, joints.arms[0], joints.rightHand], [taken.left, joints.arms[1], joints.leftHand]];
        // Turned or not, a hand is as far from the hips and from both feet as in the pose
        const marks = [[taken.hips, joints.hips.at], [taken.rightFoot, joints.feet[0].at], [taken.leftFoot, joints.feet[1].at]];
        for (const [want, arm, hand] of hands) {
            assert.ok(pxApart(arm.to, hand.at) < 1e-3, what);
            for (const [from, mark] of marks) assert.ok(Math.abs(pxApart(want, from) - pxApart(arm.to, mark)) < 1, `${what}: a hand is off`);
        }
        joints.feet.forEach((foot, i) => {
            // The leg ends at the ankle, over the sole
            assert.ok(pxApart(joints.legs[i].to, within(foot, [0, 0, 1.6])) < 1, `${what}: a leg without its foot`);
            if (!joints.stands[i]) return;
            standing++;
            assert.ok(Math.abs(SCALE * foot.at[2]) < 1, `${what}: a foot at ${foot.at[2]}`);
        });
        // Only in a roll is no foot on the ground
        assert.ok(joints.stands.some(Boolean) || what.endsWith('roll'), what);
    }
    assert.ok(standing > 100, String(standing));
});

test('AC1.3: no limb gets longer or shorter in any frame', () => {
    for (const { joints, what } of framesOf()) for (const limbs of ['arms', 'legs']) for (const { from, joint, to } of joints[limbs]) {
        const length = limbs === 'arms' ? 5.6 : 5.1;
        for (const part of [apart(from, joint), apart(joint, to)]) assert.ok(Math.abs(part - length) < 1e-3, `${limbs} in ${what}: ${part}`);
    }
});

// How far a place is from a limb, along its middle, in pixels
const pxFromLimb = (place, { frame, from, to }) => {
    const [a, b] = [from, to].map(end => within(frame, end));
    const way = b.map((value, i) => value - a[i]);
    const along = way.reduce((sum, value, i) => sum + value * (place[i] - a[i]), 0) / way.reduce((sum, value) => sum + value * value, 0);
    return pxApart(place, a.map((value, i) => value + Math.max(0, Math.min(1, along)) * way[i]));
};

test('AC2.2: in every frame that shows a weapon its grip is in the hand, within a pixel, and that of a greatsword in both', () => {
    for (const [layer, thing] of Object.entries(THINGS).filter(([, { hangsOn }]) => hangsOn === 'hand')) for (const { taken, joints, what } of framesOf(clipsOf(thing))) {
        const [right, left] = joints.arms.map(({ to }) => to);
        const grips = thing.shapes(taken, joints).filter(({ material }) => material === 'grip');
        assert.equal(grips.length, 1, layer);
        for (const hand of { bow: [left], greatsword: [right, left] }[layer] ?? [right]) {
            const off = pxFromLimb(hand, grips[0]);
            assert.ok(off < 1, `${layer} in ${what}: a hand is ${off} px off the grip`);
        }
    }
});

// The pixels of a picture that are set, as texts
const pixelsOf = (picture) => {
    const shown = new Set();
    for (let y = 0; y < picture.height; y++) for (let x = 0; x < picture.width; x++) if (picture.isSet(x, y)) shown.add(`${x},${y}`);
    return shown;
};
// The layers of the weapons that sweep
const BLADES = [...WEAPONS.values()].filter(({ sweep }) => sweep).map(({ layer }) => layer);
const shared = (a, b) => [...a].filter(pixel => b.has(pixel)).length;

test('AC2.4: in all 16 directions a weapon that is held away from the viewer is behind the body, and one towards the viewer in front of it', () => {
    for (const layer of BLADES) {
        const clip = WEAPONS.get(layer).clips.strike;
        const seen = { behind: 0, front: 0 };
        for (let direction = 0; direction < 16; direction++) for (let i = 0; i < CROSSING_FRAMES; i++) {
            const frame = CLIPS[clip].parts.windup.length + i;
            const joints = jointsOf(POSES[clip][frame]);
            const { axes: [way] } = THINGS[layer].frame(POSES[clip][frame], joints);
            const body = drawBody(clip, direction, frame);
            // Without the hilt, which is partly in the hands
            const blade = { ...THINGS[layer], shapes: (...args) => THINGS[layer].shapes(...args).filter(({ tip }) => tip !== undefined) };
            const { behind, front } = drawThing(blade, clip, direction, frame, body);
            const shape = pixelsOf(body.base.over(body.tint));
            // How far down on the screen it points, which is towards the viewer
            const level = shownAt([0, 0, 0], direction, 16);
            const down = (shownAt([way[0], way[1], 0], direction, 16).y - level.y) / (0.5 * SCALE);
            const [over, under] = [shared(pixelsOf(front), shape), shared(pixelsOf(behind), shape)];
            const what = `${layer} to ${direction}, frame ${frame}: ${over} over and ${under} under the body, ${down} down`;
            if (down < -0.35) {
                assert.equal(over, 0, what);
                assert.ok(pixelsOf(behind).size > 10, what);
                seen.behind++;
            } else if (down > 0.35) {
                assert.ok(over > 0 && pixelsOf(front).size > 10, what);
                assert.equal(under, 0, what);
                seen.front++;
            }
        }
        assert.ok(seen.behind >= 12 && seen.front >= 12, JSON.stringify(seen));
    }
});

// Where the tip of a blade is, in units of the model
const tipOf = (layer, taken, joints) => {
    const thing = THINGS[layer];
    const { tip, frame } = thing.shapes(taken, joints).find(shape => shape.tip !== undefined);
    return within(frame, [tip, 0, 0]);
};
// Where the screen shows the end of what a blow reaches, at an angle on the ground from where the hero looks
const endOfReach = (layer, dir) => {
    const px = HERO_RADIUS_PX + WEAPONS.get(layer).sweep.reachPx;
    const { x, y } = project({ x: px * Math.cos(dir), y: px * Math.sin(dir) });
    return { x, y: y - Constants.BODY_HEIGHT_PX };
};

test('AC2.6: the tip of each blade is at the end of its reach while it crosses, from the one edge of its arc to the other, in 16 directions and in the picture', () => {
    for (const layer of BLADES) for (const clip of [WEAPONS.get(layer).clips.strike, 'bash']) {
        const { halfArcRad } = WEAPONS.get(layer).sweep;
        for (let i = 0; i < CROSSING_FRAMES; i++) for (let direction = 0; direction < 16; direction++) {
            const frame = CLIPS[clip].parts.windup.length + i;
            const taken = POSES[clip][frame];
            const aside = halfArcRad * (1 - 2 * i / (CROSSING_FRAMES - 1));
            const want = endOfReach(layer, 2 * Math.PI * direction / 16 + aside);
            const what = `${layer} in frame ${frame} of ${clip} to ${direction}`;
            const off = hypot(shownAt(tipOf(layer, taken, jointsOf(taken)), direction, 16), want);
            assert.ok(off < 1, `${what}: ${off} px off`);
            // The pixels: one is there, and none is farther out than it and its outline
            const { behind, front } = drawThing(THINGS[layer], clip, direction, frame);
            const places = [...pixelsOf(behind.over(front))].map(text => text.split(',').map(Number))
                .map(([x, y]) => ({ x: x + 0.5 - actorArt.FEET.x, y: y + 0.5 - actorArt.FEET.y }));
            const nearest = Math.min(...places.map(place => hypot(place, want)));
            assert.ok(nearest <= 1, `${what}: the nearest pixel is ${nearest} px off`);
            const out = ({ x, y }) => Math.hypot(x, (y + Constants.BODY_HEIGHT_PX) * 2);
            assert.ok(Math.max(...places.map(out)) <= out(want) + 4, `${what}: ${Math.max(...places.map(out))} of ${out(want)}`);
        }
    }
});

test('AC2.6: in Whirl the tip of each blade goes all the way round, as far out as in a strike', () => {
    for (const layer of BLADES) {
        const angles = [];
        for (let i = 0; i < WHIRL_CROSSING_FRAMES; i++) {
            const taken = POSES.whirl[CLIPS.whirl.parts.windup.length + i];
            const [forward, right] = tipOf(layer, taken, jointsOf(taken));
            angles.push(Math.atan2(right, forward));
            for (let direction = 0; direction < 8; direction++) {
                const tip = shownAt(tipOf(layer, taken, jointsOf(taken)), direction, 8);
                const off = hypot(tip, endOfReach(layer, 2 * Math.PI * direction / 8 + angles.at(-1)));
                assert.ok(off < 1, `${layer} in frame ${i} to ${direction}: ${off} px off`);
            }
        }
        // By a quarter of a turn from each frame to the next
        angles.slice(1).forEach((angle, i) => assert.ok(Math.abs(Math.cos(angles[i] - angle - Math.PI / 2) - 1) < 1e-3, `${angles}`));
    }
});

// A plate on the chest, a helmet and a sleeve on each arm
const suit = {
    hangsOn: 'chest',
    materials: { iron: cloth('#dfe6ee', '#97a3b3', '#4d5765') },
    shapes: (_, { chest, head, arms }) => [
        { ...solids.ball('iron', [0, 0, 0], [6.9, 8.2, 4.2]), frame: chest },
        { ...solids.ball('iron', [0, 0, 6], [5.4, 5.6, 4]), frame: head },
        ...arms.map(({ joint, to }) => solids.limb('iron', joint, to, 2.3)),
    ],
};

test('AC2.5: a suit that is added to the list gets pictures in every frame of every clip, and is hidden where an arm is in front of it', (t) => {
    THINGS.suit = suit;
    t.after(() => { delete THINGS.suit; });
    const { frames, sheet } = generator.drawLayer('suit');
    assert.deepEqual(Object.keys(frames), ['worn']);
    assert.deepEqual(Object.keys(frames.worn), Object.keys(CLIPS));
    for (const [clip, numbers] of Object.entries(frames.worn)) {
        assert.equal(numbers.length, 6 * CLIPS[clip].directions * frameCount(CLIPS[clip]), clip);
        for (let i = 0; i < numbers.length; i += 6) {
            const [x, y, w, h] = numbers.slice(i, i + 4);
            assert.ok(w > 5 && h > 5 && x + w <= sheet.width && y + h <= sheet.height, `${clip} ${i / 6}`);
        }
    }

    // A plate alone, without the sleeves, so that the arms are bare
    const plate = { ...suit, shapes: (taken, joints) => suit.shapes(taken, joints).slice(0, 1) };
    let hidden = 0;
    for (const [clip, frame] of [['guard', 0], ['strike', 6], ['shot', 4], ['cast', 4]]) for (let direction = 0; direction < CLIPS[clip].directions; direction++) {
        const joints = jointsOf(POSES[clip][frame]);
        const view = viewTo(direction, CLIPS[clip].directions);
        // How near each pixel of some shapes is, without an outline
        const seen = shapes => solids.look(shapes, view).seen;
        const arms = seen(joints.arms.flatMap(({ from, joint, to }) => [solids.limb('iron', from, joint, 1.7), solids.limb('iron', joint, to, 1.7)]));
        const bare = seen(plate.shapes(POSES[clip][frame], joints));
        const { worn } = drawThing(plate, clip, direction, frame);
        for (let y = 0; y < worn.height; y++) for (let x = 0; x < worn.width; x++) {
            const at = y * worn.width + x;
            if (!bare[at] || !arms[at] || arms[at].near <= bare[at].near + 0.5) continue;
            hidden++;
            assert.ok(!worn.isSet(x, y), `${clip} to ${direction}: the plate is over an arm at ${x}, ${y}`);
        }
    }
    assert.ok(hidden > 50, `${hidden} pixels of a plate behind an arm`);
});
