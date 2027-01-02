// Turns a model of a few solid shapes into a picture, with the light always from the same side.
//
// A model is a list of shapes. Its places are [forward, right, up] in units, from the point on the ground between its feet,
// where right is the right hand of the figure. A shape can be in a frame of its own, which is turned and moved in the model
const { Picture } = require('./pixel-art');

const OUTLINE = '#0c0e13';
// The moon is behind the viewer's left shoulder: [right, towards the viewer, up] on the screen
const MOON = [-0.55, 0.3, 0.78];
const RIM = '#c4d2e4'; // of an edge that the moon hits
// From when on a surface turned to the moon by this much (the cosine) is lit, and has its plain colour
const LIT = 0.45;
const PLAIN = 0.05;
// How far apart the places are at which a ray looks for a surface
const STEP = 0.25;

// A ball with a radius for each axis. Of every shape, cut(place) leaves out a part, and paint(place) may name another
// material for a place
const ball = (material, middle, radii, extra) => ({ material, middle, radii, ...extra });
// A round limb from one place to another, with the radius at each end
const limb = (material, from, to, fromRadius, toRadius = fromRadius, extra) => ({ material, from, to, fromRadius, toRadius, ...extra });
// A blade along the first axis, from one place on it to another, which is its tip: as far as width to both sides along the second axis
// and thick along the third, with an edge at each side. Over its last units, as many as point, it gets thin
const blade = (material, start, tip, width, thick, point, extra) => ({ material, start, tip, width, thick, point, ...extra });

const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];

// Where the surface next to a place inside of a shape looks, or null for a place outside of it
function surfaceAt(shape, [f, r, u]) {
    const { middle, radii, from, to, fromRadius, toRadius } = shape;
    if (radii) {
        const [x, y, z] = [(f - middle[0]) / radii[0], (r - middle[1]) / radii[1], (u - middle[2]) / radii[2]];
        return x * x + y * y + z * z > 1 ? null : [x / radii[0], y / radii[1], z / radii[2]];
    }
    if (shape.tip !== undefined) {
        if (f < shape.start || f > shape.tip) return null;
        const size = Math.min(1, (shape.tip - f) / shape.point);
        return Math.abs(r) / shape.width + Math.abs(u) / shape.thick > size ? null : [0, Math.sign(r) / shape.width, Math.sign(u) / shape.thick];
    }
    const [wayF, wayR, wayU] = [to[0] - from[0], to[1] - from[1], to[2] - from[2]];
    const [x, y, z] = [f - from[0], r - from[1], u - from[2]];
    const share = Math.max(0, Math.min(1, (x * wayF + y * wayR + z * wayU) / (wayF * wayF + wayR * wayR + wayU * wayU)));
    const out = [x - share * wayF, y - share * wayR, z - share * wayU];
    const radius = fromRadius + (toRadius - fromRadius) * share;
    return out[0] * out[0] + out[1] * out[1] + out[2] * out[2] > radius * radius ? null : out;
}

// A ball around a shape, as { middle, radius }
function boundsOf({ middle, radii, from, to, fromRadius, toRadius, start, tip, width, thick }) {
    if (radii) return { middle, radius: Math.max(...radii) };
    if (tip !== undefined) return { middle: [(start + tip) / 2, 0, 0], radius: Math.sqrt(((tip - start) / 2) ** 2 + width ** 2 + thick ** 2) };
    const half = to.map((value, i) => (value - from[i]) / 2);
    return { middle: from.map((value, i) => value + half[i]), radius: Math.sqrt(dot(half, half)) + Math.max(fromRadius, toRadius) };
}

// Between which distances a ray is inside of a round thing: from * d² + 2 * half * d + rest = 0 at its surface
function between(square, half, rest) {
    const under = half * half - square * rest;
    if (under < 0) return null;
    const root = Math.sqrt(under);
    return [(-half - root) / square, (-half + root) / square];
}

