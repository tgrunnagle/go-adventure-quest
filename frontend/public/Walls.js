import { project } from './Camera.js';
import { Constants } from './Constants.js';
import { sprites } from './Sprites.js';

const CELL = Constants.BLOCK_CELL_PX;
const HEIGHT = Constants.WALL_HEIGHT_PX;
// Half of the diamond that a cell is on the ground
const { x: HALF_WIDTH, y: HALF_HEIGHT } = project({ x: CELL, y: 0 });

// The grid cells, as [column, row], of a block's polygon, or null if it is not a
// rectangle whose sides lie on the grid
export function gridCells(points) {
    if (points?.length !== 4) return null;

    const xs = points.map(point => point.X);
    const ys = points.map(point => point.Y);
    const [left, right] = [Math.min(...xs), Math.max(...xs)];
    const [top, bottom] = [Math.min(...ys), Math.max(...ys)];
    if (left === right || top === bottom) return null;
    if (![left, right, top, bottom].every(side => Number.isInteger(side / CELL))) return null;

    const hasCorner = (x, y) => points.some(point => point.X === x && point.Y === y);
    if (![left, right].every(x => hasCorner(x, top) && hasCorner(x, bottom))) return null;

    const cells = [];
    for (let row = top / CELL; row < bottom / CELL; row++) {
        for (let column = left / CELL; column < right / CELL; column++) {
            cells.push([column, row]);
        }
    }
    return cells;
}

// A number from 0 to 99 that looks random but is the same for a cell every time,
// so that a room looks the same to every player and after every redraw
function cellNumber(column, row) {
    const mixed = Math.imul(column * 73856093 ^ row * 19349663, 0x5bd1e995);
    return ((mixed ^ mixed >>> 15) >>> 0) % 100;
}

const overlaps = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

function fillShape(canvasCtx, color, corners) {
    canvasCtx.fillStyle = color;
    canvasCtx.beginPath();
    corners.forEach(([x, y], i) => (i === 0 ? canvasCtx.moveTo(x, y) : canvasCtx.lineTo(x, y)));
    canvasCtx.closePath();
    canvasCtx.fill();
}

// A part of the walls that is drawn, and gets see-through, as one. (x, y) is on the screen, before the camera moves it.
// depth is x + y on the ground, of its middle, and box is what it takes up on the screen
class WallPiece {
    alpha = 1;

    // The pieces that get see-through with this one
    get near() {
        return [this];
    }
}

// A grid cell of a wall: a block with a top and the two sides that face the viewer
class WallCell extends WallPiece {
    constructor(column, row, cells) {
        super();
        Object.assign(this, { column, row, cells });
        // Where project() puts the corner of the cell that is furthest from the viewer. In whole pixels, so that the
        // tiles meet
        this.x = (column - row) * HALF_WIDTH;
        this.y = (column + row) * HALF_HEIGHT;
        this.depth = (column + row + 1) * CELL;
        this.box = {
            left: this.x - HALF_WIDTH, top: this.y - HEIGHT, right: this.x + HALF_WIDTH, bottom: this.y + 2 * HALF_HEIGHT,
        };
    }

    // Whether its picture, which has six corners, is over a part of a box on the screen
    covers(box) {
        if (!overlaps(this.box, box)) return false;
        // It is highest and lowest in its middle, so where the box is nearest to that
        const off = Math.max(0, box.left - this.x, this.x - box.right);
        const slope = off * HALF_HEIGHT / HALF_WIDTH;
        return box.bottom > this.box.top + slope && box.top < this.box.bottom - slope;
    }

    neighbour(columns, rows) {
        return this.cells.get(`${this.column + columns},${this.row + rows}`);
    }

    get near() {
        const reach = Constants.WALL_FADE_CELLS;
        const near = [];
        for (let rows = -reach; rows <= reach; rows++) {
            for (let columns = -reach; columns <= reach; columns++) near.push(this.neighbour(columns, rows));
        }
        return near.filter(Boolean);
    }

    // A side against another cell shows only through that one. Two see-through cells do not show the side between them,
    // or it would be less see-through than the rest
    isSideShown(neighbour) {
        return !neighbour || (this.alpha === 1 && neighbour.alpha < 1);
    }

    draw(canvasCtx, theme) {
        const [isLeftShown, isRightShown] = [this.neighbour(0, 1), this.neighbour(1, 0)].map(next => this.isSideShown(next));
        const { x, y } = this;
        const top = y - HEIGHT;
        canvasCtx.save();
        canvasCtx.globalAlpha = this.alpha;
        if (sprites.isLoaded('tiles')) {
            // The frames have a clear pixel around them, so that their edges stay sharp at any scale
            const number = cellNumber(this.column, this.row);
            const fill = number < 82 ? 'Top0' : number < 93 ? 'Top1' : 'Top2';
            sprites.draw(canvasCtx, theme + fill, x - HALF_WIDTH - 1, top - 1);
            if (isLeftShown) sprites.draw(canvasCtx, `${theme}Left${number % 2}`, x - HALF_WIDTH - 1, top + HALF_HEIGHT - 1);
            if (isRightShown) sprites.draw(canvasCtx, `${theme}Right${number % 2}`, x - 1, top + HALF_HEIGHT - 1);
        } else {
            const [left, right, middle, front] = [x - HALF_WIDTH, x + HALF_WIDTH, top + HALF_HEIGHT, top + 2 * HALF_HEIGHT];
            fillShape(canvasCtx, Constants.WALL_TOP_COLOR, [[x, top], [right, middle], [x, front], [left, middle]]);
            if (isLeftShown) {
                fillShape(canvasCtx, Constants.WALL_LEFT_COLOR, [[left, middle], [x, front], [x, front + HEIGHT], [left, middle + HEIGHT]]);
            }
            if (isRightShown) {
                fillShape(canvasCtx, Constants.WALL_RIGHT_COLOR, [[x, front], [right, middle], [right, middle + HEIGHT], [x, front + HEIGHT]]);
            }
        }
        canvasCtx.restore();
    }
}

