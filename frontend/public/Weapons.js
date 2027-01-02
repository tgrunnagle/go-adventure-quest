import { wrapAngle } from './Aim.js';
import { isFullyDrawn, raisedShare, RECOVERY, sweepAt, WINDUP } from './Animation.js';

// The radius of a hero on the ground, from whose edge its blade reaches (radiusPx of the hero in backend/pkg/quest/kinds.json, which a test
// compares)
export const HERO_RADIUS_PX = 14;

// The weapons of enemies, which are flat pictures that turn around them. Those of heroes are drawn in the poses of the hero.
//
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

// How a bow with a frame at rest, one half drawn and one fully drawn is held at a progress of a part of an attack: it
// points where it shoots
export const bowPose = ([rest, half, full]) => (swing, progress) => {
    if (swing !== WINDUP) return { frame: rest, angle: swing ? 0 : REST_RAD };
    return { frame: isFullyDrawn(progress) ? full : half, angle: 0 };
};

// How a weapon that sweeps is held. sweep has its halfArcRad
export const sweepPose = (frame) => (swing, progress, sweep) => ({ frame, angle: weaponAngle(swing, progress, sweep) });

// The sweep of the melee attack set in items.json, which a blade has unless it has numbers of its own there
export const MELEE_SWEEP = { reachPx: 34, halfArcRad: 1.05 };

// What the client knows of each weapon of a hero, by its ID on the server, in the order in which a hero goes through them.
// name, damage, the least and the most that an attack draws, and attackSet are those of backend/pkg/quest/items.json, which a
// test compares, and so are rangePx, how far the bolts of one that shoots fly, and sweep, for one that sweeps: how far that
// reaches from the edge of the hero, and how far to each side. scripts/hero.js makes the weapon as long as that. sprite is its
// frame on the ground, layer its pictures in the hands of a hero (ACTOR_FRAMES), clips the clips (Clips.js) in which a hero
// strikes with it, stands and walks, and sound that of its strike
const ONE_HAND = { stand: 'stand', walk: 'walk', strike: 'strike' };
const TWO_HANDS = { stand: 'standTwo', walk: 'walkTwo', strike: 'strikeTwo' };
export const WEAPONS = new Map([
    ['sword', { name: 'Sword', damage: { min: 22, max: 28 }, attackSet: 'melee', sprite: 'sword', layer: 'sword', sweep: MELEE_SWEEP, clips: ONE_HAND, sound: 'swing' }],
    ['longsword', {
        name: 'Longsword', damage: { min: 34, max: 56 }, attackSet: 'melee', sprite: 'longsword', layer: 'longsword',
        sweep: { ...MELEE_SWEEP, reachPx: 46 }, clips: ONE_HAND, sound: 'swing',
    }],
    ['bow', {
        name: 'Bow', damage: { min: 12, max: 18 }, rangePx: 360, attackSet: 'ranged', sprite: 'bow', layer: 'bow',
        clips: { ...ONE_HAND, strike: 'shot' }, sound: 'shot',
    }],
    ['greatsword', {
        name: 'Greatsword', damage: { min: 50, max: 90 }, attackSet: 'melee', sprite: 'greatsword', layer: 'greatsword',
        sweep: { reachPx: 60, halfArcRad: 1.3 }, clips: TWO_HANDS, sound: 'swing',
    }],
]);

// How the attack of each active skill looks and sounds, by its ID: its clip, if it is not that of a strike with the weapon, cast the frame of the
// flame, the ice or the spark that grows in the wind-up in front of a hero that casts a spell, and its sound. A blade
// goes as far in Bash and in Whirl as in a strike
export const SKILL_LOOKS = new Map([
    ['bash', { clip: 'bash', sound: 'bash' }],
    ['whirl', { clip: 'whirl', sound: 'whirl' }],
    ['heavy', { sound: 'heavy' }],
    ['volley', { sound: 'volley' }],
    ['challenge', { clip: 'raise', sound: 'challenge' }],
    ['firebolt', { clip: 'cast', cast: 'firebolt', sound: 'firebolt' }],
    ['fireball', { clip: 'cast', cast: 'fireball', sound: 'fireball' }],
    ['icebolt', { clip: 'cast', cast: 'icebolt', sound: 'icebolt' }],
    ['nova', { clip: 'raise', sound: 'nova' }],
    ['lightning', { clip: 'cast', cast: 'lightning', sound: 'lightning' }],
    ['chain', { clip: 'raise', cast: 'lightning', sound: 'chain' }],
]);

// What a hero has without an item (defaultWeapon in items.json)
export const DEFAULT_WEAPON = 'sword';

// A weapon by its ID. One that this client does not know looks like a sword, and is called by its ID
export function weaponOf(id = DEFAULT_WEAPON) {
    return WEAPONS.get(id) ?? { ...WEAPONS.get(DEFAULT_WEAPON), name: String(id), damage: null, attackSet: null };
}
