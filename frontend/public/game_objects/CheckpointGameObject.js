import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { GameObjectWithPosition } from './GameObject.js';

const FIRE_FRAME_MS = 180;

// A fire where heroes that touched it come back to life. It burns for the one who will come back there.
export class CheckpointGameObject extends GameObjectWithPosition {
    render(canvasCtx, timestamp, viewer) {
        const { id, x, y } = this.serverState;
        const isLit = viewer?.serverState.cp === id;
        if (!sprites.isLoaded('quest')) {
            canvasCtx.fillStyle = isLit ? '#ffb03a' : '#6b6157';
            canvasCtx.beginPath();
            canvasCtx.arc(x, y, Constants.BLOCK_CELL_PX / 2, 0, Math.PI * 2);
            canvasCtx.fill();
            return;
        }
        const frame = isLit ? `fireLit${Math.floor(timestamp / FIRE_FRAME_MS) % 2}` : 'fireOut';
        const { w, h } = FRAMES[frame];
        sprites.draw(canvasCtx, frame, x - w * ART_SCALE / 2, y - h * ART_SCALE / 2);
    }
}
