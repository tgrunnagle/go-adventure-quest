import { project } from '../Camera.js';
import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { GameObjectWithPosition } from './GameObject.js';

const FIRE_FRAME_MS = 180;
const FIRE_BELOW_PX = 8; // from its place down to the lower edge of its stones

// A fire where heroes that touched it come back to life. It burns for the one who will come back there.
export class CheckpointGameObject extends GameObjectWithPosition {
    bodyBox(timestamp) {
        const { x, y } = project(this.place(timestamp));
        const { w, h } = FRAMES.fireOut;
        const bottom = y + FIRE_BELOW_PX;
        return { left: x - w * ART_SCALE / 2, top: bottom - h * ART_SCALE, right: x + w * ART_SCALE / 2, bottom };
    }

    render(canvasCtx, timestamp, viewer) {
        const { id } = this.serverState;
        const { x, y } = project(this.place(timestamp));
        const isLit = viewer?.serverState.cp === id;
        if (!sprites.isLoaded('quest')) {
            canvasCtx.fillStyle = isLit ? '#ffb03a' : '#6b6157';
            canvasCtx.beginPath();
            canvasCtx.arc(x, y, Constants.BLOCK_CELL_PX / 2, 0, Math.PI * 2);
            canvasCtx.fill();
            return;
        }
        const frame = isLit ? `fireLit${Math.floor(timestamp / FIRE_FRAME_MS) % 2}` : 'fireOut';
        const { left, top } = this.bodyBox(timestamp);
        sprites.draw(canvasCtx, frame, left, top);
    }
}
