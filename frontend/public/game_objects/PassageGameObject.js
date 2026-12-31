import { Constants } from '../Constants.js';
import { GameObjectWithPosition } from './GameObject.js';

const PULSE_MS = 2400;
const POST_WIDTH_PX = 8;
const POST_HEIGHT_PX = 28;
const LABEL_OFFSET_PX = 34; // from the passage up to the middle of its label

// A place where a hero goes into another zone: a light on the ground between two posts, with the name of that zone
// over it
export class PassageGameObject extends GameObjectWithPosition {
    render(canvasCtx, timestamp) {
        const { x, y, name } = this.serverState;
        const radius = Constants.PASSAGE_RADIUS_PX;
        const glow = 0.5 + 0.5 * Math.sin(timestamp / PULSE_MS * 2 * Math.PI);

        canvasCtx.fillStyle = `rgba(255, 222, 130, ${(0.2 + 0.15 * glow).toFixed(3)})`;
        for (const size of [1, 0.6]) {
            canvasCtx.beginPath();
            canvasCtx.ellipse(x, y, radius * size, radius * size * 0.6, 0, 0, Math.PI * 2);
            canvasCtx.fill();
        }
        for (const side of [-1, 1]) {
            const left = x + side * radius - POST_WIDTH_PX / 2;
            const top = y - POST_HEIGHT_PX + 6;
            canvasCtx.fillStyle = Constants.PASSAGE_POST_COLOR;
            canvasCtx.fillRect(left, top, POST_WIDTH_PX, POST_HEIGHT_PX);
            canvasCtx.fillStyle = Constants.PASSAGE_POST_TOP_COLOR;
            canvasCtx.fillRect(left - 2, top - 4, POST_WIDTH_PX + 4, 6);
        }

        if (!name) return;
        canvasCtx.font = Constants.ITEM_PROMPT_FONT;
        canvasCtx.textAlign = 'center';
        canvasCtx.textBaseline = 'middle';
        const width = canvasCtx.measureText(name).width + 12;
        const middle = y - LABEL_OFFSET_PX;
        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(x - width / 2, middle - 10, width, 20);
        canvasCtx.fillStyle = Constants.HUD_TEXT_COLOR;
        canvasCtx.fillText(name, x, middle);
    }
}
