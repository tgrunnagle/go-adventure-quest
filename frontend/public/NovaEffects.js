import { groundOval, project } from './Camera.js';
import { Constants } from './Constants.js';

// Draws the ring of ice of a hero that strikes all around it, with its feet at (x, y) on the screen: as far as it harms, which
// is radius on the ground, and faint in the wind-up, for which progress is null. In the recovery, of which progress goes from 0
// to 1, it grows fast from the hero to there, covers the ground in frost with shards of ice on its rim, and fades
export function drawNova(canvasCtx, x, y, radius, progress) {
    const isWindup = progress === null;
    if (!isWindup && progress >= 1) return;
    const grown = isWindup ? 1 : Math.min(1, progress / Constants.NOVA_GROW_SHARE);
    const alpha = isWindup ? Constants.NOVA_WINDUP_ALPHA : 1 - progress;
    const oval = groundOval(radius * grown);

    canvasCtx.save();
    canvasCtx.beginPath();
    canvasCtx.ellipse(x, y, ...oval, 0, 0, Math.PI * 2);
    if (!isWindup) {
        canvasCtx.globalAlpha = alpha * Constants.NOVA_FILL_ALPHA;
        canvasCtx.fillStyle = Constants.NOVA_FILL_COLOR;
        canvasCtx.fill();
    }
    canvasCtx.globalAlpha = alpha;
    canvasCtx.strokeStyle = Constants.ICE_COLOR;
    canvasCtx.lineWidth = 3;
    canvasCtx.stroke();
    if (!isWindup) {
        canvasCtx.fillStyle = Constants.ICE_COLOR;
        for (let i = 0; i < Constants.NOVA_SHARD_COUNT; i++) {
            const angle = 2 * Math.PI * i / Constants.NOVA_SHARD_COUNT;
            const foot = project({ x: radius * grown * Math.cos(angle), y: radius * grown * Math.sin(angle) });
            const height = Constants.NOVA_SHARD_PX * (i % 2 ? 1 : 0.6);
            canvasCtx.beginPath();
            canvasCtx.moveTo(x + foot.x - 3, y + foot.y);
            // It leans away from the hero
            canvasCtx.lineTo(x + foot.x * 1.05, y + foot.y - height);
            canvasCtx.lineTo(x + foot.x + 3, y + foot.y);
            canvasCtx.closePath();
            canvasCtx.fill();
        }
    }
    canvasCtx.restore();
}
