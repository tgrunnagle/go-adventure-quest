import { Constants } from './Constants.js';

// A jagged way between two points of the screen, as a list of points: straight, but for corners that go to both sides in turn
function jagged(from, to) {
    const [offX, offY] = [to.x - from.x, to.y - from.y];
    const length = Math.hypot(offX, offY);
    const count = Math.max(1, Math.round(length / Constants.CHAIN_TURN_EVERY_PX));
    const firstSide = Math.random() < 0.5 ? 1 : -1;
    return Array.from({ length: count + 1 }, (_, i) => {
        const isEnd = i === 0 || i === count;
        const aside = isEnd ? 0 : firstSide * (i % 2 ? 1 : -1) * Constants.CHAIN_JAG_PX * (0.3 + 0.7 * Math.random());
        return { x: from.x + offX * i / count - offY / (length || 1) * aside, y: from.y + offY * i / count + offX / (length || 1) * aside };
    });
}

// Short lines from a point to all sides
const sparksAt = ({ x, y }) => Array.from({ length: 6 }, (_, i) => {
    const angle = 2 * Math.PI * (i + Math.random()) / 6;
    const far = Constants.CHAIN_SPARK_PX * (0.5 + 0.5 * Math.random());
    return [{ x, y }, { x: x + far * Math.cos(angle), y: y + far * Math.sin(angle) }];
});

// An AnimationsManager animation of lightning that goes from point to point on the screen, from the caster on, with sparks
// around each that it strikes. Alone the caster has the sparks: nobody was struck. It changes its shape and fades
export function createChainAnimation(points) {
    const startMs = performance.now();
    const shape = () => [
        ...points.slice(1).map((point, i) => jagged(points[i], point)),
        ...(points.length > 1 ? points.slice(1) : points).flatMap(sparksAt),
    ];
    const shapes = [shape(), shape(), shape()];

    return (canvasCtx, timestamp) => {
        const sec = Math.max(0, timestamp - startMs) / 1000;
        if (sec >= Constants.CHAIN_TIME_SEC) return false;
        const lines = shapes[Math.floor(sec * 1000 / Constants.CHAIN_FRAME_MS) % shapes.length];
        canvasCtx.save();
        canvasCtx.lineJoin = 'round';
        Constants.CHAIN_COLORS.forEach((color, i) => {
            canvasCtx.globalAlpha = (1 - sec / Constants.CHAIN_TIME_SEC) * (i === 0 ? 0.5 : 1);
            canvasCtx.strokeStyle = color;
            canvasCtx.lineWidth = Constants.CHAIN_WIDTHS_PX[i];
            canvasCtx.beginPath();
            lines.forEach(line => line.forEach(({ x, y }, at) => (at === 0 ? canvasCtx.moveTo(x, y) : canvasCtx.lineTo(x, y))));
            canvasCtx.stroke();
        });
        canvasCtx.restore();
        return true;
    };
}
