import { Constants } from './Constants.js';
import { MELEE_SWEEP, weaponOf } from './Weapons.js';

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
    ['int', { name: 'Intelligence', start: 10, perPoint: { mana: 2 } }],
]);
const UNKNOWN_START = 10;

// How many skill points each level after the first gives
export const SKILL_POINTS_PER_LEVEL = 1;

// How much shorter the cooldown of an active skill is, and how much less it costs, for each point on the attribute of its
// tree, in percent
export const ACTIVE_PER_POINT = { cooldownPercent: 0.5, costPercent: 0.25 };

// The skill trees, in the order in which the window shows them. A passive skill has an ID on the server, and each rank
// gives what perRank says: damagePercent is for the weapons of attackSet, guardStaminaPercent is how much less a blocked
// blow costs, manaBackPercent how much more mana comes back in a second, slowMs how much longer slows last, and spellPercent
// how much more damage the spells of its tree do. An active one has an attack that works with
// the weapons of its attackSet: damagePercent of the damage of the weapon at rank 1, damagePercentPerRank more for each further rank, and more for each rank of the skill of its synergy. perPoint
// is what a point on the attribute of the tree gives its attack. One without an attackSet works with any weapon. That is a
// taunt: it heals, at rank 1 as much as its attack says and healPerRank more for each further rank, and taunts within
// tauntRadiusPx. Or it is a spell, which costs mana in place of stamina. Its damage is not that of the weapon: damage at rank
// 1, damagePerRank more for each further rank and for each rank of the skill of its synergy, and then damagePercent more for
// each point. One with an explosionRadiusPx harms all enemies so near to where its bolt ends, one with slowMs slows those that it
// harms, the bolt of one that goesThrough flies on, one that sweeps harms all around, and a chain strikes the nearest enemy ahead
// within chainFirstPx, and then the nearest within chainNextPx of the last, until there are chainStrikes. needs are what a hero has
// to have for any rank: a value of an attribute, or a rank of a skill before it
export const SKILL_TREES = [
    { name: 'Blade', attribute: 'str', skills: [
        { skill: 'edge', name: 'Sharp Edge', lastRank: 5, perRank: { attackSet: 'melee', damagePercent: 8 } },
        { skill: 'bash', name: 'Bash', lastRank: 5, active: {
            attackSet: 'melee', stamina: 25, cooldownMs: 4000, damagePercent: 150, damagePercentPerRank: 25, staggerMs: 600,
            attack: { mechanic: 'sweep', windupMs: 300, recoveryMs: 400, reachPx: 34, halfArcRad: 1.05 },
        } },
        { skill: 'whirl', name: 'Whirl', lastRank: 5, needs: [{ attribute: 'str', value: 20 }, { skill: 'bash', rank: 1 }], active: {
            attackSet: 'melee', stamina: 35, cooldownMs: 6000, damagePercent: 110, damagePercentPerRank: 15,
            synergy: { skill: 'bash', damagePercentPerRank: 5 }, perPoint: { reachPx: 0.5 },
            attack: { mechanic: 'sweep', windupMs: 220, recoveryMs: 380, reachPx: 40, halfArcRad: 3.1416 },
        } },
    ] },
    { name: 'Bow', attribute: 'dex', skills: [
        { skill: 'flight', name: 'True Flight', lastRank: 5, perRank: { attackSet: 'ranged', damagePercent: 8 } },
        { skill: 'heavy', name: 'Heavy Shot', lastRank: 5, active: {
            attackSet: 'ranged', stamina: 25, cooldownMs: 4000, damagePercent: 200, damagePercentPerRank: 30, perPoint: { boltRangePx: 2 },
            attack: { mechanic: 'shot', windupMs: 500, recoveryMs: 400, boltRadiusPx: 8, boltSpeedPxPerSec: 520, boltRangePx: 420 },
        } },
        { skill: 'volley', name: 'Volley', lastRank: 5, needs: [{ attribute: 'dex', value: 20 }, { skill: 'heavy', rank: 1 }], active: {
            attackSet: 'ranged', stamina: 28, cooldownMs: 6000, damagePercent: 70, damagePercentPerRank: 10,
            synergy: { skill: 'heavy', damagePercentPerRank: 3 }, perPoint: { boltRangePx: 2 }, bolts: 3, boltsApartRad: 0.2,
            attack: { mechanic: 'shot', windupMs: 300, recoveryMs: 400, boltRadiusPx: 5, boltSpeedPxPerSec: 420, boltRangePx: 360 },
        } },
    ] },
    { name: 'Endurance', attribute: 'con', skills: [
        { skill: 'vigor', name: 'Vigor', lastRank: 5, perRank: { healthPercent: 8 } },
        { skill: 'breath', name: 'Deep Breath', lastRank: 5, perRank: { staminaPercent: 6 } },
        { skill: 'bulwark', name: 'Bulwark', lastRank: 5, perRank: { guardStaminaPercent: 6 }, needs: [{ attribute: 'con', value: 20 }, { skill: 'vigor', rank: 1 }] },
        { skill: 'challenge', name: 'Challenge', lastRank: 5, active: {
            stamina: 30, cooldownMs: 30000, healPerRank: 5, perPoint: { heal: 0.5, tauntRadiusPx: 2 },
            attack: { mechanic: 'taunt', windupMs: 300, recoveryMs: 300, heal: 20, tauntRadiusPx: 260, tauntMs: 6000 },
        } },
    ] },
    { name: 'Fire', attribute: 'int', skills: [
        { skill: 'warmth', name: 'Warmth', lastRank: 5, perRank: { manaBackPercent: 15 } },
        { skill: 'firebolt', name: 'Firebolt', lastRank: 5, active: {
            mana: 12, cooldownMs: 1500, damage: 30, damagePerRank: 8, perPoint: { damagePercent: 1 },
            attack: { mechanic: 'shot', windupMs: 300, recoveryMs: 300, boltRadiusPx: 6, boltSpeedPxPerSec: 380, boltRangePx: 380 },
        } },
        { skill: 'fireball', name: 'Fireball', lastRank: 5, needs: [{ attribute: 'int', value: 20 }, { skill: 'firebolt', rank: 1 }], active: {
            mana: 25, cooldownMs: 4000, damage: 35, damagePerRank: 9, synergy: { skill: 'firebolt', damagePerRank: 3 }, perPoint: { damagePercent: 1 },
            attack: { mechanic: 'shot', windupMs: 450, recoveryMs: 400, boltRadiusPx: 9, boltSpeedPxPerSec: 320, boltRangePx: 380, explosionRadiusPx: 60 },
        } },
    ] },
    { name: 'Frost', attribute: 'int', skills: [
        { skill: 'chill', name: 'Deep Chill', lastRank: 5, perRank: { slowMs: 400 } },
        { skill: 'icebolt', name: 'Ice Bolt', lastRank: 5, active: {
            mana: 12, cooldownMs: 2000, damage: 20, damagePerRank: 6, slowMs: 2000, perPoint: { damagePercent: 1 },
            attack: { mechanic: 'shot', windupMs: 300, recoveryMs: 300, boltRadiusPx: 6, boltSpeedPxPerSec: 360, boltRangePx: 380 },
        } },
        { skill: 'nova', name: 'Frost Nova', lastRank: 5, needs: [{ attribute: 'int', value: 20 }, { skill: 'icebolt', rank: 1 }], active: {
            mana: 25, cooldownMs: 6000, damage: 15, damagePerRank: 5, slowMs: 2000, synergy: { skill: 'icebolt', damagePerRank: 2 }, perPoint: { damagePercent: 1 },
            attack: { mechanic: 'sweep', windupMs: 350, recoveryMs: 400, reachPx: 100, halfArcRad: 3.1416 },
        } },
    ] },
    { name: 'Lightning', attribute: 'int', skills: [
        { skill: 'storm', name: 'Storm Mastery', lastRank: 5, perRank: { spellPercent: 8 } },
        { skill: 'lightning', name: 'Lightning', lastRank: 5, active: {
            mana: 14, cooldownMs: 2500, damage: 22, damagePerRank: 6, goesThrough: true, perPoint: { damagePercent: 1 },
            attack: { mechanic: 'shot', windupMs: 350, recoveryMs: 300, boltRadiusPx: 5, boltSpeedPxPerSec: 900, boltRangePx: 400 },
        } },
        { skill: 'chain', name: 'Chain Lightning', lastRank: 5, needs: [{ attribute: 'int', value: 20 }, { skill: 'lightning', rank: 1 }], active: {
            mana: 28, cooldownMs: 6000, damage: 28, damagePerRank: 7, synergy: { skill: 'lightning', damagePerRank: 3 }, perPoint: { damagePercent: 1 },
            attack: { mechanic: 'chain', windupMs: 400, recoveryMs: 400, halfArcRad: 0.5, chainFirstPx: 240, chainNextPx: 120, chainStrikes: 3 },
        } },
    ] },
];

