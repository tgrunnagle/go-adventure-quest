import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { weaponOf } from '../Weapons.js';
import { GameObject } from './GameObject.js';

// A weapon that lies on the ground, or that a hero holds, who draws it then
export class ItemGameObject extends GameObject {
    render(canvasCtx) {
        const { x, y, kind, own } = this.serverState;
        if (own) return;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        if (sprites.isLoaded('quest')) {
            const { sprite } = weaponOf(kind);
            const { w, h } = FRAMES[sprite];
            canvasCtx.fillStyle = Constants.ITEM_SHADOW_COLOR;
            canvasCtx.beginPath();
            canvasCtx.ellipse(0, 0, Constants.ITEM_SHADOW_PX, Constants.ITEM_SHADOW_PX / 2, 0, 0, Math.PI * 2);
            canvasCtx.fill();
            canvasCtx.rotate(-Math.PI / 4);
            sprites.draw(canvasCtx, sprite, -w * ART_SCALE / 2, -h * ART_SCALE / 2);
        } else {
            canvasCtx.fillStyle = Constants.ITEM_COLOR;
            canvasCtx.fillRect(-10, -3, 20, 6);
        }
        canvasCtx.restore();
    }

    // Says what it is and what picks it up, for a player whose hero is near
    drawPrompt(canvasCtx, key) {
        const { x, y, kind } = this.serverState;
        const text = `${key}: ${weaponOf(kind).name}`;
        canvasCtx.font = Constants.ITEM_PROMPT_FONT;
        canvasCtx.textAlign = 'center';
        canvasCtx.textBaseline = 'middle';
        const width = canvasCtx.measureText(text).width + 12;
        const middle = y + Constants.ITEM_PROMPT_OFFSET_PX;
        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(x - width / 2, middle - 10, width, 20);
        canvasCtx.fillStyle = Constants.HUD_TEXT_COLOR;
        canvasCtx.fillText(text, x, middle);
    }
}
