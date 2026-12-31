import { groundOval, project } from '../Camera.js';
import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { weaponOf } from '../Weapons.js';
import { boxAround, drawAtScale, drawLabel, GameObject } from './GameObject.js';

// A weapon that lies on the ground, or that a hero holds, who draws it then
export class ItemGameObject extends GameObject {
    // The middle of its picture on the screen, which floats over its shadow
    middle() {
        const { x, y } = project(this.place());
        return { x, y: y - Constants.ITEM_HEIGHT_PX };
    }

    // It leans, so it is as wide as high
    bodyBox() {
        const { kind, own } = this.serverState;
        if (own) return null;
        const { w, h } = FRAMES[weaponOf(kind).sprite];
        const reach = (w + h) * ART_SCALE / 2 * Math.SQRT1_2;
        return boxAround(this.middle(), reach, reach);
    }

    renderGround(canvasCtx) {
        if (this.serverState.own || !sprites.isLoaded('quest')) return;
        const { x, y } = project(this.place());
        canvasCtx.fillStyle = Constants.ITEM_SHADOW_COLOR;
        canvasCtx.beginPath();
        canvasCtx.ellipse(x, y, ...groundOval(Constants.ITEM_SHADOW_PX), 0, 0, Math.PI * 2);
        canvasCtx.fill();
    }

    render(canvasCtx) {
        const { kind, own } = this.serverState;
        if (own) return;
        const { x, y } = this.middle();
        canvasCtx.save();
        canvasCtx.translate(x, y);
        if (sprites.isLoaded('quest')) {
            const { sprite } = weaponOf(kind);
            const { w, h } = FRAMES[sprite];
            canvasCtx.rotate(-Math.PI / 4);
            sprites.draw(canvasCtx, sprite, -w * ART_SCALE / 2, -h * ART_SCALE / 2);
        } else {
            canvasCtx.fillStyle = Constants.ITEM_COLOR;
            canvasCtx.fillRect(-10, -3, 20, 6);
        }
        canvasCtx.restore();
    }

    // Says what it is and what picks it up, for a player whose hero is near
    drawPrompt(canvasCtx, key, gamePxPerOverlayPx) {
        const { x, y } = project(this.place());
        const { kind } = this.serverState;
        const text = `${key}: ${weaponOf(kind).name}`;
        drawAtScale(canvasCtx, x, y + Constants.ITEM_PROMPT_OFFSET_PX, gamePxPerOverlayPx, () => drawLabel(canvasCtx, text));
    }
}
