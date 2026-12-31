// How experience gives levels, and levels attributes and skills: the numbers of backend/pkg/quest/progression.json, which a test compares
export const LAST_LEVEL = 20;
export const XP_FACTOR = 20;

// The experience in all with which a level begins: from level L to the next takes XP_FACTOR * L * (L + 1)
export function levelStart(level) {
    let xp = 0;
    for (let l = 1; l < level; l++) xp += XP_FACTOR * l * (l + 1);
    return xp;
}

// Which part of the way from its level to the next a hero has gone, from 0 to 1. At the last level it is 1
export function levelShare(level, xp) {
    if (level >= LAST_LEVEL) return 1;
    const start = levelStart(level);
    return Math.max(0, Math.min(1, (xp - start) / (levelStart(level + 1) - start)));
}

// How many attribute points each level after the first gives
export const POINTS_PER_LEVEL = 3;

// The attributes of a hero by their IDs on the server, in the order in which the window shows them. Each point adds one
// to start, and gives what perPoint says: damagePercent is for the weapons of attackSet
export const ATTRIBUTES = new Map([
    ['str', { name: 'Strength', start: 10, perPoint: { attackSet: 'melee', damagePercent: 1 } }],
    ['dex', { name: 'Dexterity', start: 10, perPoint: { attackSet: 'ranged', damagePercent: 1 } }],
    ['con', { name: 'Constitution', start: 10, perPoint: { health: 2, stamina: 1 } }],
]);
const UNKNOWN_START = 10;

// How many skill points each level after the first gives
export const SKILL_POINTS_PER_LEVEL = 1;

// The skill trees, in the order in which the window shows them. A skill has an ID on the server, and each rank gives what
// perRank says: damagePercent is for the weapons of attackSet, and guardStaminaPercent is how much less a blocked blow
// costs. needs are what a hero has to have for any rank: a value of an attribute, or a rank of a skill before it
export const SKILL_TREES = [
    { name: 'Blade', skills: [
        { skill: 'edge', name: 'Sharp Edge', lastRank: 5, perRank: { attackSet: 'melee', damagePercent: 8 } },
    ] },
    { name: 'Bow', skills: [
        { skill: 'flight', name: 'True Flight', lastRank: 5, perRank: { attackSet: 'ranged', damagePercent: 8 } },
    ] },
    { name: 'Endurance', skills: [
        { skill: 'vigor', name: 'Vigor', lastRank: 5, perRank: { healthPercent: 8 } },
        { skill: 'breath', name: 'Deep Breath', lastRank: 5, perRank: { staminaPercent: 6 } },
        { skill: 'bulwark', name: 'Bulwark', lastRank: 5, perRank: { guardStaminaPercent: 6 }, needs: [{ attribute: 'con', value: 20 }, { skill: 'vigor', rank: 1 }] },
    ] },
];

// The points that a hero has spent, by the IDs of the attributes, from a text such as 'str:2,con:1'. hero is its state
// on the server
function spentOf(hero) {
    return new Map((hero.attrs || '').split(',').filter(Boolean).map(part => part.split(':')).map(([id, points]) => [id, Number(points)]));
}

// The damage that a hero does with a weapon of an attack set, rounded as on the server: halves up
export function damageOf(hero, damage, attackSet) {
    let percent = 100;
    for (const [id, points] of spentOf(hero)) {
        const { perPoint } = ATTRIBUTES.get(id) ?? {};
        if (perPoint?.attackSet === attackSet) percent += points * perPoint.damagePercent;
    }
    return Math.floor((damage * percent + 50) / 100);
}

// What points spent on an attribute give, for people
function givenBy({ attackSet, damagePercent, health, stamina }, points) {
    return [
        damagePercent && `+${points * damagePercent}% ${attackSet} damage`,
        health && `+${points * health} health`,
        stamina && `+${points * stamina} stamina`,
    ].filter(Boolean).join(', ');
}

// What the window of a hero shows: { level, free, attributes }, with how many points are free, and for each attribute
// { id, name, value, points, gives }. One that the client does not know has its ID as its name, and gives is null
export function heroSheet(hero) {
    const spent = spentOf(hero);
    const unknown = [...spent.keys()].filter(id => !ATTRIBUTES.has(id));
    const attributes = [...ATTRIBUTES.keys(), ...unknown].map((id) => {
        const { name = id, start = UNKNOWN_START, perPoint } = ATTRIBUTES.get(id) ?? {};
        const points = spent.get(id) ?? 0;
        return { id, name, value: start + points, points, gives: perPoint ? givenBy(perPoint, points) : null };
    });
    const free = POINTS_PER_LEVEL * (hero.lvl - 1) - [...spent.values()].reduce((sum, points) => sum + points, 0);
    return { level: hero.lvl, free: Math.max(0, free), attributes };
}
