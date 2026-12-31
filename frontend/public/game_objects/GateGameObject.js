import { project, tracePlaces } from '../Camera.js';
import { Constants } from '../Constants.js';
import { GameObjectWithPosition } from './GameObject.js';

const PART_PX = Constants.BLOCK_CELL_PX; // along the gate, for each part of it
const BARS_PER_PART = 2;
const BAR_WIDTH_PX = 3;
const RAILS_AT_PX = [10, 36]; // the lower edges of the bars across, from the ground up
const POST_WIDTH_PX = 6;
const LEVER_LENGTH_PX = 18;
const LEVER_WIDTH_PX = 16;
const LEVER_TILT_RAD = 0.7; // to the left of upright while the gate is closed, and to the right of it once it is open

// A wall of bars across a way, until a hero opens it for good at its lever. Open, only its posts are left
export class GateGameObject extends GameObjectWithPosition {
    get wall() {
        const { open, pts } = this.serverState;
        return !open && pts?.length > 2 ? pts : null;
    }

    // The two ends of the line in the middle of the gate, from which its bars rise
    ends() {
        const { pts } = this.serverState;
        const [xs, ys] = [pts.map(({ X }) => X), pts.map(({ Y }) => Y)];
        const [left, right, top, bottom] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
        const [x, y] = [(left + right) / 2, (top + bottom) / 2];
        return right - left >= bottom - top ? [{ x: left, y }, { x: right, y }] : [{ x, y: top }, { x, y: bottom }];
    }

    // The gate is as long as a way is wide, so a hero can be in front of one end and behind the other. Each cell of it
    // is a part of its own, and so are its posts and the lever
    parts() {
        const { pts, open, lever } = this.serverState;
        const parts = [];
        const add = (place, render, box = null) => parts.push({ depth: place.x + place.y, box, render });
        if (pts?.length > 2) {
            const [from, to] = this.ends();
            const count = Math.max(1, Math.round((to.x - from.x + to.y - from.y) / PART_PX));
            const at = (part) => ({ x: from.x + (to.x - from.x) * part / count, y: from.y + (to.y - from.y) * part / count });
            for (let i = 0; i < count && !open; i++) add(at(i + 0.5), canvasCtx => this.drawBars(canvasCtx, project(at(i)), project(at(i + 1))));
            for (const end of [from, to]) add(end, canvasCtx => this.drawPost(canvasCtx, project(end)));
        }
        if (lever) {
            const place = { x: lever.X, y: lever.Y };
            const { x, y } = project(place);
            const halfWidth = LEVER_WIDTH_PX / 2;
            add(place, canvasCtx => this.drawLever(canvasCtx, x, y, open),
                { left: x - halfWidth, top: y - LEVER_LENGTH_PX, right: x + halfWidth, bottom: y + 7 });
        }
        return parts;
    }

    // The shade on the ground that a closed gate stands on
    renderGround(canvasCtx) {
        if (!this.wall) return;
        canvasCtx.fillStyle = Constants.GATE_SHADE_COLOR;
        canvasCtx.beginPath();
        tracePlaces(canvasCtx, this.wall.map(({ X, Y }) => ({ x: X, y: Y })));
        canvasCtx.fill();
    }

    // The bars between two places of the screen
    drawBars(canvasCtx, from, to) {
        const height = Constants.GATE_HEIGHT_PX;
        canvasCtx.fillStyle = Constants.GATE_BAR_COLOR;
        for (const up of RAILS_AT_PX) {
            canvasCtx.beginPath();
            canvasCtx.moveTo(from.x, from.y - up);
            canvasCtx.lineTo(to.x, to.y - up);
            canvasCtx.lineTo(to.x, to.y - up - BAR_WIDTH_PX);
            canvasCtx.lineTo(from.x, from.y - up - BAR_WIDTH_PX);
            canvasCtx.closePath();
            canvasCtx.fill();
        }
        for (let i = 0; i < BARS_PER_PART; i++) {
            const share = (i + 0.5) / BARS_PER_PART;
            const [x, y] = [from.x + (to.x - from.x) * share, from.y + (to.y - from.y) * share];
            canvasCtx.fillRect(x - BAR_WIDTH_PX / 2, y - height, BAR_WIDTH_PX, height);
        }
    }

    drawPost(canvasCtx, { x, y }) {
        const height = Constants.GATE_HEIGHT_PX + 4;
        canvasCtx.fillStyle = Constants.GATE_FRAME_COLOR;
        canvasCtx.fillRect(x - POST_WIDTH_PX / 2, y - height, POST_WIDTH_PX, height + 2);
    }

    drawLever(canvasCtx, x, y, isOpen) {
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.fillStyle = Constants.GATE_FRAME_COLOR;
        canvasCtx.fillRect(-LEVER_WIDTH_PX / 2, 0, LEVER_WIDTH_PX, 7);
        canvasCtx.rotate(isOpen ? LEVER_TILT_RAD : -LEVER_TILT_RAD);
        canvasCtx.fillStyle = Constants.GATE_BAR_COLOR;
        canvasCtx.fillRect(-2, -LEVER_LENGTH_PX, 4, LEVER_LENGTH_PX);
        canvasCtx.fillStyle = isOpen ? Constants.LEVER_OPEN_COLOR : Constants.LEVER_CLOSED_COLOR;
        canvasCtx.fillRect(-4, -LEVER_LENGTH_PX - 4, 8, 8);
        canvasCtx.restore();
    }
}
