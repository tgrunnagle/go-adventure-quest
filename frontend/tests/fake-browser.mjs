// Stand-ins for the parts of the browser the game client uses, shared by tests
// that draw whole frames or run the Game itself.

import assert from 'node:assert/strict';

import { Constants } from '../public/Constants.js';

// A 2D context that records what is drawn, each entry as {name, args, x, y, fillStyle, font, scale, alpha}:
// the method, its arguments, and where its first point is on the canvas once
// the context's transform is applied. scale is how many pixels of the canvas a unit was wide then, and alpha how
// opaque all is drawn. polygons has the filled paths that have corners, each as {corners, fillStyle, alpha, order}, where
// order is the number of entries of drawn before it. strokes has the lines and the outlines of texts, each as
// {text, strokeStyle, lineWidth, alpha, order}, and for a line its paths, a list of corners for each, in place of a text.
export class FakeContext {
    constructor(canvas) {
        this.canvas = canvas;
        this.drawn = [];
        this.matrix = [1, 0, 0, 1, 0, 0];
        this.stack = [];
        this.path = [];
        this.polygons = [];
        this.strokes = [];
        this.globalAlpha = 1;
    }

    save() { this.stack.push([this.matrix, this.globalAlpha]); }
    restore() { [this.matrix, this.globalAlpha] = this.stack.pop() ?? [this.matrix, this.globalAlpha]; }
    clip() {}
    getTransform() { return this.matrix; }
    setTransform(...args) { this.matrix = Array.isArray(args[0]) ? args[0] : args; }

    multiply([a, b, c, d, e, f]) {
        const [A, B, C, D, E, F] = this.matrix;
        this.matrix = [A * a + C * b, B * a + D * b, A * c + C * d, B * c + D * d, A * e + C * f + E, B * e + D * f + F];
    }

    translate(x, y) { this.multiply([1, 0, 0, 1, x, y]); }
    scale(x, y) { this.multiply([x, 0, 0, y, 0, 0]); }
    rotate(angle) {
        const [cos, sin] = [Math.cos(angle), Math.sin(angle)];
        this.multiply([cos, sin, -sin, cos, 0, 0]);
    }

    at(x, y) {
        const [a, b, c, d, e, f] = this.matrix;
        return [a * x + c * y + e, b * x + d * y + f];
    }

    record(name, args, left, top) {
        const [x, y] = this.at(left, top);
        this.drawn.push({ name, args, x, y, fillStyle: this.fillStyle, font: this.font, scale: this.matrix[0], alpha: this.globalAlpha });
    }

    fillRect(...args) { this.record('fillRect', args, args[0], args[1]); }
    strokeRect(...args) { this.record('strokeRect', args, args[0], args[1]); }
    arc(...args) { this.record('arc', args, args[0], args[1]); }
    ellipse(...args) { this.record('ellipse', args, args[0], args[1]); }
    fillText(...args) { this.record('fillText', args, args[1], args[2]); }
    drawImage(...args) {
        // As in a browser, for a canvas without a size
        if (args[0].width === 0 || args[0].height === 0) throw new Error('InvalidStateError');
        const [x, y] = args.length > 5 ? args.slice(5) : args.slice(1);
        this.record('drawImage', args, x, y);
    }

    measureText(text) { return { width: text.length * 8 }; }
    beginPath() { this.path = []; }
    closePath() {}
    moveTo(x, y) { this.path.push([this.at(x, y)]); }
    lineTo(x, y) { this.path.at(-1)?.push(this.at(x, y)); }
    stroke() {
        this.strokeText();
        this.strokes.at(-1).paths = [...this.path];
    }
    strokeText(text) {
        const { strokeStyle, lineWidth, globalAlpha: alpha, drawn } = this;
        this.strokes.push({ text, strokeStyle, lineWidth, alpha, order: drawn.length });
    }
    fill() {
        this.path.forEach(corners => this.polygons.push(
            { corners, fillStyle: this.fillStyle, alpha: this.globalAlpha, order: this.drawn.length }));
    }
}

export class FakeCanvas {
    constructor(width = 800, height = 800) {
        Object.assign(this, { width, height, clientWidth: width, clientHeight: height, clientLeft: 0, clientTop: 0 });
        this.style = {};
        this.isConnected = true;
        this.ctx = new FakeContext(this);
    }

    getContext() { return this.ctx; }
    getBoundingClientRect() { return { left: 0, top: 0 }; }
    addEventListener() {}
}

// Installs the browser globals GameModule.js needs, and returns what the tests
// control: the messages the client sent and the listeners it added
export function installFakeBrowser() {
    const listeners = {};
    const addEventListener = (type, listener) => { (listeners[type] ??= new Set()).add(listener); };
    const removeEventListener = (type, listener) => { listeners[type]?.delete(listener); };
    const sent = [];

    globalThis.WebSocket = class {
        static OPEN = 1;
        readyState = 1;
        send(message) { sent.push(JSON.parse(message)); }
        close() {}
    };
    globalThis.Image = class {};
    globalThis.requestAnimationFrame = () => 1;
    globalThis.cancelAnimationFrame = () => {};
    globalThis.document = { createElement: () => new FakeCanvas(), addEventListener, removeEventListener, hasFocus: () => true, querySelector: () => null };
    globalThis.window = { addEventListener, removeEventListener };

    return {
        sent,
        dispatch: (type, event) => listeners[type]?.forEach(listener => listener(event)),
    };
}

