import { projectAngle } from './Camera.js';
import { Constants } from './Constants.js';

const COLORS = new Map([
    ['block', Constants.DEFENCE_BLOCK_COLOR],
    ['break', Constants.DEFENCE_BREAK_COLOR],
    ['parry', Constants.DEFENCE_PARRY_COLOR],
]);

// An AnimationsManager animation for a blow that met the guard of an actor that looks to dir on the ground, with the
// middle of its body at (x, y) on the screen (see project()): sparks fly from the guard, more of them if it breaks, and a parry flashes as well. how is that of the event
// actor_defended. Null for a value that this client does not know
export function createDefenceAnimation(how, x, y, dir) {
    const color = COLORS.get(how);
    if (!color) return null;
    const startMs = performance.now();
    const count = Constants.DEFENCE_SPARK_COUNT * (how === 'break' ? 2 : 1);
    const spread = Constants.DEFENCE_SPARK_SPREAD_RAD * (how === 'break' ? 2 : 1);
    const reach = 20; // from the middle of the actor to its guard
    const sparks = Array.from({ length: count }, (_, i) => {
        // Spread evenly, so that they do not lean to one side
        const angle = projectAngle(dir + spread * (2 * (i + Math.random()) / count - 1));
        const speed = Constants.DEFENCE_SPARK_SPEED_PX_SEC * (0.5 + 0.5 * Math.random());
        return { x: x + reach * Math.cos(angle), y: y + reach * Math.sin(angle), dx: Math.cos(angle) * speed, dy: Math.sin(angle) * speed };
    });

    return (canvasCtx, timestamp) => {
        const sec = Math.max(0, timestamp - startMs) / 1000;
        const isFlashing = how === 'parry' && sec < Constants.PARRY_FLASH_TIME_SEC;
        const isSparking = sec < Constants.DEFENCE_SPARK_TIME_SEC;
        if (!isFlashing && !isSparking) return false;

        canvasCtx.save();
        if (isSparking) {
            const size = Constants.DEFENCE_SPARK_SIZE_PX;
            canvasCtx.fillStyle = color;
            sparks.forEach((spark) => {
                canvasCtx.fillRect(spark.x + spark.dx * sec - size / 2, spark.y + spark.dy * sec - size / 2, size, size);
            });
        }
        if (isFlashing) {
            // A ring that grows and fades
            const share = sec / Constants.PARRY_FLASH_TIME_SEC;
            canvasCtx.globalAlpha = 1 - share;
            canvasCtx.strokeStyle = color;
            canvasCtx.lineWidth = 6 * (1 - share) + 1;
            canvasCtx.beginPath();
            canvasCtx.arc(x, y, reach + (Constants.PARRY_FLASH_PX - reach) * share, 0, Math.PI * 2);
            canvasCtx.stroke();
        }
        canvasCtx.restore();
        return true;
    };
}
