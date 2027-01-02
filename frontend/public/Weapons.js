import { wrapAngle } from './Aim.js';
import { isFullyDrawn, raisedShare, RECOVERY, sweepAt, WINDUP } from './Animation.js';

// The angle of a weapon at rest
export const REST_RAD = 0.9;
// How far back to one side a brute holds its maul while it winds up and charges
export const MAUL_RAISED_RAD = -1.55;

// The angle of a weapon that strikes, from the direction of the actor, at a progress of a part of the attack, from 0 to 1. In the
// wind-up it goes up to one side, the shorter way. Then it crosses to the other, halfArcRad to each side, which is the
// arc in which it hits, and comes back to where it is at rest
export function weaponAngle(swing, progress, { halfArcRad }) {
    if (swing === WINDUP) return REST_RAD + wrapAngle(-halfArcRad - 0.5 - REST_RAD) * raisedShare(progress);
    if (swing === RECOVERY) {
        const { crossed, returned } = sweepAt(progress);
        return -halfArcRad + 2 * halfArcRad * crossed + (REST_RAD - halfArcRad) * returned;
    }
    return REST_RAD;
}

// The angle of a weapon that is held up without a blow, and shakes there, three times to a side in each part
const raisedAngle = (progress, { raisedTo }) => raisedTo + 0.15 * Math.sin(progress * 3 * Math.PI);

// How a bow with a frame at rest, one half drawn and one fully drawn is held at a progress of a part of an attack: it
// points where it shoots, or as a skill says
export const bowPose = ([rest, half, full]) => (swing, progress, skill = {}) => {
    if (swing && skill.raisedTo !== undefined) return { frame: rest, angle: raisedAngle(progress, skill) };
    if (swing !== WINDUP) return { frame: rest, angle: swing ? 0 : REST_RAD };
    return { frame: isFullyDrawn(progress) ? full : half, angle: skill.tilt ?? 0 };
};

// How a weapon that sweeps is held. sweep is its halfArcRad, and the raisedTo of a skill
export const sweepPose = (frame) => (swing, progress, sweep) => ({
    frame, angle: swing && sweep.raisedTo !== undefined ? raisedAngle(progress, sweep) : weaponAngle(swing, progress, sweep),
});

// The sweep of the melee attack set in items.json, which a blade has unless it has numbers of its own there
export const MELEE_SWEEP = { reachPx: 34, halfArcRad: 1.05 };

// What the client knows of each weapon of a hero, by its ID on the server, in the order in which a hero
// goes through them. name, damage, the least and the most that an attack draws, and attackSet are those of
// backend/pkg/quest/items.json, which a test compares, and so are rangePx, how far the bolts of one that shoots fly, and sweep, for one that sweeps: how far that reaches from the edge of the hero, and how far to each side.
// The weapon is drawn as long as that. sprite is its frame on the ground, pose the frame and the angle in a hero's hands, from the
// direction of the hero, at a progress of a part of its attack, and sound that of its strike
export const WEAPONS = new Map([
    ['sword', { name: 'Sword', damage: { min: 22, max: 28 }, attackSet: 'melee', sprite: 'sword', sweep: MELEE_SWEEP, pose: sweepPose('sword'), sound: 'swing' }],
    ['longsword', { name: 'Longsword', damage: { min: 34, max: 56 }, attackSet: 'melee', sprite: 'longsword', sweep: { ...MELEE_SWEEP, reachPx: 46 }, pose: sweepPose('longsword'), sound: 'swing' }],
    ['bow', {
        name: 'Bow', damage: { min: 12, max: 18 }, rangePx: 360, attackSet: 'ranged', sprite: 'heroBow0',
        pose: bowPose(['heroBow0', 'heroBow1', 'heroBow2']), sound: 'shot',
    }],
    ['greatsword', {
        name: 'Greatsword', damage: { min: 50, max: 90 }, attackSet: 'melee', sprite: 'greatsword',
        sweep: { reachPx: 60, halfArcRad: 1.3 }, pose: sweepPose('greatsword'), sound: 'swing',
    }],
    ['mace', {
        name: 'Mace', damage: { min: 70, max: 100 }, attackSet: 'melee', sprite: 'bellMace',
        sweep: { reachPx: 50, halfArcRad: 1.2 }, pose: sweepPose('bellMace'), sound: 'swing',
    }],
]);

// How the attack of each active skill looks and sounds, by its ID: tilt of the drawn bow from the direction of
// the hero, raisedTo the angle at which any weapon is held up instead of a blow, cast the frame of the flame, the ice or the spark
// that grows in the wind-up in front of a hero that casts a spell, and its sound. The reach
// and the arc of a sweep are in Progression.js
export const SKILL_LOOKS = new Map([
    ['bash', { sound: 'bash' }],
    ['whirl', { sound: 'whirl' }],
    ['heavy', { sound: 'heavy' }],
    ['volley', { tilt: 0.35, sound: 'volley' }],
    ['challenge', { raisedTo: -1.2, sound: 'challenge' }],
    // The weapon is out of the way, behind the hero
    ['firebolt', { raisedTo: 1.9, cast: 'firebolt', sound: 'firebolt' }],
    ['fireball', { raisedTo: 2.6, cast: 'fireball', sound: 'fireball' }],
    ['icebolt', { raisedTo: 1.6, cast: 'icebolt', sound: 'icebolt' }],
    ['nova', { raisedTo: -2.2, sound: 'nova' }],
    ['lightning', { raisedTo: 2.3, cast: 'lightning', sound: 'lightning' }],
    ['chain', { raisedTo: -1.7, cast: 'lightning', sound: 'chain' }],
]);

// What a hero has without an item (defaultWeapon in items.json)
export const DEFAULT_WEAPON = 'sword';

// A weapon by its ID. One that this client does not know looks like a sword, and is called by its ID
export function weaponOf(id = DEFAULT_WEAPON) {
    return WEAPONS.get(id) ?? { ...WEAPONS.get(DEFAULT_WEAPON), name: String(id), damage: null, attackSet: null };
}
