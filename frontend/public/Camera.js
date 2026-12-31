// The projection: how far a place of the world moves to the right and down on the screen, for each pixel to the east (x)
// and to the south (y). The world is seen from the south-east at an angle, so that a cell of 20 px is a diamond 28 px
// wide and 14 px high. The server has the same numbers (viewRightPerPx and viewDownPerPx in
// backend/pkg/quest/constants.go), to send a player all that a view can show
const RIGHT_PER_PX = 0.7;
const DOWN_PER_PX = 0.35;

// A circle on the ground looks like an oval twice as wide as high: half its width and half its height, for a radius
export const groundOval = (radius) => [radius * RIGHT_PER_PX * Math.SQRT2, radius * DOWN_PER_PX * Math.SQRT2];

// Where a place on the ground, or a way over it, is on the screen, in game pixels. The place (0, 0) stays where it is,
// and the camera decides which part of the result shows
export const project = ({ x, y }) => ({ x: RIGHT_PER_PX * (x - y), y: DOWN_PER_PX * (x + y) });

// The reverse of project()
export const unproject = ({ x, y }) => {
    const [difference, sum] = [x / RIGHT_PER_PX, y / DOWN_PER_PX];
    return { x: (sum + difference) / 2, y: (sum - difference) / 2 };
};

const angleOf = ({ x, y }) => Math.atan2(y, x);
const wayAlong = (angle) => ({ x: Math.cos(angle), y: Math.sin(angle) });

// The angle on the screen of a direction on the ground, and the reverse
export const projectAngle = (dir) => angleOf(project(wayAlong(dir)));
export const unprojectAngle = (angle) => angleOf(unproject(wayAlong(angle)));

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
