import { groundOval, project } from './Camera.js';
import { Constants } from './Constants.js';

// An AnimationsManager animation of fire that covers the ground around (x, y), a place there, as far as radius: it grows
// fast to where it harms, and fades with its edge still there. Sparks rise from it
export function createExplosionAnimation(x, y, radius) {
    const startMs = performance.now();
    const middle = project({ x, y });
    const sparks = Array.from({ length: Constants.EXPLOSION_SPARK_COUNT }, (_, i) => {
        // Spread evenly, so that they do not lean to one side
        const angle = 2 * Math.PI * (i + Math.random()) / Constants.EXPLOSION_SPARK_COUNT;
        const far = radius * (0.3 + 0.6 * Math.random());
        return { ...project({ x: far * Math.cos(angle), y: far * Math.sin(angle) }), rise: Constants.EXPLOSION_SPARK_RISE_PX * (0.4 + 0.6 * Math.random()) };
    });

    return (canvasCtx, timestamp) => {
        const sec = Math.max(0, timestamp - startMs) / 1000;
        if (sec >= Constants.EXPLOSION_TIME_SEC) return false;
        const grown = Math.min(1, sec / Constants.EXPLOSION_GROW_SEC);
        const left = 1 - sec / Constants.EXPLOSION_TIME_SEC;
        const { EXPLOSION_COLORS: colors, EXPLOSION_SPARK_SIZE_PX: size } = Constants;

        canvasCtx.save();
        colors.forEach((color, i) => {
            canvasCtx.globalAlpha = Constants.EXPLOSION_ALPHA * left;
            canvasCtx.fillStyle = color;
            canvasCtx.beginPath();
            canvasCtx.ellipse(middle.x, middle.y, ...groundOval(radius * grown * (1 - i / colors.length)), 0, 0, Math.PI * 2);
            canvasCtx.fill();
        });
        canvasCtx.globalAlpha = left;
        canvasCtx.strokeStyle = colors[0];
        canvasCtx.lineWidth = 3;
        canvasCtx.beginPath();
        canvasCtx.ellipse(middle.x, middle.y, ...groundOval(radius * grown), 0, 0, Math.PI * 2);
        canvasCtx.stroke();
        canvasCtx.fillStyle = colors.at(-1);
        sparks.forEach((spark) => {
            canvasCtx.fillRect(middle.x + spark.x * grown - size / 2, middle.y + spark.y * grown - spark.rise * (1 - left) - size / 2, size, size);
        });
        canvasCtx.restore();
        return true;
    };
}