const SKILLS = SKILL_TREES.flatMap(({ name: tree, attribute, skills }) => skills.map(skill => ({ ...skill, tree, attribute })));

const ACTIVE_SKILLS = SKILLS.filter(({ active }) => active);

// How many slots a hero has for its active skills, which the keys 1 to 4 and four controls of a controller use
export const SLOT_COUNT = 4;

// Whether an active skill works with the weapons of an attack set. One that the client does not know works with none
export function worksWith(id, attackSet) {
    const known = ACTIVE_SKILLS.find(({ skill }) => skill === id);
    return Boolean(known) && (!known.active.attackSet || known.active.attackSet === attackSet);
}

// What is left of a cost or a cooldown with points on the attribute of the tree, each of which takes so many percent off
const leftOf = (points, percent) => (100 - points * percent) / 100;

// How much mana a spell costs a hero whose points are attrs, as in its state, or null for a skill that is no spell
export function manaCostOf(attrs, id) {
    const known = ACTIVE_SKILLS.find(({ skill }) => skill === id);
    if (!known?.active.mana) return null;
    return known.active.mana * leftOf(parsePoints(attrs).get(known.attribute) ?? 0, ACTIVE_PER_POINT.costPercent);
}

// Whether so much mana pays for a cost. Sums of parts of it are not exact, as on the server (manaRounding)
export const hasManaFor = (mana, cost) => mana + 1e-9 >= cost;

