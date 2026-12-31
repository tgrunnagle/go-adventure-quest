// How experience gives levels: the numbers of backend/pkg/quest/progression.json, which a test compares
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
