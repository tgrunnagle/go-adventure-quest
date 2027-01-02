import { Constants } from './Constants.js';

const distanceTo = (hero, { serverState: { x, y } }) => Math.hypot(x - hero.serverState.x, y - hero.serverState.y);

// The first ring of places where heroes arrive at a fire is as far away as the reach, so this leaves room for rounding
const ROUNDING_PX = 1e-6;

// The fire beside which a hero can travel, or null: the nearest in reach, if the hero lives and has touched another one
export function fireToTravelFrom(gameObjects, hero) {
    if (hero?.serverState.objectType !== 'hero' || hero.serverState.dead) return null;
    const fire = Object.values(gameObjects)
        .filter(object => object.serverState.objectType === 'checkpoint' && distanceTo(hero, object) <= Constants.TRAVEL_PX + ROUNDING_PX)
        .sort((a, b) => distanceTo(hero, a) - distanceTo(hero, b))[0];
    return fire && firesOf(hero).some(id => id !== fire.serverState.id) ? fire : null;
}

// The travels that a hero can begin, as { here, fires, isHunted }: the ID of the fire beside it, those of all that it has
// touched, and whether an enemy is after it, so that it cannot. Null where it cannot travel at all
export function readTravel(gameObjects, hero) {
    const fire = fireToTravelFrom(gameObjects, hero);
    return fire && { here: fire.serverState.id, fires: firesOf(hero), isHunted: Boolean(hero.serverState.hunted) };
}

// From the state key fires, a text with commas
function firesOf(hero) {
    return (hero.serverState.fires ?? '').split(',').filter(Boolean);
}
