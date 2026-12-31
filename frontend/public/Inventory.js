import { Constants } from './Constants.js';
import { damageOf } from './Progression.js';
import { DEFAULT_WEAPON, WEAPONS, weaponOf } from './Weapons.js';

const itemsOf = (gameObjects) => Object.values(gameObjects).filter(({ serverState }) => serverState.objectType === 'item');

const ORDER = [...WEAPONS.keys()];
// Weapons that the client does not know come last
const orderOf = ({ kind }) => ORDER.includes(kind) ? ORDER.indexOf(kind) : ORDER.length;

// The weapons that a hero can fight with: the sword, whose id is '', and what it holds, always in the same
// order, as { id, name, damage, attackSet, isEquipped }. damage is that of this hero, with its attributes and its skills, or null for a
// weapon that the client does not know. hero is its state on the server
export function weaponsOf(gameObjects, hero) {
    const held = itemsOf(gameObjects).map(({ serverState }) => serverState).filter(({ own }) => own === hero.id)
        .sort((a, b) => orderOf(a) - orderOf(b) || (a.id < b.id ? -1 : 1));
    return [{ id: '', kind: DEFAULT_WEAPON }, ...held].map(({ id, kind }) => {
        const { name, damage, attackSet } = weaponOf(kind);
        return { id, name, damage: damage === null ? null : damageOf(hero, damage, attackSet), attackSet, isEquipped: id === (hero.eq ?? '') };
    });
}

// The item on the ground that a hero would pick up, or null: the nearest, and of several at one distance the
// one with the smallest ID, as on the server. A wall may hide it, which only the server knows
export function itemInReach(gameObjects, hero) {
    if (hero?.serverState.objectType !== 'hero' || hero.serverState.dead) return null;
    const distance = ({ serverState: { x, y } }) => Math.hypot(x - hero.serverState.x, y - hero.serverState.y);
    return itemsOf(gameObjects)
        .filter(item => !item.serverState.own && distance(item) <= Constants.PICKUP_PX)
        .sort((a, b) => distance(a) - distance(b) || (a.serverState.id < b.serverState.id ? -1 : 1))[0] ?? null;
}