// How far away a hero taunts enemies with a skill, or null for one that does not taunt
export function tauntRadiusOf(hero, id) {
    const known = ACTIVE_SKILLS.find(({ skill }) => skill === id);
    if (!known?.active.attack.tauntRadiusPx) return null;
    const { active: { attack, perPoint }, attribute } = known;
    return attack.tauntRadiusPx + (parsePoints(hero.attrs).get(attribute) ?? 0) * perPoint.tauntRadiusPx;
}

// How far a hero strikes all around with a spell, from its edge, or null for a skill that is none that sweeps
export function novaReachOf(id) {
    const known = ACTIVE_SKILLS.find(({ skill }) => skill === id);
    return known?.active.mana && known.active.attack.mechanic === 'sweep' ? known.active.attack.reachPx : null;
}

// The IDs of the skills in the slots of a hero, from the first one on, with null for an empty one
export function slotsOf(hero) {
    const ids = (hero.bar ?? '').split(',');
    return Array.from({ length: SLOT_COUNT }, (_, i) => ids[i] || null);
}

// The sweep of an active skill of a hero, as that of a weapon in Weapons.js and with what the weapon in hand has more than
// its attack set, as on the server (Attack.follow()), or null for a shot, a spell, which
// no weapon strikes, or a skill that the client does not know
export function sweepOfSkill(hero, id) {
    const known = ACTIVE_SKILLS.find(({ skill }) => skill === id);
    if (known?.active.attack.mechanic !== 'sweep' || known.active.mana) return null;
    const { attribute, active: { attack: { reachPx, halfArcRad }, perPoint } } = known;
    const points = parsePoints(hero.attrs).get(attribute) ?? 0;
    const sweep = weaponOf(hero.wpn).sweep ?? MELEE_SWEEP;
    return {
        reachPx: reachPx + sweep.reachPx - MELEE_SWEEP.reachPx + points * (perPoint?.reachPx ?? 0),
        // To each side it goes half a turn at most
        halfArcRad: Math.min(Math.PI, halfArcRad + sweep.halfArcRad - MELEE_SWEEP.halfArcRad),
    };
}

