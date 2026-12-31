import { project, projectAngle } from '../Camera.js';
import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { boxAround, GameObjectWithPosition } from './GameObject.js';

// The radius of a bolt whose sprite has the size of the other art
const PLAIN_RADIUS_PX = 5;

// What an archer or a hero with a bow shoots in the quest. It flies straight on until the server takes it away
export class BoltGameObject extends GameObjectWithPosition {
    // Its middle on the screen, as high over the ground as the middle of an actor
    middle(timestamp) {
        const { x, y } = project(this.place(timestamp));
        return { x, y: y - Constants.BODY_HEIGHT_PX };
    }

    bodyBox(timestamp) {
        const reach = FRAMES.bolt.w * ART_SCALE / 2 * this.serverState.rad / PLAIN_RADIUS_PX;
        return boxAround(this.middle(timestamp), reach, reach);
    }

    // Over every actor and wall, so that none hides it
    renderOver(canvasCtx, timestamp) {
        const { x, y } = this.middle(timestamp);
        const { dir, rad } = this.serverState;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        if (sprites.isLoaded('quest')) {
            // Its tip is at the front of the circle that hits
            const { w, h } = FRAMES.bolt;
            canvasCtx.rotate(projectAngle(dir));
            canvasCtx.scale(rad / PLAIN_RADIUS_PX, rad / PLAIN_RADIUS_PX);
            sprites.draw(canvasCtx, 'bolt', PLAIN_RADIUS_PX - w * ART_SCALE, -h * ART_SCALE / 2);
        } else {
            canvasCtx.fillStyle = Constants.BOLT_COLOR;
            canvasCtx.beginPath();
            canvasCtx.arc(0, 0, rad, 0, Math.PI * 2);
            canvasCtx.fill();
        }
        canvasCtx.restore();
    }
}
