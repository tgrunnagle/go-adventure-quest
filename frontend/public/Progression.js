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

const SKILLS = SKILL_TREES.flatMap(({ skills }) => skills);

// Points by their IDs, from a text of the server such as 'str:2,con:1'
function parsePoints(text) {
    return new Map((text || '').split(',').filter(Boolean).map(part => part.split(':')).map(([id, points]) => [id, Number(points)]));
}

const sumOf = (points) => [...points.values()].reduce((sum, n) => sum + n, 0);

// The damage that a hero does with a weapon of an attack set, rounded as on the server: halves up. hero is its state on
// the server
export function damageOf(hero, damage, attackSet) {
    const spent = parsePoints(hero.attrs);
    const ranks = parsePoints(hero.skills);
    const given = [
        ...[...ATTRIBUTES].map(([id, { perPoint }]) => ({ ...perPoint, points: spent.get(id) ?? 0 })),
        ...SKILLS.map(({ skill, perRank }) => ({ ...perRank, points: ranks.get(skill) ?? 0 })),
    ].filter(give => give.attackSet === attackSet);
    const percent = given.reduce((sum, { points, damagePercent }) => sum + points * damagePercent, 100);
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

// What a rank of a skill gives, for people: what it is of, and how much
function rankGives({ attackSet, damagePercent, healthPercent, staminaPercent, guardStaminaPercent }, rank) {
    return [
        damagePercent && [`+${rank * damagePercent}%`, `${attackSet} damage`],
        healthPercent && [`+${rank * healthPercent}%`, 'health'],
        staminaPercent && [`+${rank * staminaPercent}%`, 'stamina'],
        guardStaminaPercent && [`\u2212${rank * guardStaminaPercent}%`, 'stamina for a blocked blow'],
    ].filter(Boolean);
}

// What the learned skills need of one attribute or skill, most first, as { name, needs }: the name of the skill, and the
// value or the rank
function neededFrom(ranks, isIt) {
    return SKILLS.filter(({ skill }) => ranks.get(skill) > 0)
        .flatMap(({ name, needs = [] }) => needs.filter(isIt).map(({ value, rank }) => ({ name, needs: value ?? rank })))
        .sort((a, b) => b.needs - a.needs);
}

// What a hero has not that a skill needs, for people
function missingFor({ needs = [] }, valueOf, ranks) {
    return needs.map(({ attribute, value, skill, rank }) => {
        if (attribute) return valueOf(attribute) < value && `Needs ${value} ${ATTRIBUTES.get(attribute).name}`;
        const { name } = SKILLS.find(known => known.skill === skill);
        return (ranks.get(skill) ?? 0) < rank && `Needs ${name}${rank > 1 ? ` ${rank}` : ''}`;
    }).filter(Boolean);
}

// What the window of a hero shows: { level, free, attributes, freeSkills, trees }. free and freeSkills are how many points
// of each kind are free.
// - Of an attribute { id, name, value, points, gives, canLower, heldBy }: heldBy says which learned skill needs the last point
// - Of a tree { name, skills }, and of a skill { id, name, rank, lastRank, now, next, canLearn, missing, canUnlearn, heldBy }:
//   what it gives at this rank and the next, and what the hero has not that it needs
// heldBy is null if nothing does. What the client does not know has its ID as its name, and null for what it gives. Such
// skills are in a tree of their own
export function heroSheet(hero) {
    const spent = parsePoints(hero.attrs);
    const ranks = parsePoints(hero.skills);
    const levels = hero.lvl - 1;
    const valueOf = (id) => (ATTRIBUTES.get(id)?.start ?? UNKNOWN_START) + (spent.get(id) ?? 0);

    const unknown = [...spent.keys()].filter(id => !ATTRIBUTES.has(id));
    const attributes = [...ATTRIBUTES.keys(), ...unknown].map((id) => {
        const { name = id, perPoint } = ATTRIBUTES.get(id) ?? {};
        const points = spent.get(id) ?? 0;
        const value = valueOf(id);
        const holder = neededFrom(ranks, ({ attribute }) => attribute === id).find(({ needs }) => value <= needs);
        return {
            id, name, value, points, gives: perPoint ? givenBy(perPoint, points) : null,
            canLower: points > 0 && !holder, heldBy: holder ? `${holder.name} needs ${holder.needs}` : null,
        };
    });

    const freeSkills = Math.max(0, SKILL_POINTS_PER_LEVEL * levels - sumOf(ranks));
    const rowOf = (known) => {
        const { skill: id, name, lastRank, perRank } = known;
        const rank = ranks.get(id) ?? 0;
        const missing = missingFor(known, valueOf, ranks);
        const holder = neededFrom(ranks, ({ skill }) => skill === id).find(({ needs }) => rank <= needs);
        return {
            id, name, rank, lastRank,
            now: rankGives(perRank, rank).map(([amount, what]) => `${amount} ${what}`).join(', '),
            next: rank < lastRank ? rankGives(perRank, rank + 1).map(([amount]) => amount).join(', ') : null,
            canLearn: freeSkills > 0 && rank < lastRank && missing.length === 0, missing,
            canUnlearn: rank > 0 && !holder, heldBy: holder ? `${holder.name} needs rank ${holder.needs}` : null,
        };
    };
    const trees = SKILL_TREES.map(({ name, skills }) => ({ name, skills: skills.map(rowOf) }));
    const others = [...ranks].filter(([id]) => !SKILLS.some(({ skill }) => skill === id)).map(([id, rank]) => ({
        id, name: id, rank, lastRank: null, now: null, next: null, canLearn: freeSkills > 0, missing: [], canUnlearn: true, heldBy: null,
    }));
    if (others.length > 0) trees.push({ name: 'Other', skills: others });

    return { level: hero.lvl, free: Math.max(0, POINTS_PER_LEVEL * levels - sumOf(spent)), attributes, freeSkills, trees };
}