// A block that is not made of grid cells: a plain shape as high as the others
class PlainWall extends WallPiece {
    constructor(points) {
        super();
        const middle = (key) => points.reduce((sum, point) => sum + point[key], 0) / points.length;
        this.depth = middle('X') + middle('Y');
        this.corners = points.map(({ X, Y }) => project({ x: X, y: Y }));
        const [xs, ys] = [this.corners.map(({ x }) => x), this.corners.map(({ y }) => y)];
        this.box = { left: Math.min(...xs), top: Math.min(...ys) - HEIGHT, right: Math.max(...xs), bottom: Math.max(...ys) };
    }

    covers(box) {
        return overlaps(this.box, box);
    }

    draw(canvasCtx) {
        canvasCtx.save();
        canvasCtx.globalAlpha = this.alpha;
        // The sides that face the viewer go from right to left on the screen in a shape that goes round clockwise
        const next = (i) => this.corners[(i + 1) % this.corners.length];
        const area = this.corners.reduce((sum, { x, y }, i) => sum + x * next(i).y - next(i).x * y, 0);
        this.corners.forEach((from, i) => {
            const to = next(i);
            if ((to.x - from.x) * area >= 0) return;
            const isLeft = (to.y - from.y) * (to.x - from.x) > 0;
            fillShape(canvasCtx, isLeft ? Constants.WALL_LEFT_COLOR : Constants.WALL_RIGHT_COLOR,
                [[from.x, from.y - HEIGHT], [to.x, to.y - HEIGHT], [to.x, to.y], [from.x, from.y]]);
        });
        fillShape(canvasCtx, Constants.WALL_TOP_COLOR, this.corners.map(({ x, y }) => [x, y - HEIGHT]));
        canvasCtx.restore();
    }
}

// The walls that stand on the ground, and how see-through each part of them is
export class Walls {
    constructor() {
        this.reset();
    }

    // Forgets the blocks and the theme: the next room has others
    reset() {
        this.points = [];
        this.key = null;
        this.pieces = [];
        this.seeThrough = new Set();
        this.lastFrameMs = null;
    }

    // Takes in the blocks of the room. A full update replaces the state of each one, mostly with the same points
    setBlocks(blocks) {
        const points = blocks.map(({ serverState }) => serverState.pts).filter(pts => pts?.length > 2);
        if (points.length === this.points.length && points.every((pts, i) => pts === this.points[i])) return;
        this.points = points;
        const key = JSON.stringify(points);
        if (key === this.key) return;
        this.key = key;

        const cells = new Map();
        const plain = [];
        points.forEach((pts) => {
            const blockCells = gridCells(pts);
            blockCells?.forEach(([column, row]) => cells.set(`${column},${row}`, new WallCell(column, row, cells)));
            if (!blockCells) plain.push(new PlainWall(pts));
        });
        this.pieces = [...cells.values(), ...plain];
        this.seeThrough = new Set();
    }

    // Lets the walls in front of things get see-through, and the others solid again. A thing is
    // { depth, box } with x + y of its place and what it takes up on the screen. Returns the pieces that a
    // view, also such a box, shows
    update(timestamp, things, view) {
        const shown = this.pieces.filter(({ box }) => overlaps(box, view));
        const covering = new Set();
        for (const piece of shown) {
            if (things.some(({ depth, box }) => piece.depth > depth && piece.covers(box))) piece.near.forEach(near => covering.add(near));
        }

        const sec = Math.max(0, timestamp - (this.lastFrameMs ?? timestamp)) / 1000;
        this.lastFrameMs = timestamp;
        const step = (1 - Constants.WALL_FADED_ALPHA) * sec / Constants.WALL_FADE_SEC;
        for (const piece of new Set([...this.seeThrough, ...covering])) {
            piece.alpha = covering.has(piece)
                ? Math.max(Constants.WALL_FADED_ALPHA, piece.alpha - step)
                : Math.min(1, piece.alpha + step);
            // To the alpha itself, whatever the steps add up to
            if (Math.abs(piece.alpha - Constants.WALL_FADED_ALPHA) < 1e-9) piece.alpha = Constants.WALL_FADED_ALPHA;
            if (piece.alpha > 1 - 1e-9) {
                piece.alpha = 1;
                this.seeThrough.delete(piece);
            } else {
                this.seeThrough.add(piece);
            }
        }
        return shown;
    }
}
