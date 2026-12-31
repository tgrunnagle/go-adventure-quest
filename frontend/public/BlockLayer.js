import { project } from './Camera.js';
import { Constants } from './Constants.js';
import { DEFAULT_THEME, ROOM_THEMES } from './RoomThemes.js';
import { backdropSheet, sprites } from './Sprites.js';

// Draws a path around places of the ground
function tracePlaces(ctx, places) {
    places.forEach((place, i) => {
        const { x, y } = project(place);
        if (i === 0) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
    });
    ctx.closePath();
}

// Draws the loaded backdrop of a theme over a room. It is a diamond, a square of the ground, and is repeated
export function drawBackdrop(ctx, theme, width, height) {
    const image = sprites.images[backdropSheet(theme)];
    const size = Constants.GROUND_CELLS * Constants.BLOCK_CELL_PX;
    const { x: halfWidth, y: halfHeight } = project({ x: size, y: 0 });
    for (let top = 0; top < height; top += size) {
        for (let left = 0; left < width; left += size) {
            const { x, y } = project({ x: left, y: top });
            ctx.drawImage(image, x - halfWidth, y, 2 * halfWidth, 2 * halfHeight);
        }
    }
}

// The ground of a room with the shadows of its walls, which rarely changes. It is drawn once to an offscreen
// canvas and copied from there every frame
export class BlockLayer {
    constructor() {
        this.canvas = null;
        this.drawnKey = null;
        this.reset();
    }

    // Forgets the theme: the next room may have another
    reset() {
        this.theme = null;
    }

    // Sets the art to draw the room with, the default for a name this client does not know
    setTheme(name) {
        this.theme = Object.hasOwn(ROOM_THEMES, name ?? '') ? name : DEFAULT_THEME;
    }

    // A plain colour close to the backdrop
    get backdropColor() {
        return ROOM_THEMES[this.theme]?.backdropColor ?? Constants.BACKDROP_COLOR;
    }

    isBackdropLoaded() {
        return this.theme !== null && sprites.isLoaded(backdropSheet(this.theme));
    }

    // Draws the ground of a room of width by height, where project() puts it
    render(canvasCtx, blocks, width, height) {
        // What the canvas shows. Not the block objects or IDs: a full update
        // replaces every block's state, usually with the same points.
        const key = JSON.stringify([
            width, height, this.theme, this.isBackdropLoaded(), blocks.map(block => block.serverState.pts),
        ]);
        if (key !== this.drawnKey) {
            this.redraw(blocks, width, height);
            this.drawnKey = key;
        }

        canvasCtx.imageSmoothingEnabled = false;
        canvasCtx.drawImage(this.canvas, project({ x: 0, y: height }).x, 0);
    }

    redraw(blocks, width, height) {
        // The room is a diamond in the picture. What is outside of it stays clear
        const left = project({ x: 0, y: height }).x;
        this.canvas ??= document.createElement('canvas');
        this.canvas.width = Math.ceil(project({ x: width, y: 0 }).x - left);
        this.canvas.height = Math.ceil(project({ x: width, y: height }).y);
        const ctx = this.canvas.getContext('2d');

        ctx.save();
        ctx.translate(-left, 0);
        ctx.beginPath();
        tracePlaces(ctx, [{ x: 0, y: 0 }, { x: width, y: 0 }, { x: width, y: height }, { x: 0, y: height }]);
        ctx.fillStyle = this.backdropColor;
        ctx.fill();
        ctx.clip();
        if (this.isBackdropLoaded()) {
            ctx.imageSmoothingEnabled = false;
            drawBackdrop(ctx, this.theme, width, height);
        }

        // Under each block and beside it, all as one path, or two shadows would add up
        ctx.fillStyle = Constants.WALL_SHADOW_COLOR;
        ctx.beginPath();
        blocks.forEach(({ serverState: { pts } }) => {
            if (!(pts?.length > 2)) return;
            for (let shift = 0; shift <= Constants.WALL_SHADOW_PX; shift += Constants.WALL_SHADOW_PX / 2) {
                tracePlaces(ctx, pts.map(({ X, Y }) => ({ x: X + shift, y: Y })));
            }
        });
        ctx.fill();
        ctx.restore();
    }
}
