import { ArrowGameObject } from './ArrowGameObject.js';
import { BoltGameObject } from './BoltGameObject.js';
import { CheckpointGameObject } from './CheckpointGameObject.js';
import { EnemyGameObject, HeroGameObject } from './ActorGameObject.js';
import { BlockGameObject } from './BlockGameObject.js';
import { ItemGameObject } from './ItemGameObject.js';
import { PlayerGameObject } from './PlayerGameObject.js';

// The class that holds and draws each type of object the server sends: its objectType -> a
// subclass of GameObject (see GameObject.js, which has what GameStateManager calls)
export const RENDERERS = new Map([
    ['player', PlayerGameObject],
    ['block', BlockGameObject],
    ['arrow', ArrowGameObject],
    ['hero', HeroGameObject],
    ['enemy', EnemyGameObject],
    ['checkpoint', CheckpointGameObject],
    ['bolt', BoltGameObject],
    ['item', ItemGameObject],
]);
