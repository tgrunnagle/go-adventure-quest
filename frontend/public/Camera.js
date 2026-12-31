// Where along one axis the canvas starts to show a point in its middle, in whole device pixels, without showing
// anything past the edges of the world
const startOf = (point, canvasSize, worldSize, pixelsPerUnit) => {
    const last = Math.max(0, worldSize - canvasSize);
    const start = Math.max(0, Math.min(point - canvasSize / 2, last));
    return Math.min(Math.round(start * pixelsPerUnit) / pixelsPerUnit, last);
};

// Which part of the world the canvas shows: the one whose top left corner is at (x, y). It lies within the part that
// the server computes to decide what a player gets updates of (ViewArea in backend/pkg/quest/rules.go).
export class Camera {
    constructor() {
        this.x = 0;
        this.y = 0;
    }

    // Shows a point of the world in the middle of the canvas, or as near to it as the edges of the
    // world allow. Whole device pixels, or the tiles would shimmer. pixelsPerUnit is how many a game pixel is wide
    lookAt(x, y, [canvasSizeX, canvasSizeY], [worldSizeX, worldSizeY], pixelsPerUnit = 1) {
        this.x = startOf(x, canvasSizeX, worldSizeX, pixelsPerUnit);
        this.y = startOf(y, canvasSizeY, worldSizeY, pixelsPerUnit);
    }

    toWorld({ x, y }) {
        return { x: x + this.x, y: y + this.y };
    }

    toCanvas({ x, y }) {
        return { x: x - this.x, y: y - this.y };
    }
}