// A controller as a browser reports it. Set axes and buttons to what is held, as in
// fakePad({ axes: { 0: 1 }, buttons: { 7: 0.5 } }) for the left stick and half a right trigger.
export const fakePad = ({ axes = {}, buttons = {}, ...state } = {}) => ({
    index: 0, connected: true, mapping: 'standard',
    axes: Array.from({ length: 4 }, (_, i) => axes[i] ?? 0),
    buttons: Array.from({ length: 17 }, (_, i) => ({ value: buttons[i] ?? 0, pressed: (buttons[i] ?? 0) > 0 })),
    ...state,
});

// A Web Audio API that starts suspended, as before the first click or key, and
// lists every oscillator and noise source it started, with the peak of its gain
// and the times it starts and stops at
export class FakeAudioContext {
    static created = [];

    constructor() {
        this.state = 'suspended';
        this.currentTime = 5; // the page has been open for a while
        this.sampleRate = 8000;
        this.destination = {};
        this.started = [];
        FakeAudioContext.created.push(this);
    }

    resume() {
        this.state = 'running';
        return Promise.resolve();
    }

    param() {
        const param = {
            peak: 0,
            setValueAtTime: (value) => { param.peak = Math.max(param.peak, value); },
            exponentialRampToValueAtTime: (value) => {
                if (!(value > 0)) throw new RangeError('an exponential ramp needs a value above 0');
            },
        };
        return param;
    }

    node(extra) {
        const node = { outputs: [], connect: (other) => { node.outputs.push(other); }, ...extra };
        return node;
    }

    source(extra) {
        const node = this.node({
            start: (at) => {
                let next = node;
                while (next && !next.gain) [next] = next.outputs;
                node.entry = { wave: node.type ?? 'noise', peak: next.gain.peak, start: at };
                this.started.push(node.entry);
            },
            stop: (at) => { node.entry.stop = at; },
            ...extra,
        });
        return node;
    }

    createGain() { return this.node({ gain: this.param() }); }
    createBiquadFilter() { return this.node({ frequency: this.param() }); }
    createOscillator() { return this.source({ frequency: this.param() }); }
    createBufferSource() { return this.source({}); }
    createBuffer(channels, length) { return { getChannelData: () => new Float32Array(length) }; }
}

// Plays a game in a window of a size, which its canvas fills. game is that of GameModule.js. The world is 2000x1500, and
// everybody in it is one of the states. Returns the canvas and a function that draws a frame and returns what it drew
export function playInWindow(game, [width, height], states, { pixelRatio = 1, sentSize = [800, 600], worldSize = [2000, 1500] } = {}) {
    game.cleanupGame();
    window.devicePixelRatio = pixelRatio;
    const canvas = new FakeCanvas(width, height);
    game.initGame(canvas, 'room', states[0].id, 'token', ...sentSize);
    const receive = (type, payload) => game.handleMessage({ data: JSON.stringify({ type, payload }) });
    receive('RejoinGameResponse', { success: true, playerId: states[0].id, mapTheme: 'vale', mapSizeX: worldSize[0], mapSizeY: worldSize[1] });
    receive('GameState', { seq: 1, fullUpdate: true, objectStates: statesById(...states) });
    const frame = (timestamp = performance.now()) => {
        canvas.ctx.drawn = [];
        game.animate(timestamp);
        return canvas.ctx.drawn;
    };
    return { canvas, frame, receive };
}

// Where the canvas shows a place of the world, as {x, y} in game pixels, or with inBody the middle of the body
// of an actor that stands there
export const shownAt = ({ camera }, x, y, { inBody = false } = {}) => {
    const shown = camera.toCanvas({ x, y });
    return { x: shown.x, y: shown.y - (inBody ? Constants.BODY_HEIGHT_PX : 0) };
};

// Replaces performance.now() for the rest of a test. Set clock.now to move it.
export function fakeClock(t, now = 10_000) {
    const clock = { now };
    t.mock.method(performance, 'now', () => clock.now);
    return clock;
}

export const assertNear = (actual, expected, message) => (
    assert.ok(Math.abs(actual - expected) < 1e-6, `${message}: ${actual} is not ${expected}`)
);

export const heroState = (id, state) => ({
    id, objectType: 'hero', name: id, x: 100, y: 100, dx: 0, dy: 0, dir: 0, rad: 14, h: 100, mh: 100, dead: false,
    sw: '', act: '', st: 100, mst: 100, mp: 100, mmp: 100, kills: 0, cp: '', ...state,
});
export const boltState = (id, state) => ({
    id, objectType: 'bolt', x: 50, y: 50, dx: 10, dy: 0, dir: 0, rad: 5, ...state,
});
// A 100 px square block with its top left corner at (x, y)
export const blockState = (id, x, y) => ({
    id, objectType: 'block', pts: [[0, 0], [100, 0], [100, 100], [0, 100]].map(([dx, dy]) => ({ X: x + dx, Y: y + dy })),
});

export const statesById = (...states) => Object.fromEntries(states.map(state => [state.id, state]));
export const actorDied = (objectID, killerIDs, position = { x: 100, y: 100 }) => ({
    type: 'actor_died', data: { objectID, killerIDs, ...position },
});