// Between which distances along a ray, from a place along a way, a shape can be, or null if it misses the shape. It may say too much, but not too little
function reachOn(shape, bounds, place, way) {
    const off = place.map((value, i) => value - bounds.middle[i]);
    if (shape.radii) {
        const [o, w] = [off, way].map(values => values.map((value, i) => value / shape.radii[i]));
        return between(dot(w, w), dot(o, w), dot(o, o) - 1);
    }
    const reach = between(dot(way, way), dot(off, way), dot(off, off) - bounds.radius ** 2);
    if (!reach || shape.tip !== undefined) {
        if (!reach) return null;
        for (const [axis, least, most] of [[0, shape.start, shape.tip], [1, -shape.width, shape.width], [2, -shape.thick, shape.thick]]) {
            if (Math.abs(way[axis]) < 1e-9) continue;
            const ends = [(least - place[axis]) / way[axis], (most - place[axis]) / way[axis]];
            reach[0] = Math.max(reach[0], Math.min(...ends));
            reach[1] = Math.min(reach[1], Math.max(...ends));
        }
        return reach[0] > reach[1] + 1 ? null : reach;
    }
    // The endless pipe around it
    const along = shape.to.map((value, i) => value - shape.from[i]);
    const square = dot(along, along);
    const [o, w] = [place.map((value, i) => value - shape.from[i]), way]
        .map((values) => values.map((value, i) => value - along[i] * dot(values, along) / square));
    if (dot(w, w) < 1e-6) return reach;
    const pipe = between(dot(w, w), dot(o, w), dot(o, o) - Math.max(shape.fromRadius, shape.toRadius) ** 2);
    return pipe && [Math.max(reach[0], pipe[0]), Math.min(reach[1], pipe[1])];
}

// A place of the model in a frame of its own: at is where that frame begins, and axes where its three axes lead
const intoFrame = ({ at, axes }, place) => {
    const off = [place[0] - at[0], place[1] - at[1], place[2] - at[2]];
    return [dot(off, axes[0]), dot(off, axes[1]), dot(off, axes[2])];
};

