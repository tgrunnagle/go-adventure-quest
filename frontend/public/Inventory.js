import { Constants } from './Constants.js';
import { DEFAULT_WEAPON, WEAPONS, weaponOf } from './Weapons.js';

const itemsOf = (gameObjects) => Object.values(gameObjects).filter(({ serverState }) => serverState.objectType === 'item');

const ORDER = [...WEAPONS.keys()];
// Weapons that the client does not know come last
const orderOf = ({ kind }) => ORDER.includes(kind) ? ORDER.indexOf(kind) : ORDER.length;

// The weapons that a hero can fight with: the sword, whose id is '', and what it holds, always in the same
// order, as { id, name, damage, attackSet, isEquipped }. hero is its state on the server
export function weaponsOf(gameObjects, hero) {
    const held = itemsOf(gameObjects).map(({ serverState }) => serverState).filter(({ own }) => own === hero.id)
        .sort((a, b) => orderOf(a) - orderOf(b) || (a.id < b.id ? -1 : 1));
    return [{ id: '', kind: DEFAULT_WEAPON }, ...held].map(({ id, kind }) => {
        const { name, damage, attackSet } = weaponOf(kind);
        return { id, name, damage, attackSet, isEquipped: id === (hero.eq ?? '') };
    });
}

// The item on the ground that a hero would pick up, or null. A wall may hide it, which only the server knows
export function itemInReach(gameObjects, hero) {
    if (hero?.serverState.objectType !== 'hero' || hero.serverState.dead) return null;
    const distance = ({ serverState: { x, y } }) => Math.hypot(x - hero.serverState.x, y - hero.serverState.y);
    return itemsOf(gameObjects)
        .filter(item => !item.serverState.own && distance(item) <= Constants.PICKUP_PX)
        .reduce((nearest, item) => (nearest && distance(nearest) <= distance(item) ? nearest : item), null);
}
