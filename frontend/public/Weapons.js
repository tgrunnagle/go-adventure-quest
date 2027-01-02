import { Constants } from './Constants.js';

// The part of an attack in which its weapon is raised or drawn (SwingWindup on the server)
export const WINDUP = 'windup';
const RECOVERY = 'recovery';
// The angle of a weapon at rest
export const REST_RAD = 0.9;
// How far back to one side a brute holds its maul while it winds up and charges
export const MAUL_RAISED_RAD = -1.55;

// The angle of a weapon that strikes, from the direction of the actor: raised to one side before the
// blow, across to the other in it, and at rest without one. sec is the time since that part began. A blow goes halfArcRad
// to each side, which is the arc in which it hits, in swingSec
export function weaponAngle(swing, sec, { halfArcRad, swingSec = Constants.ACTOR_SWING_SEC }) {
    if (swing === WINDUP) return -halfArcRad - 0.5;
    if (swing === RECOVERY) return -halfArcRad + 2 * halfArcRad * Math.min(1, sec / swingSec);
    return REST_RAD;
}

// The angle of a weapon that is held up without a blow, and shakes there
const raisedAngle = (sec, { raisedTo }) => raisedTo + 0.15 * Math.sin(sec * 30);

// How a bow with a frame at rest, one half drawn and one fully drawn is held in a part of an attack: it
// points where it shoots, and is fully drawn drawSec after the start of the wind-up, or as a skill says
export const bowPose = ([rest, half, full], drawSec) => (swing, sec, skill = {}) => {
    if (swing && skill.raisedTo !== undefined) return { frame: rest, angle: raisedAngle(sec, skill) };
    if (swing !== WINDUP) return { frame: rest, angle: swing ? 0 : REST_RAD };
    return { frame: sec < (skill.drawSec ?? drawSec) ? half : full, angle: skill.tilt ?? 0 };
};

// How a weapon that sweeps is held. sweep is its halfArcRad, and the swingSec or raisedTo of a skill
export const sweepPose = (frame) => (swing, sec, sweep) => ({
    frame, angle: swing && sweep.raisedTo !== undefined ? raisedAngle(sec, sweep) : weaponAngle(swing, sec, sweep),
});

// The sweep of the melee attack set in items.json, which a blade has unless it has numbers of its own there
export const MELEE_SWEEP = { reachPx: 34, halfArcRad: 1.05 };

// What the client knows of each weapon of a hero, by its ID on the server, in the order in which a hero
// goes through them. name, damage, the least and the most that an attack draws, and attackSet are those of
// backend/pkg/quest/items.json, which a test compares, and so are rangePx, how far the bolts of one that shoots fly, and sweep, for one that sweeps: how far that reaches from the edge of the hero, and how far to each side.
// The weapon is drawn as long as that. sprite is its frame on the ground, pose the frame and the angle in a hero's hands, from the
// direction of the hero, in a part of its attack that began sec ago, and sound that of its strike
export const WEAPONS = new Map([
    ['sword', { name: 'Sword', damage: { min: 22, max: 28 }, attackSet: 'melee', sprite: 'sword', sweep: MELEE_SWEEP, pose: sweepPose('sword'), sound: 'swing' }],
    ['longsword', { name: 'Longsword', damage: { min: 34, max: 56 }, attackSet: 'melee', sprite: 'longsword', sweep: { ...MELEE_SWEEP, reachPx: 46 }, pose: sweepPose('longsword'), sound: 'swing' }],
    ['bow', {
        name: 'Bow', damage: { min: 12, max: 18 }, rangePx: 360, attackSet: 'ranged', sprite: 'heroBow0',
        pose: bowPose(['heroBow0', 'heroBow1', 'heroBow2'], Constants.HERO_BOW_DRAW_SEC), sound: 'shot',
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

// How the attack of each active skill looks and sounds, by its ID: swingSec for weaponAngle(), drawSec until the bow
// is drawn, tilt of the drawn bow from the direction of the hero, raisedTo the angle at which any weapon is held up instead of
// a blow, cast the frame of the flame, the ice or the spark that grows for castSec in front of a hero that casts a spell, and its sound. The reach
// and the arc of a sweep are in Progression.js
export const SKILL_LOOKS = new Map([
    ['bash', { swingSec: 0.16, sound: 'bash' }],
    ['whirl', { swingSec: 0.28, sound: 'whirl' }],
    ['heavy', { drawSec: 0.35, sound: 'heavy' }],
    ['volley', { drawSec: 0.12, tilt: 0.35, sound: 'volley' }],
    ['challenge', { raisedTo: -1.2, sound: 'challenge' }],
    // The weapon is out of the way, behind the hero
    ['firebolt', { raisedTo: 1.9, cast: 'firebolt', castSec: 0.3, sound: 'firebolt' }],
    ['fireball', { raisedTo: 2.6, cast: 'fireball', castSec: 0.45, sound: 'fireball' }],
    ['icebolt', { raisedTo: 1.6, cast: 'icebolt', castSec: 0.3, sound: 'icebolt' }],
    ['nova', { raisedTo: -2.2, sound: 'nova' }],
    ['lightning', { raisedTo: 2.3, cast: 'lightning', castSec: 0.35, sound: 'lightning' }],
    ['chain', { raisedTo: -1.7, cast: 'lightning', castSec: 0.4, sound: 'chain' }],
]);

// What a hero has without an item (defaultWeapon in items.json)
export const DEFAULT_WEAPON = 'sword';

// A weapon by its ID. One that this client does not know looks like a sword, and is called by its ID
export function weaponOf(id = DEFAULT_WEAPON) {
    return WEAPONS.get(id) ?? { ...WEAPONS.get(DEFAULT_WEAPON), name: String(id), damage: null, attackSet: null };
}