// Numbers by the IDs of what they are of, from a text of the server: points or ranks such as 'str:2,con:1', or the ends
// of cooldowns such as 'bash:1234'
export function parsePoints(text) {
    return new Map((text || '').split(',').filter(Boolean).map(part => part.split(':')).map(([id, points]) => [id, Number(points)]));
}

// How long the attacks of a hero take now, from the text of the server (timesText): of a weapon by its ID, and of an active
// skill with a weapon by both, such as 'sword+bash', as { windupMs, recoveryMs, cooldownMs }. The last is of a skill only
export function parseTimes(text) {
    return new Map((text || '').split(',').filter(Boolean).map(part => part.split(':')).map(([id, windupMs, recoveryMs, cooldownMs]) => (
        [id, { windupMs: Number(windupMs), recoveryMs: Number(recoveryMs), ...(cooldownMs && { cooldownMs: Number(cooldownMs) }) }]
    )));
}

// The cooldown of a skill of a hero as `times` has it, or null if no weapon that the hero has can use the skill. It is the same
// with each of them
const cooldownOf = (hero, skill) => [...parseTimes(hero.times)].find(([id]) => id.endsWith(`+${skill}`))?.[1].cooldownMs ?? null;

// The cooldowns of a hero as its page shows them. Each keeps the length that it had as it began, so that what is left of it
// does not jump when a point is moved meanwhile
export class Cooldowns {
    // By the ID of the skill: when it ends on the sim clock, its length or null, whether the server has left it out of `cd`
    // since, whether it has shown that it runs, and the time of the page at which it then showed that it is over, or null
    known = new Map();

    // Notes a new state of the hero
    note(hero) {
        const ends = parsePoints(hero.cd);
        for (const [skill, endMs] of ends) {
            if (this.known.get(skill)?.endMs === endMs) continue;
            this.known.set(skill, { endMs, lengthMs: cooldownOf(hero, skill), isSeen: false, readyMs: null });
        }
        // The server leaves out one that is over when the next begins, maybe before a frame has shown its end
        for (const [skill, cooldown] of this.known) cooldown.isGone = !ends.has(skill);
    }

    // Goes on to a time of the page that shows a sim time
    show(nowMs, simMs) {
        if (simMs === null) return;
        for (const [skill, cooldown] of this.known) {
            if (simMs >= cooldown.endMs) {
                if (cooldown.isSeen) cooldown.readyMs ??= nowMs;
            } else if (cooldown.isGone) {
                this.known.delete(skill); // A reset took it back
            } else {
                cooldown.isSeen = true;
            }
        }
    }

    // How much of the cooldown of a skill is left, from 1 to 0
    shareLeft(skill, simMs) {
        const { endMs, lengthMs, isGone } = this.known.get(skill) ?? {};
        if (simMs === null || isGone || !(endMs > simMs)) return 0;
        return lengthMs ? Math.min(1, (endMs - simMs) / lengthMs) : 1;
    }

    // Whether a skill has just got ready
    isFlashing(skill, nowMs) {
        const readyMs = this.known.get(skill)?.readyMs ?? null;
        return readyMs !== null && nowMs - readyMs < Constants.HUD_SKILL_READY_MS;
    }
}

