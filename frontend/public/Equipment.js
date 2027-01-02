import { weaponOf } from './Weapons.js';

// What of its equipment a hero is drawn with: for each thing a function that gives, for the state of a hero, its layer and
// where that hangs, or null if the hero has no such thing. What hangs on a hand has pictures of what is behind the body and of
// what is in front of it. Everything else is worn: it has one, which is between the body and what is in front of that. Of
// several that are worn a later one is over an earlier one
export const EQUIPMENT = [
    ({ wpn }) => ({ layer: weaponOf(wpn).layer, hangsOn: 'hand' }),
];

export const equippedBy = (hero) => EQUIPMENT.map(thingOf => thingOf(hero)).filter(Boolean);
