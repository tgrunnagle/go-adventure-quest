import { groundOval, project } from '../Camera.js';
import { Constants } from '../Constants.js';
import { drawAtScale, drawLabel, GameObjectWithPosition } from './GameObject.js';

const PULSE_MS = 2400;
const POST_WIDTH_PX = 8;
const POST_HEIGHT_PX = 28;
const POST_BELOW_PX = 6; // from its place down to the foot of a post
const LABEL_OFFSET_PX = 34; // from the passage up to the middle of its label

// A place where a hero goes into another zone: a light on the ground between two posts, with the name of that zone
// over it
export class PassageGameObject extends GameObjectWithPosition {
    bodyBox(timestamp) {
        const { x, y } = project(this.place(timestamp));
        const [halfWidth, halfHeight] = groundOval(Constants.PASSAGE_RADIUS_PX);
        return { left: x - halfWidth - POST_WIDTH_PX, top: y - POST_HEIGHT_PX, right: x + halfWidth + POST_WIDTH_PX, bottom: y + halfHeight };
    }

    renderGround(canvasCtx, timestamp) {
        const { x, y } = project(this.place(timestamp));
        const [halfWidth, halfHeight] = groundOval(Constants.PASSAGE_RADIUS_PX);
        const glow = 0.5 + 0.5 * Math.sin(timestamp / PULSE_MS * 2 * Math.PI);

        canvasCtx.fillStyle = `rgba(255, 222, 130, ${(0.2 + 0.15 * glow).toFixed(3)})`;
        for (const size of [1, 0.6]) {
            canvasCtx.beginPath();
            canvasCtx.ellipse(x, y, halfWidth * size, halfHeight * size, 0, 0, Math.PI * 2);
            canvasCtx.fill();
        }
    }

    render(canvasCtx, timestamp) {
        const { x, y } = project(this.place(timestamp));
        const [halfWidth] = groundOval(Constants.PASSAGE_RADIUS_PX);
        for (const side of [-1, 1]) {
            const left = x + side * halfWidth - POST_WIDTH_PX / 2;
            const top = y - POST_HEIGHT_PX + POST_BELOW_PX;
            canvasCtx.fillStyle = Constants.PASSAGE_POST_COLOR;
            canvasCtx.fillRect(left, top, POST_WIDTH_PX, POST_HEIGHT_PX);
            canvasCtx.fillStyle = Constants.PASSAGE_POST_TOP_COLOR;
            canvasCtx.fillRect(left - 2, top - 4, POST_WIDTH_PX + 4, 6);
        }
    }

    renderOver(canvasCtx, timestamp, viewer, gamePxPerOverlayPx) {
        const { x, y } = project(this.place(timestamp));
        const { name } = this.serverState;
        if (name) drawAtScale(canvasCtx, x, y - LABEL_OFFSET_PX, gamePxPerOverlayPx, () => drawLabel(canvasCtx, name));
    }
}
