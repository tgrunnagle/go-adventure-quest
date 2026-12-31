import { Constants } from './Constants.js';

// The part of an attack in which its weapon is raised or drawn (SwingWindup on the server)
export const WINDUP = 'windup';
const RECOVERY = 'recovery';

// The angle of a weapon that strikes, from the direction of the actor: raised to one side before the
// blow, across to the other in it, and at rest without one. sec is the time since that part began
export function weaponAngle(swing, sec) {
    const arc = Constants.ACTOR_SWING_ARC_RAD;
    if (swing === WINDUP) return -arc - 0.5;
    if (swing === RECOVERY) return -arc + 2 * arc * Math.min(1, sec / Constants.ACTOR_SWING_SEC);
    return 0.9;
}

// How a bow with a frame at rest, one half drawn and one fully drawn is held in a part of an attack: it
// points where it shoots, and is fully drawn drawSec after the start of the wind-up
export const bowPose = ([rest, half, full], drawSec) => (swing, sec) => {
    if (swing !== WINDUP) return { frame: rest, angle: swing ? 0 : weaponAngle('', sec) };
    return { frame: sec < drawSec ? half : full, angle: 0 };
};

const swordPose = (frame) => (swing, sec) => ({ frame, angle: weaponAngle(swing, sec) });

// What the client knows of each weapon of a hero, by its ID on the server, in the order in which a hero
// goes through them. name, damage and attackSet are those of backend/pkg/quest/items.json, which a test
// compares. sprite is its frame on the ground, pose the frame and the angle in a hero's hands, from the
// direction of the hero, in a part of its attack that began sec ago, and sound that of its attack
export const WEAPONS = new Map([
    ['sword', { name: 'Sword', damage: 25, attackSet: 'melee', sprite: 'sword', pose: swordPose('sword'), sound: 'swing' }],
    ['longsword', { name: 'Longsword', damage: 35, attackSet: 'melee', sprite: 'longsword', pose: swordPose('longsword'), sound: 'swing' }],
    ['bow', {
        name: 'Bow', damage: 15, attackSet: 'ranged', sprite: 'heroBow0',
        pose: bowPose(['heroBow0', 'heroBow1', 'heroBow2'], Constants.HERO_BOW_DRAW_SEC), sound: 'shot',
    }],
    ['greatsword', { name: 'Greatsword', damage: 50, attackSet: 'melee', sprite: 'greatsword', pose: swordPose('greatsword'), sound: 'swing' }],
]);

// What a hero has without an item (defaultWeapon in items.json)
export const DEFAULT_WEAPON = 'sword';

// A weapon by its ID. One that this client does not know looks like a sword, and is called by its ID
export function weaponOf(id = DEFAULT_WEAPON) {
    return WEAPONS.get(id) ?? { ...WEAPONS.get(DEFAULT_WEAPON), name: String(id), damage: null, attackSet: null };
}
