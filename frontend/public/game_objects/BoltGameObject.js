import { project, projectAngle, projectedLength } from '../Camera.js';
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

    // Draws along its way around a point of the screen, as long as the projection shows that way and as large as its
    // radius says. draw(from, to) draws between two places on the x axis: its end, and its tip, which is at the front of the
    // circle that hits
    drawAlong(canvasCtx, { x, y }, draw) {
        const { dir, rad } = this.serverState;
        const size = rad / PLAIN_RADIUS_PX;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.rotate(projectAngle(dir));
        canvasCtx.scale(size * projectedLength(dir), size);
        draw(PLAIN_RADIUS_PX - FRAMES.bolt.w * ART_SCALE, PLAIN_RADIUS_PX);
        canvasCtx.restore();
    }

    // Its shadow, straight below it
    renderGround(canvasCtx, timestamp) {
        this.drawAlong(canvasCtx, project(this.place(timestamp)), (from, to) => {
            canvasCtx.fillStyle = Constants.BOLT_SHADOW_COLOR;
            canvasCtx.beginPath();
            canvasCtx.ellipse((from + to) / 2, 0, (to - from) / 2, Constants.BOLT_SHADOW_PX / 2, 0, 0, Math.PI * 2);
            canvasCtx.fill();
        });
    }

    render(canvasCtx, timestamp) {
        const middle = this.middle(timestamp);
        if (sprites.isLoaded('quest')) {
            this.drawAlong(canvasCtx, middle, (from) => sprites.draw(canvasCtx, 'bolt', from, -FRAMES.bolt.h * ART_SCALE / 2));
            return;
        }
        canvasCtx.fillStyle = Constants.BOLT_COLOR;
        canvasCtx.beginPath();
        canvasCtx.arc(middle.x, middle.y, this.serverState.rad, 0, Math.PI * 2);
        canvasCtx.fill();
    }
}