// Looks at a model from a direction, and returns what each pixel of a picture of width by height shows of it, row by row: null, or how near
// its surface is to the viewer (over the ground, from the place [0, 0, 0]), its material and how far it is turned to the
// moon. The place [0, 0, 0] is in the middle and up px over the lower edge. turn is the cosine and the sine of the way from looking at the viewer to
// looking to the right and on to the back. scale is how many pixels a unit of the model gets. pitch turns it head over heels, around that place
function look(model, { width, height, up, turn, scale = 1, pitch = 0 }) {
    const [cos, sin] = turn;
    const [cosPitch, sinPitch] = [Math.cos(pitch), Math.sin(pitch)];
    // From [right, towards the viewer, up] on the screen to [forward, right, up] in the model
    const toModel = (x, near, z) => {
        const [f, r] = [cos * (near / scale) + sin * (x / scale), sin * (near / scale) - cos * (x / scale)];
        return [cosPitch * f - sinPitch * (z / scale), r, sinPitch * f + cosPitch * (z / scale)];
    };
    const moon = toModel(...MOON.map(value => value * scale));
    const reach = Math.ceil(Math.max(width, height) * 3) / 4;
    const seen = Array(width * height).fill(null);
    const steps = new Int32Array(width * height).fill(Math.ceil(2 * reach / STEP));

    // The first step at which a ray is inside of a shape is what it shows. A way over the ground to the viewer is half as
    // long on the screen
    for (const shape of model) {
        const { frame } = shape;
        const local = (place) => (frame ? intoFrame(frame, place) : place);
        const placeAt = (column, row, near) => local(toModel(column + 0.5 - width / 2, near, near / 2 + height - up - row - 0.5));
        const bounds = boundsOf(shape);
        const shownMoon = frame ? frame.axes.map(axis => dot(moon, axis)) : moon;
        // The part of the picture that the ball around it covers
        const middle = frame ? [0, 1, 2].map(i => frame.at[i] + bounds.middle.reduce((sum, value, j) => sum + value * frame.axes[j][i], 0)) : bounds.middle;
        const upright = [cosPitch * middle[0] + sinPitch * middle[2], middle[1], cosPitch * middle[2] - sinPitch * middle[0]];
        const [right, near] = [scale * (sin * upright[0] - cos * upright[1]), scale * (cos * upright[0] + sin * upright[1])];
        const [x, y] = [width / 2 + right, height - up - (scale * upright[2] - near / 2)];
        const size = bounds.radius * scale * 1.12 + 1.5;
        const columns = [Math.max(0, Math.floor(x - size)), Math.min(width - 1, Math.ceil(x + size))];
        const rows = [Math.max(0, Math.floor(y - size)), Math.min(height - 1, Math.ceil(y + size))];
        for (let row = rows[0]; row <= rows[1]; row++) for (let column = columns[0]; column <= columns[1]; column++) {
            const start = placeAt(column, row, 0);
            const end = placeAt(column, row, 1);
            const inside = reachOn(shape, bounds, start, [end[0] - start[0], end[1] - start[1], end[2] - start[2]]);
            if (!inside) continue;
            const at = row * width + column;
            const last = Math.min(steps[at], Math.ceil((reach - inside[0]) / STEP) + 1);
            for (let step = Math.max(0, Math.floor((reach - inside[1]) / STEP) - 1); step <= last; step++) {
                const depth = reach - step * STEP;
                if (depth <= -reach) break;
                const place = placeAt(column, row, depth);
                const out = surfaceAt(shape, place);
                if (!out || shape.cut?.(place)) continue;
                const light = (out[0] * shownMoon[0] + out[1] * shownMoon[1] + out[2] * shownMoon[2]) / (Math.sqrt(dot(out, out)) || 1);
                seen[at] = { near: depth, light, material: shape.paint?.(place) ?? shape.material };
                steps[at] = step;
                break;
            }
        }
    }
    return { width, height, seen };
}

const SIDES = [[0, -1], [-1, 0], [0, 1], [1, 0]];

// Draws what look() saw. materials has { lit, plain, dark } for each name, or { glow } for one that has the same colour in any
// light. Returns { base, tint }: the pixels of materials with isTint, which the client gives the colour of a player, are in a picture
// of their own. nears is how near each pixel is, also of the outline, or null for a clear one
function paint({ width, height, seen }, materials) {
    const at = (column, row) => (column < 0 || row < 0 || column >= width || row >= height ? null : seen[row * width + column]);
    const [base, tint] = [new Picture(width, height), new Picture(width, height)];
    const nears = Array(width * height).fill(null);
    for (let row = 0; row < height; row++) for (let column = 0; column < width; column++) {
        const hit = at(column, row);
        const beside = SIDES.map(([x, y]) => at(column + x, row + y));
        if (!hit) {
            const edges = beside.filter(Boolean);
            if (edges.length === 0) continue;
            base.set(column, row, OUTLINE);
            nears[row * width + column] = Math.max(...edges.map(({ near }) => near));
            continue;
        }
        const { lit, plain, dark, glow, isTint } = materials[hit.material];
        // Beside something that is much nearer it is in shade
        const isShaded = beside.some(other => other && other.near - hit.near > 2.6);
        const isRim = !glow && !isShaded && (!beside[0] || !beside[1]) && hit.light > 0.3;
        const color = isRim ? RIM : isShaded || hit.light <= PLAIN ? dark : hit.light > LIT ? lit : plain;
        (isTint && !isRim ? tint : base).set(column, row, glow ?? color);
        nears[row * width + column] = hit.near;
    }
    return { base, tint, nears };
}

const render = (model, materials, view) => paint(look(model, view), materials);

module.exports = { OUTLINE, ball, blade, limb, look, paint, render };
