import { ArrowGameObject } from './ArrowGameObject.js';
import { BlockGameObject } from './BlockGameObject.js';
import { PlayerGameObject } from './PlayerGameObject.js';

// The class that holds and draws each type of object the server sends: its objectType -> a
// subclass of GameObject (see GameObject.js, which has what GameStateManager calls)
export const RENDERERS = new Map([
    ['player', PlayerGameObject],
    ['block', BlockGameObject],
    ['arrow', ArrowGameObject],
]);