const sumOf = (points) => [...points.values()].reduce((sum, n) => sum + n, 0);

// What the attributes and the passive skills of a hero make of the damage of a weapon of an attack set, in percent. hero
// is its state on the server, as in all that follows
function damagePercentOf(hero, attackSet) {
    const spent = parsePoints(hero.attrs);
    const ranks = parsePoints(hero.skills);
    const given = [
        ...[...ATTRIBUTES].map(([id, { perPoint }]) => ({ ...perPoint, points: spent.get(id) ?? 0 })),
        ...SKILLS.filter(({ perRank }) => perRank).map(({ skill, perRank }) => ({ ...perRank, points: ranks.get(skill) ?? 0 })),
    ].filter(give => give.attackSet === attackSet);
    return given.reduce((sum, { points, damagePercent }) => sum + points * damagePercent, 100);
}

// A range with something done to both of its ends
const mapRange = ({ min, max }, change) => ({ min: change(min), max: change(max) });

// A range for people, such as 22\u201328, or one number if both ends are equal
export const rangeText = ({ min, max }) => (min === max ? String(min) : `${min}\u2013${max}`);

// The range of the damage that a hero does with a weapon of an attack set whose range is damage, each end rounded as on the
// server: halves up
export function damageOf(hero, damage, attackSet) {
    const percent = damagePercentOf(hero, attackSet);
    return mapRange(damage, drawn => Math.floor((drawn * percent + 50) / 100));
}

// What an active skill does at a rank with a weapon of its attack set: the range of the damage of its blow or of each of its
// bolts, as one draw counts for all of them
function activeDamage(hero, { active }, weaponDamage, rank) {
    if (rank === 0) return { min: 0, max: 0 };
    const { attackSet, damagePercent, damagePercentPerRank, synergy } = active;
    const given = synergy ? (parsePoints(hero.skills).get(synergy.skill) ?? 0) * synergy.damagePercentPerRank : 0;
    const percent = damagePercent + (rank - 1) * damagePercentPerRank + given;
    const ofHero = damagePercentOf(hero, attackSet);
    return mapRange(weaponDamage, drawn => Math.floor((drawn * ofHero * percent + 5000) / 10000));
}

// What an active skill costs and how long it cools down with points on the attribute of its tree, for people. The cooldown of
// one that the hero has learned is what the server says, which it does only for a weapon that the hero has
function costOf(hero, { skill, active: { stamina, mana, cooldownMs } }, points) {
    const left = leftOf(points, ACTIVE_PER_POINT.costPercent);
    const cost = mana ? `${Number((mana * left).toFixed(1))} mana` : `${Math.ceil(stamina * left)} stamina`;
    const isLearned = parsePoints(hero.skills).get(skill) > 0;
    const coolsMs = isLearned ? cooldownOf(hero, skill) : cooldownMs * leftOf(points, ACTIVE_PER_POINT.cooldownPercent);
    return coolsMs === null ? cost : `${cost}, ${Number((coolsMs / 1000).toFixed(2))} s cooldown`;
}

// What all ranks of a hero give of a number that a passive skill has for each rank. isIt says which skills count
const givenByRanks = (hero, number, isIt = () => true) => {
    const ranks = parsePoints(hero.skills);
    return SKILLS.filter(known => known.perRank?.[number] && isIt(known)).reduce((sum, { skill, perRank }) => sum + (ranks.get(skill) ?? 0) * perRank[number], 0);
};

