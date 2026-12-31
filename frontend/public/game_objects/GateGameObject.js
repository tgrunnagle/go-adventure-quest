import { Constants } from '../Constants.js';
import { GameObjectWithPosition } from './GameObject.js';

const BAR_WIDTH_PX = 4;
const BAR_SPACING_PX = 10;
const LEVER_LENGTH_PX = 18;
const LEVER_TILT_RAD = 0.7; // to the left of upright while the gate is closed, and to the right of it once it is open

// A wall of bars across a way, until a hero opens it for good at its lever. Open, only its frame is left
export class GateGameObject extends GameObjectWithPosition {
    get wall() {
        const { open, pts } = this.serverState;
        return !open && pts?.length > 2 ? pts : null;
    }

    render(canvasCtx) {
        const { pts, open, lever } = this.serverState;
        if (pts?.length > 2) this.drawBars(canvasCtx, pts, open);
        if (lever) this.drawLever(canvasCtx, lever, open);
    }

    drawBars(canvasCtx, pts, isOpen) {
        const [xs, ys] = [pts.map(({ X }) => X), pts.map(({ Y }) => Y)];
        const [left, top] = [Math.min(...xs), Math.min(...ys)];
        const [width, height] = [Math.max(...xs) - left, Math.max(...ys) - top];
        const isWide = width >= height;
        const [length, depth] = isWide ? [width, height] : [height, width];
        // A part of the gate, given by where it is along and across it
        const fill = (along, across, alongPx, acrossPx, color) => {
            canvasCtx.fillStyle = color;
            if (isWide) canvasCtx.fillRect(left + along, top + across, alongPx, acrossPx);
            else canvasCtx.fillRect(left + across, top + along, acrossPx, alongPx);
        };
        if (!isOpen) {
            fill(0, 0, length, depth, Constants.GATE_SHADE_COLOR);
            for (let at = BAR_SPACING_PX / 2; at < length; at += BAR_SPACING_PX) {
                fill(at - BAR_WIDTH_PX / 2, 0, BAR_WIDTH_PX, depth, Constants.GATE_BAR_COLOR);
            }
            fill(0, depth / 2 - BAR_WIDTH_PX / 2, length, BAR_WIDTH_PX, Constants.GATE_BAR_COLOR);
        }
        for (const at of [0, length - BAR_WIDTH_PX]) fill(at, 0, BAR_WIDTH_PX, depth, Constants.GATE_FRAME_COLOR);
    }

    drawLever(canvasCtx, { X, Y }, isOpen) {
        canvasCtx.save();
        canvasCtx.translate(X, Y);
        canvasCtx.fillStyle = Constants.GATE_FRAME_COLOR;
        canvasCtx.fillRect(-8, 0, 16, 7);
        canvasCtx.rotate(isOpen ? LEVER_TILT_RAD : -LEVER_TILT_RAD);
        canvasCtx.fillStyle = Constants.GATE_BAR_COLOR;
        canvasCtx.fillRect(-2, -LEVER_LENGTH_PX, 4, LEVER_LENGTH_PX);
        canvasCtx.fillStyle = isOpen ? Constants.LEVER_OPEN_COLOR : Constants.LEVER_CLOSED_COLOR;
        canvasCtx.fillRect(-4, -LEVER_LENGTH_PX - 4, 8, 8);
        canvasCtx.restore();
    }
}
