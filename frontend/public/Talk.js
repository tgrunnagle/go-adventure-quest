import { Constants } from './Constants.js';

// The NPC with whom a hero would talk, or null: the nearest in reach, and of several at one distance the one with the
// smallest ID. A wall may be between them, which only the server knows
export function npcInReach(gameObjects, hero) {
    if (hero?.serverState.objectType !== 'hero' || hero.serverState.dead) return null;
    const distance = ({ serverState: { x, y } }) => Math.hypot(x - hero.serverState.x, y - hero.serverState.y);
    return Object.values(gameObjects)
        .filter(npc => npc.serverState.objectType === 'npc' && distance(npc) <= Constants.TALK_PX)
        .sort((a, b) => distance(a) - distance(b) || (a.serverState.id < b.serverState.id ? -1 : 1))[0] ?? null;
}

// The line that a hero has, from the state key talk of its server state, as { name, text, choices }, where a choice is
// { id, text }. Null without a conversation
export function readTalk(gameObjects, talk) {
    if (!talk) return null;
    const { npc, text, choices } = JSON.parse(talk);
    return { name: gameObjects[npc]?.serverState.name ?? '', text, choices };
}
