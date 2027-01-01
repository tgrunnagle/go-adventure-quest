import { BoltGameObject } from './BoltGameObject.js';
import { CheckpointGameObject } from './CheckpointGameObject.js';
import { EnemyGameObject, HeroGameObject } from './ActorGameObject.js';
import { BlockGameObject } from './BlockGameObject.js';
import { GateGameObject } from './GateGameObject.js';
import { ItemGameObject } from './ItemGameObject.js';
import { NpcGameObject } from './NpcGameObject.js';
import { PassageGameObject } from './PassageGameObject.js';

// The class that holds and draws each type of object the server sends: its objectType -> a
// subclass of GameObject (see GameObject.js, which has what GameStateManager calls)
export const RENDERERS = new Map([
    ['block', BlockGameObject],
    ['hero', HeroGameObject],
    ['enemy', EnemyGameObject],
    ['checkpoint', CheckpointGameObject],
    ['bolt', BoltGameObject],
    ['item', ItemGameObject],
    ['passage', PassageGameObject],
    ['gate', GateGameObject],
    ['npc', NpcGameObject],
]);
