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

// Adds the outline of places on the ground to the path of a canvas
export function tracePlaces(canvasCtx, places) {
    places.map(project).forEach(({ x, y }, i) => (i === 0 ? canvasCtx.moveTo(x, y) : canvasCtx.lineTo(x, y)));
    canvasCtx.closePath();
}

const angleOf = ({ x, y }) => Math.atan2(y, x);
const wayAlong = (angle) => ({ x: Math.cos(angle), y: Math.sin(angle) });

// The angle on the screen of a direction on the ground, and the reverse
export const projectAngle = (dir) => angleOf(project(wayAlong(dir)));
export const unprojectAngle = (angle) => angleOf(unproject(wayAlong(angle)));

// How long a pixel along a direction on the ground looks on the screen: 0.99 straight to the side, and 0.495 straight up
// or down
export function projectedLength(dir) {
    const { x, y } = project(wayAlong(dir));
    return Math.hypot(x, y);
}

// Which part of the world the canvas shows. (x, y) is where its top left corner is on the screen that project() gives
export class Camera {
    constructor() {
        this.x = 0;
        this.y = 0;
    }

    // Shows a place of the world in the middle of the canvas, also at an edge of the world. Whole device pixels,
    // or the tiles would shimmer. pixelsPerUnit is how many a game pixel is wide
    lookAt(x, y, [canvasSizeX, canvasSizeY], pixelsPerUnit = 1) {
        const middle = project({ x, y });
        const whole = (value) => Math.round(value * pixelsPerUnit) / pixelsPerUnit;
        this.x = whole(middle.x - canvasSizeX / 2);
        this.y = whole(middle.y - canvasSizeY / 2);
    }

    // The place on the ground that a point of the canvas shows, and the reverse
    toWorld({ x, y }) {
        return unproject({ x: x + this.x, y: y + this.y });
    }

    toCanvas(place) {
        const { x, y } = project(place);
        return { x: x - this.x, y: y - this.y };
    }
}
