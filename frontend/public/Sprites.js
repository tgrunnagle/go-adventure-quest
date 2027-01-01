import { ROOM_THEMES } from './RoomThemes.js';

// Canvas pixels (in game coordinates) per art pixel, each way, of every frame without a scale of its own
export const ART_SCALE = 2;

// Name of the sheet with a room theme's backdrop
export function backdropSheet(theme) {
    return `backdrop-${theme}`;
}

// File in sprites/ for each sheet, at one image pixel per art pixel
export const SHEETS = {
    tiles: 'tiles.png',
    quest: 'quest.png', // drawn by scripts/generate-quest-art.js
    // The backdrop of each room theme. Drawn whole, so without frames
    ...Object.fromEntries(Object.keys(ROOM_THEMES).map(theme => [backdropSheet(theme), `${backdropSheet(theme)}.png`])),
};

// The poses of an actor, in the order of their columns in the quest sheet, which has a
// row for each figure. Side faces right
export const ACTOR_POSES = ['Down0', 'Down1', 'Up0', 'Up1', 'Side0', 'Side1'];
const ACTOR_ROWS = ['hero', 'heroTint', 'skeleton', 'archer'];
const actorRow = (kind, y) => ACTOR_POSES.map((pose, column) => [kind + pose, { sheet: 'quest', x: column * 16, y, w: 16, h: 18 }]);
const actorFrames = [...ACTOR_ROWS.flatMap((kind, row) => actorRow(kind, row * 18)), ...actorRow('marauder', 156), ...actorRow('hunter', 174),
    ...actorRow('shieldbearer', 228)];
// The brute is larger. Its second row has the head down, for its charge
const BRUTE_ROWS = ['brute', 'bruteLow'];
const bruteFrames = BRUTE_ROWS.flatMap((kind, row) => ACTOR_POSES.map(
    (pose, column) => [kind + pose, { sheet: 'quest', x: column * 24, y: 88 + row * 26, w: 24, h: 26 }]));

// The Warden is the largest. Its second row has it bent forward, for its charge
const wardenFrames = ['warden', 'wardenLow'].flatMap((kind, row) => ACTOR_POSES.map(
    (pose, column) => [kind + pose, { sheet: 'quest', x: column * 28, y: 246 + row * 32, w: 28, h: 32 }]));

// A hero in a roll: four quarters of a turn to the right, and the same of what is to be tinted
export const ROLL_FRAMES = 4;
const rollFrames = ['heroRoll', 'heroTintRoll'].flatMap((name, i) => Array.from({ length: ROLL_FRAMES }, (_, turn) => (
    [name + turn, { sheet: 'quest', x: (i * ROLL_FRAMES + turn) * 14, y: 192, w: 14, h: 14 }])));

// The tiles of a room theme, in the order of their columns in the tile sheet, which has a row per theme: the top of a
// cell of a wall, and the two sides that face the viewer. Each has a clear pixel around it, and is drawn at one game
// pixel per art pixel, or the slanted edges of two neighbours would not meet
const TILES = [
    ...['Top0', 'Top1', 'Top2'].map((name, i) => ({ name, x: i * 30, w: 30, h: 15 })),
    ...['Left0', 'Left1', 'Right0', 'Right1'].map((name, i) => ({ name, x: 90 + i * 16, w: 16, h: 64 })),
];
export const TILE_SHEET_WIDTH = 154;
export const TILE_ROW_HEIGHT = 64;
const tileFrames = Object.keys(ROOM_THEMES).flatMap((theme, row) => TILES.map(
    ({ name, ...frame }) => [theme + name, { sheet: 'tiles', y: row * TILE_ROW_HEIGHT, scale: 1, ...frame }]));

