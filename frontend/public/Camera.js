// Where along one axis the canvas starts to show a point in its middle, without showing anything past
// the edges of the world
const startOf = (point, canvasSize, worldSize) => Math.max(0, Math.min(point - canvasSize / 2, worldSize - canvasSize));

// Which part of the world the canvas shows: the one whose top left corner is at (x, y). The server
// computes the same part to decide what a player gets updates of (ViewArea in
// backend/pkg/quest/rules.go).
export class Camera {
    constructor() {
        this.x = 0;
        this.y = 0;
    }

    // Shows a point of the world in the middle of the canvas, or as near to it as the edges of the
    // world allow. Whole pixels, or the tiles would shimmer
    lookAt(x, y, [canvasSizeX, canvasSizeY], [worldSizeX, worldSizeY]) {
        this.x = Math.round(startOf(x, canvasSizeX, worldSizeX));
        this.y = Math.round(startOf(y, canvasSizeY, worldSizeY));
    }

    toWorld({ x, y }) {
        return { x: x + this.x, y: y + this.y };
    }

    toCanvas({ x, y }) {
        return { x: x - this.x, y: y - this.y };
    }
}
