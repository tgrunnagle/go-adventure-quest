import { GameObject } from './GameObject.js';

// A part of the walls. GameStateManager has them all drawn: their shadows with the ground by BlockLayer, and the walls
// themselves among the other objects by Walls
export class BlockGameObject extends GameObject {
    get isBlock() {
        return true;
    }

    get wall() {
        return this.serverState.pts?.length > 2 ? this.serverState.pts : null;
    }
}