// activeRow() of a spell. Its cost and its cooldown are the same at every rank
function spellRow(hero, known, rank) {
    const { tree, attribute, active, lastRank } = known;
    const { damage, damagePerRank, synergy, perPoint, attack, slowMs, goesThrough } = active;
    const points = parsePoints(hero.attrs).get(attribute) ?? 0;
    const given = synergy ? (parsePoints(hero.skills).get(synergy.skill) ?? 0) * synergy.damagePerRank : 0;
    const percent = 100 + points * perPoint.damagePercent + givenByRanks(hero, 'spellPercent', passive => passive.tree === tree);
    // Rounded as on the server: halves up
    const damageAt = (atRank) => (atRank === 0 ? 0
        : Math.floor(((damage + (atRank - 1) * damagePerRank + given) * percent + 50) / 100));
    return {
        now: `${damageAt(rank)} damage`,
        next: rank < lastRank ? damageAt(rank + 1) : null,
        details: [
            synergy && `+${given} from ${SKILLS.find(({ skill }) => skill === synergy.skill).name}, ${synergy.damagePerRank} for each rank`,
            attack.explosionRadiusPx && `Explodes within ${attack.explosionRadiusPx} px`,
            attack.mechanic === 'sweep' && `Hits all enemies within ${attack.reachPx} px`,
            goesThrough && 'Flies through enemies',
            attack.mechanic === 'chain' && `Strikes up to ${attack.chainStrikes} enemies: one within ${attack.chainFirstPx} px, and then each within ${attack.chainNextPx} px of the last`,
            slowMs && `Slows for ${(slowMs + givenByRanks(hero, 'slowMs')) / 1000} s`,
            costOf(hero, known, points),
        ].filter(Boolean).join('. '),
        needsWeapon: null,
    };
}

// activeRow() of a skill that heals and taunts
function tauntRow(hero, known, rank) {
    const { skill, attribute, active, lastRank } = known;
    const points = parsePoints(hero.attrs).get(attribute) ?? 0;
    const heal = (atRank) => (atRank === 0 ? 0 : active.attack.heal + (atRank - 1) * active.healPerRank + Math.floor(points * active.perPoint.heal));
    return {
        now: `Heals ${heal(rank)}`,
        next: rank < lastRank ? heal(rank + 1) : null,
        details: `Taunts enemies within ${tauntRadiusOf(hero, skill)} px for ${active.attack.tauntMs / 1000} s. ${costOf(hero, known, points)}`,
        needsWeapon: null,
    };
}

// What the window shows of an active skill at a rank, as { now, next, details, needsWeapon }, for people
function activeRow(hero, known, rank) {
    const { attribute, active, lastRank } = known;
    const { attackSet, bolts, synergy } = active;
    if (active.mana) return spellRow(hero, known, rank);
    if (!attackSet) return tauntRow(hero, known, rank);
    const weapon = weaponOf(hero.wpn);
    const points = parsePoints(hero.attrs).get(attribute) ?? 0;
    const damage = (atRank) => `${bolts ? `${bolts} \u00d7 ` : ''}${rangeText(activeDamage(hero, known, weapon.damage, atRank))}`;
    const isRight = weapon.attackSet === attackSet;
    const from = synergy && SKILLS.find(({ skill }) => skill === synergy.skill).name;
    return {
        now: isRight ? `${damage(rank)} damage` : null,
        next: isRight && rank < lastRank ? damage(rank + 1) : null,
        details: [
            synergy && `+${(parsePoints(hero.skills).get(synergy.skill) ?? 0) * synergy.damagePercentPerRank}% from ${from}, ${synergy.damagePercentPerRank}% for each rank`,
            costOf(hero, known, points),
        ].filter(Boolean).join('. '),
        needsWeapon: isRight ? null : `Needs a ${attackSet} weapon`,
    };
}

