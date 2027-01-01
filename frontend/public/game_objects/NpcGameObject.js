import { groundOval, project } from '../Camera.js';
import { Constants } from '../Constants.js';
import { FRAMES, sprites } from '../Sprites.js';
import { drawAtScale, drawLabel, GameObject } from './GameObject.js';

// Somebody who stands on the map and talks with heroes
export class NpcGameObject extends GameObject {
    // Its picture, or null until that is there and for a look that the client does not know
    frame() {
        const { look } = this.serverState;
        return sprites.isLoaded('quest') && Object.hasOwn(FRAMES, look) ? look : null;
    }

    bodyBox() {
        const { x, y } = project(this.place());
        const frame = this.frame();
        const { w, h } = frame ? FRAMES[frame] : { w: 2 * Constants.NPC_RADIUS_PX, h: 2 * Constants.NPC_RADIUS_PX };
        const bottom = y + Constants.NPC_BELOW_PX;
        return { left: x - w / 2, top: bottom - h, right: x + w / 2, bottom };
    }

    renderGround(canvasCtx) {
        const { x, y } = project(this.place());
        canvasCtx.fillStyle = Constants.ACTOR_SHADOW_COLOR;
        canvasCtx.beginPath();
        canvasCtx.ellipse(x, y, ...groundOval(Constants.NPC_RADIUS_PX), 0, 0, Math.PI * 2);
        canvasCtx.fill();
    }

    render(canvasCtx) {
        const { left, top } = this.bodyBox();
        const frame = this.frame();
        if (frame) {
            sprites.draw(canvasCtx, frame, left, top);
            return;
        }
        canvasCtx.fillStyle = Constants.NPC_COLOR;
        canvasCtx.beginPath();
        canvasCtx.arc(left + Constants.NPC_RADIUS_PX, top + Constants.NPC_RADIUS_PX, Constants.NPC_RADIUS_PX, 0, Math.PI * 2);
        canvasCtx.fill();
    }

    // Says who it is, and below that which key talks to it, or no key if that does something else now
    drawPrompt(canvasCtx, key, gamePxPerOverlayPx) {
        const { x, y } = project(this.place());
        const label = (up, text) => drawAtScale(canvasCtx, x, up, gamePxPerOverlayPx, () => drawLabel(canvasCtx, text));
        label(this.bodyBox().top - Constants.NPC_NAME_ABOVE_PX, this.serverState.name);
        if (key) label(y + Constants.NPC_PROMPT_OFFSET_PX, `${key} to talk`);
    }
}
