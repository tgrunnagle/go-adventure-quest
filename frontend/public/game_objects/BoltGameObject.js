import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { GameObjectWithPosition } from './GameObject.js';

// What an archer or a hero with a bow shoots in the quest. It flies straight on until the server takes it away
export class BoltGameObject extends GameObjectWithPosition {
    // Over every actor, so that none hides it
    get layer() {
        return 3;
    }

    render(canvasCtx, timestamp) {
        const { predictedX: x, predictedY: y } = this.interpPosition(timestamp);
        const { dir, rad } = this.serverState;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        if (sprites.isLoaded('quest')) {
            // Its tip is at the front of the circle that hits
            const { w, h } = FRAMES.bolt;
            canvasCtx.rotate(dir);
            sprites.draw(canvasCtx, 'bolt', rad - w * ART_SCALE, -h * ART_SCALE / 2);
        } else {
            canvasCtx.fillStyle = Constants.BOLT_COLOR;
            canvasCtx.beginPath();
            canvasCtx.arc(0, 0, rad, 0, Math.PI * 2);
            canvasCtx.fill();
        }
        canvasCtx.restore();
    }
}