// The slots of a hero as the bar shows them, as { key, id, name, isDimmed, secondsLeft, shareLeft }. id and name are null for an
// empty one, isDimmed is whether the hero has the wrong weapon for the skill, or no stamina, or for a spell too little mana, and
// `secondsLeft` and `shareLeft` say what is left of its cooldown at `simMs`. `cooldowns` is the Cooldowns of the hero, which
// gives `shareLeft`
export function skillSlots(hero, simMs, cooldowns) {
    const ends = parsePoints(hero.cd);
    const canPay = (id) => {
        const mana = manaCostOf(hero.attrs, id);
        return mana === null ? hero.st > 0 : hasManaFor(hero.mp, mana);
    };
    return slotsOf(hero).map((id, i) => ({
        key: String(i + 1),
        id,
        name: id && (ACTIVE_SKILLS.find(({ skill }) => skill === id)?.name ?? id),
        isDimmed: !worksWith(id, weaponOf(hero.wpn).attackSet) || !canPay(id),
        secondsLeft: simMs === null ? 0 : Math.max(0, Math.ceil(((ends.get(id) ?? 0) - simMs) / 1000)),
        shareLeft: cooldowns.shareLeft(id, simMs),
    }));
}

// What points spent on an attribute give, for people
function givenBy({ attackSet, damagePercent, health, stamina, mana }, points) {
    return [
        damagePercent && `+${points * damagePercent}% ${attackSet} damage`,
        health && `+${points * health} health`,
        stamina && `+${points * stamina} stamina`,
        mana && `+${points * mana} mana`,
    ].filter(Boolean).join(', ');
}

// What a rank of a skill of a tree gives, for people: what it is of, and how much
function rankGives({ tree, perRank }, rank) {
    const { attackSet, damagePercent, healthPercent, staminaPercent, guardStaminaPercent, manaBackPercent, slowMs, spellPercent } = perRank;
    return [
        damagePercent && [`+${rank * damagePercent}%`, `${attackSet} damage`],
        healthPercent && [`+${rank * healthPercent}%`, 'health'],
        staminaPercent && [`+${rank * staminaPercent}%`, 'stamina'],
        guardStaminaPercent && [`\u2212${rank * guardStaminaPercent}%`, 'stamina for a blocked blow'],
        manaBackPercent && [`+${rank * manaBackPercent}%`, 'mana back per second'],
        slowMs && [`+${rank * slowMs / 1000} s`, 'for each slow'],
        spellPercent && [`+${rank * spellPercent}%`, `damage of ${tree} spells`],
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
// - Of a tree { name, skills }, and of a skill { id, name, rank, lastRank, now, next, details, needsWeapon,
//   canLearn, missing, canUnlearn, heldBy, slots }: what it gives at this rank and the next, and what the hero has not that
//   it needs. details are of an active skill only, needsWeapon is what it says with a weapon that it does not work with, and
//   slots is for each slot whether it has the skill, or null for one that cannot be in a slot or is not learned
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
            ...(perRank ? {
                now: rankGives(known, rank).map(([amount, what]) => `${amount} ${what}`).join(', '),
                next: rank < lastRank ? rankGives(known, rank + 1).map(([amount]) => amount).join(', ') : null,
                details: null, needsWeapon: null,
            } : activeRow(hero, known, rank)),
            canLearn: freeSkills > 0 && rank < lastRank && missing.length === 0, missing,
            canUnlearn: rank > 0 && !holder, heldBy: holder ? `${holder.name} needs rank ${holder.needs}` : null,
            slots: known.active && rank > 0 ? slotsOf(hero).map(slot => slot === id) : null,
        };
    };
    const trees = SKILL_TREES.map(({ name, skills }) => ({ name, skills: skills.map(({ skill }) => rowOf(SKILLS.find(known => known.skill === skill))) }));
    const others = [...ranks].filter(([id]) => !SKILLS.some(({ skill }) => skill === id)).map(([id, rank]) => ({
        id, name: id, rank, lastRank: null, now: null, next: null, details: null, needsWeapon: null, canLearn: freeSkills > 0, missing: [], canUnlearn: true, heldBy: null, slots: null,
    }));
    if (others.length > 0) trees.push({ name: 'Other', skills: others });

    return { level: hero.lvl, free: Math.max(0, POINTS_PER_LEVEL * levels - sumOf(spent)), attributes, freeSkills, trees };
}
