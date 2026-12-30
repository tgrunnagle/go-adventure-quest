// The way of a round body among solid blocks, seen from above: the counterpart of backend/pkg/engine/movement/slide.go,
// which has to give the same places. Both are tested with backend/pkg/engine/movement/testdata/slide_cases.json

// How often one step is pushed out of solids at most (a corner needs one push for each solid)
const MAX_PUSH_OUTS = 8;
// How deep in a solid still counts as only touching it
const SLOP_PX = 1e-6;
// The size of the square cells in which solids are looked up
const CELL_PX = 100;

const cellOf = (v) => Math.floor(v / CELL_PX);

// Whether a point is inside a polygon
function contains(points, x, y) {
    let isInside = false;
    for (let i = 0, j = points.length - 1; i < points.length; j = i++) {
        const [a, b] = [points[i], points[j]];
        if ((a.Y > y) !== (b.Y > y) && x < (b.X - a.X) * (y - a.Y) / (b.Y - a.Y) + a.X) isInside = !isInside;
    }
    return isInside;
}

// The point on the edges of a polygon that is nearest to a point
function nearestOnEdge(points, x, y) {
    let [nearest, best] = [[x, y], Infinity];
    points.forEach((a, i) => {
        const b = points[(i + 1) % points.length];
        const [edgeX, edgeY] = [b.X - a.X, b.Y - a.Y];
        const lengthSq = edgeX ** 2 + edgeY ** 2;
        const t = lengthSq > 0 ? Math.max(0, Math.min(1, ((x - a.X) * edgeX + (y - a.Y) * edgeY) / lengthSq)) : 0;
        const at = [a.X + t * edgeX, a.Y + t * edgeY];
        const distanceSq = (x - at[0]) ** 2 + (y - at[1]) ** 2;
        if (distanceSq < best) [nearest, best] = [at, distanceSq];
    });
    return nearest;
}

export class Solids {
    // shapes are polygons, each a list of points as {X, Y}, as the server sends those of blocks (state key `pts`)
    constructor(shapes) {
        this.cells = new Map();
        shapes.forEach((points, order) => {
            const [xs, ys] = [points.map(({ X }) => X), points.map(({ Y }) => Y)];
            const solid = {
                points, order,
                left: Math.min(...xs), right: Math.max(...xs), top: Math.min(...ys), bottom: Math.max(...ys),
                middle: [xs.reduce((a, b) => a + b) / xs.length, ys.reduce((a, b) => a + b) / ys.length],
            };
            this.eachCell(solid, (key) => this.cells.set(key, [...(this.cells.get(key) ?? []), solid]));
        });
    }

    eachCell({ left, top, right, bottom }, visit) {
        for (let row = cellOf(top); row <= cellOf(bottom); row++) {
            for (let column = cellOf(left); column <= cellOf(right); column++) visit(`${column},${row}`);
        }
    }

    // The solids whose boxes a circle's box touches, in the order they were given
    near(x, y, radius) {
        const box = { left: x - radius, top: y - radius, right: x + radius, bottom: y + radius };
        const found = new Set();
        this.eachCell(box, (key) => this.cells.get(key)?.forEach((solid) => {
            if (solid.left <= box.right && box.left <= solid.right && solid.top <= box.bottom && box.top <= solid.bottom) found.add(solid);
        }));
        return [...found].sort((a, b) => a.order - b.order);
    }

    // Moves a circle from (x, y) by (moveX, moveY), and returns where it ends as [x, y]. It goes in steps shorter
    // than its radius, so it passes through nothing, and slides along what it runs into
    slide(x, y, radius, moveX, moveY) {
        const steps = Math.max(1, Math.ceil(Math.hypot(moveX, moveY) / (radius / 2)));
        for (let i = 0; i < steps; i++) {
            const [nextX, nextY, isFree] = this.pushOut(x + moveX / steps, y + moveY / steps, radius);
            // Nowhere to go: it stays at the last free place
            if (!isFree && !this.overlaps(x, y, radius)) return [x, y];
            [x, y] = [nextX, nextY];
        }
        return [x, y];
    }

    overlaps(x, y, radius) {
        return this.deepest(x, y, radius).depth > SLOP_PX;
    }

    // Moves a circle out of the solids that it reaches into, deepest first, and says whether it is free of all then
    pushOut(x, y, radius) {
        for (let i = 0; i < MAX_PUSH_OUTS; i++) {
            const { normX, normY, depth } = this.deepest(x, y, radius);
            if (depth <= SLOP_PX) return [x, y, true];
            x += normX * depth;
            y += normY * depth;
        }
        return [x, y, !this.overlaps(x, y, radius)];
    }

    // The direction out of the solid that a circle reaches into deepest, and how deep: 0 if it touches none
    deepest(x, y, radius) {
        let [normX, normY, depth] = [0, 0, 0];
        for (const { points, middle } of this.near(x, y, radius)) {
            const [nearestX, nearestY] = nearestOnEdge(points, x, y);
            let [offX, offY] = [x - nearestX, y - nearestY];
            let distance = Math.hypot(offX, offY);
            let solidDepth = radius - distance;
            if (contains(points, x, y)) {
                // The way out is through the nearest point of the edge
                solidDepth = radius + distance;
                [offX, offY] = [-offX, -offY];
            }
            if (solidDepth <= depth) continue;
            depth = solidDepth;
            if (distance < SLOP_PX) {
                // On the edge itself no direction is given: away from the middle of the solid
                [offX, offY] = [x - middle[0], y - middle[1]];
                distance = Math.max(Math.hypot(offX, offY), SLOP_PX);
            }
            [normX, normY] = [offX / distance, offY / distance];
        }
        return { normX, normY, depth };
    }
}