// Each named sprite's rectangle in its sheet, in art pixels. Everything with a
// direction is drawn facing right.
export const FRAMES = {
    // Actors: what is to be tinted of a hero is grey in its own frame. The weapons point right
    ...Object.fromEntries(actorFrames),
    ...Object.fromEntries(bruteFrames),
    ...Object.fromEntries(wardenFrames),
    ...Object.fromEntries(rollFrames),
    // Each frame of a weapon that sweeps ends at its tip
    sword: { sheet: 'quest', x: 0, y: 72, w: 13, h: 5 },
    boneClub: { sheet: 'quest', x: 14, y: 72, w: 14, h: 5 },
    // At rest, half drawn and fully drawn
    archerBow0: { sheet: 'quest', x: 74, y: 72, w: 10, h: 15 },
    archerBow1: { sheet: 'quest', x: 84, y: 72, w: 10, h: 15 },
    archerBow2: { sheet: 'quest', x: 94, y: 72, w: 10, h: 15 },
    maul: { sheet: 'quest', x: 104, y: 72, w: 16, h: 7 },
    bolt: { sheet: 'quest', x: 120, y: 72, w: 12, h: 5 },
    // Of heroes only
    longsword: { sheet: 'quest', x: 0, y: 140, w: 18, h: 5 },
    heroBow0: { sheet: 'quest', x: 18, y: 140, w: 10, h: 15 },
    heroBow1: { sheet: 'quest', x: 28, y: 140, w: 10, h: 15 },
    heroBow2: { sheet: 'quest', x: 38, y: 140, w: 10, h: 15 },
    // Of the marauder and of the hunter, each beside its row
    axe: { sheet: 'quest', x: 96, y: 156, w: 15, h: 9 },
    reticle: { sheet: 'quest', x: 112, y: 156, w: 15, h: 15 },
    hunterBow0: { sheet: 'quest', x: 96, y: 174, w: 10, h: 15 },
    hunterBow1: { sheet: 'quest', x: 106, y: 174, w: 10, h: 15 },
    hunterBow2: { sheet: 'quest', x: 116, y: 174, w: 10, h: 15 },
    // Of the shieldbearer, beside its row: its shield in front of it, and let down
    mace: { sheet: 'quest', x: 96, y: 228, w: 14, h: 5 },
    shield: { sheet: 'quest', x: 110, y: 228, w: 6, h: 16 },
    shieldDown: { sheet: 'quest', x: 116, y: 228, w: 6, h: 8 },
    // Of the Warden, below its rows, and what it leaves
    glaive: { sheet: 'quest', x: 0, y: 310, w: 26, h: 9 },
    greatsword: { sheet: 'quest', x: 26, y: 310, w: 23, h: 7 },
    // What the guard of a hero covers, and the two frames of the stars over somebody who is staggered
    guard: { sheet: 'quest', x: 0, y: 206, w: 8, h: 22 },
    stars0: { sheet: 'quest', x: 8, y: 206, w: 16, h: 7 },
    stars1: { sheet: 'quest', x: 24, y: 206, w: 16, h: 7 },
    // The fire of a checkpoint: out, and lit in two frames
    fireOut: { sheet: 'quest', x: 32, y: 72, w: 14, h: 16 },
    fireLit0: { sheet: 'quest', x: 46, y: 72, w: 14, h: 16 },
    fireLit1: { sheet: 'quest', x: 60, y: 72, w: 14, h: 16 },

    ...Object.fromEntries(tileFrames),
};

export class Sprites {
    constructor() {
        this.requested = false;
        this.images = {}; // loaded sheets by name
        this.tinted = new Map(); // canvases by frame name and colour
    }

    // Starts loading every sheet, once. The game does not wait for them:
    // whatever needs a sheet draws a plain shape until isLoaded() says it is there.
    load() {
        if (this.requested) return;
        this.requested = true;
        Object.entries(SHEETS).forEach(([sheet, file]) => {
            const image = new Image();
            image.onload = () => {
                this.images[sheet] = image;
            };
            image.onerror = () => console.error(`Failed to load sprite sheet ${file}, drawing plain shapes instead`);
            image.src = new URL(`./sprites/${file}`, import.meta.url).href;
        });
    }

    isLoaded(...sheets) {
        return sheets.every(sheet => sheet in this.images);
    }

    // Draws a frame of a loaded sheet with its top left corner at (x, y),
    // mirrored left to right if flip is set and multiplied by tint if given
    draw(canvasCtx, name, x, y, { flip = false, tint = null } = {}) {
        const frame = FRAMES[name];
        const { scale = ART_SCALE } = frame;
        const width = frame.w * scale;
        const height = frame.h * scale;

        canvasCtx.save();
        // Resizing a canvas turns smoothing back on, so this is set on every draw
        canvasCtx.imageSmoothingEnabled = false;
        if (flip) {
            canvasCtx.translate(2 * x + width, 0);
            canvasCtx.scale(-1, 1);
        }
        if (tint) {
            canvasCtx.drawImage(this.tintedFrame(name, tint), x, y, width, height);
        } else {
            canvasCtx.drawImage(this.images[frame.sheet], frame.x, frame.y, frame.w, frame.h, x, y, width, height);
        }
        canvasCtx.restore();
    }

    tintedFrame(name, tint) {
        const key = `${name} ${tint}`;
        if (!this.tinted.has(key)) {
            const { sheet, x, y, w, h } = FRAMES[name];
            const canvas = document.createElement('canvas');
            canvas.width = w;
            canvas.height = h;
            const ctx = canvas.getContext('2d');
            const drawFrame = () => ctx.drawImage(this.images[sheet], x, y, w, h, 0, 0, w, h);
            drawFrame();
            ctx.globalCompositeOperation = 'multiply';
            ctx.fillStyle = tint;
            ctx.fillRect(0, 0, w, h);
            // The fill also covered the transparent pixels: cut it back to the frame
            ctx.globalCompositeOperation = 'destination-in';
            drawFrame();
            this.tinted.set(key, canvas);
        }
        return this.tinted.get(key);
    }

    // Drops the cached tinted frames. The sheets stay loaded.
    reset() {
        this.tinted.clear();
    }
}

// The sheets, shared by everything that draws
export const sprites = new Sprites();
