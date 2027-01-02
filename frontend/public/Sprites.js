import { ACTOR_FRAMES } from './ActorFrames.js';
import { ROOM_THEMES } from './RoomThemes.js';

// Name of the sheet with a room theme's backdrop
export function backdropSheet(theme) {
    return `backdrop-${theme}`;
}

// File in sprites/ for each sheet. A pixel of it is a game pixel
export const SHEETS = {
    tiles: 'tiles.png',
    quest: 'quest.png', // drawn by scripts/generate-quest-art.js
    // The actors in poses and what they hold, a sheet for each layer, drawn by scripts/generate-actor-art.js
    ...Object.fromEntries(Object.keys(ACTOR_FRAMES).map(layer => [layer, `actors/${layer}.png`])),
    // The backdrop of each room theme. Drawn whole, so without frames
    ...Object.fromEntries(Object.keys(ROOM_THEMES).map(theme => [backdropSheet(theme), `${backdropSheet(theme)}.png`])),
};

// The five directions on the screen that an enemy is drawn in: towards the viewer, half to the right, to the right, and
// half and fully away. The three to the left are the mirrored ones to the right (see FACINGS in ActorGameObject.js).
// Each has two frames of a step, side by side in the quest sheet, which has a row for each figure
export const ACTOR_POSES = ['Down', 'DownSide', 'Side', 'UpSide', 'Up'];
const actorRow = (kind, y, w, h) => ACTOR_POSES.flatMap((pose, i) => [0, 1].map(
    step => [kind + pose + step, { sheet: 'quest', x: (2 * i + step) * w, y, w, h }]));
// Below two rows that are free
const actorFrames = ['skeleton', 'archer', 'marauder', 'hunter', 'shieldbearer']
    .flatMap((kind, row) => actorRow(kind, 72 + row * 36, 32, 36));
// The brute is larger. Its second row has the head down, for its charge
const bruteFrames = ['brute', 'bruteLow'].flatMap((kind, row) => actorRow(kind, 252 + row * 52, 48, 52));

// The Warden is the largest, below rows that are free but for the NPCs at their right end. Its second row has it bent forward, for its charge
const wardenFrames = ['warden', 'wardenLow'].flatMap((kind, row) => actorRow(kind, 468 + row * 64, 56, 64));

// The three frames of a bow, side by side: at rest, half drawn and fully drawn
const bowFrames = (name, x, y) => [0, 1, 2].map(i => [name + i, { sheet: 'quest', x: x + i * 20, y, w: 20, h: 30 }]);

// The tiles of a room theme, in the order of their columns in the tile sheet, which has a row per theme: the top of a
// cell of a wall, and the two sides that face the viewer. Each has a clear pixel around it
const TILES = [
    ...['Top0', 'Top1', 'Top2'].map((name, i) => ({ name, x: i * 30, w: 30, h: 15 })),
    ...['Left0', 'Left1', 'Right0', 'Right1'].map((name, i) => ({ name, x: 90 + i * 16, w: 16, h: 64 })),
];
export const TILE_SHEET_WIDTH = 154;
export const TILE_ROW_HEIGHT = 64;
const tileFrames = Object.keys(ROOM_THEMES).flatMap((theme, row) => TILES.map(
    ({ name, ...frame }) => [theme + name, { sheet: 'tiles', y: row * TILE_ROW_HEIGHT, ...frame }]));

// Each named sprite's rectangle in its sheet. Everything with a direction is drawn facing right
export const FRAMES = {
    ...Object.fromEntries([...actorFrames, ...bruteFrames, ...wardenFrames]),
    // To the right of the actors, in the same rows: the weapons, the shield in front of its owner and let down,
    ...Object.fromEntries([...bowFrames('archerBow', 320, 0), ...bowFrames('hunterBow', 320, 30)]),
    bow: { sheet: 'quest', x: 380, y: 0, w: 20, h: 30 }, // that of heroes, as it lies on the ground
    shield: { sheet: 'quest', x: 456, y: 0, w: 12, h: 32 },
    shieldDown: { sheet: 'quest', x: 468, y: 0, w: 12, h: 16 },
    // (those of heroes as they lie on the ground, and those of enemies, whose frames end at their tip)
    sword: { sheet: 'quest', x: 320, y: 106, w: 28, h: 10 },
    boneClub: { sheet: 'quest', x: 348, y: 106, w: 27, h: 10 },
    mace: { sheet: 'quest', x: 376, y: 106, w: 28, h: 10 },
    longsword: { sheet: 'quest', x: 404, y: 106, w: 36, h: 10 },
    maul: { sheet: 'quest', x: 320, y: 116, w: 32, h: 14 },
    axe: { sheet: 'quest', x: 352, y: 116, w: 28, h: 18 },
    // the glaive of the Warden and what it leaves, a bolt and the larger one of Heavy Shot,
    glaive: { sheet: 'quest', x: 320, y: 134, w: 52, h: 18 },
    greatsword: { sheet: 'quest', x: 372, y: 134, w: 46, h: 14 },
    heavyBolt: { sheet: 'quest', x: 320, y: 152, w: 38, h: 16 },
    bolt: { sheet: 'quest', x: 384, y: 92, w: 24, h: 10 },
    // what Firebolt and Fireball shoot,
    firebolt: { sheet: 'quest', x: 358, y: 152, w: 30, h: 14 },
    fireball: { sheet: 'quest', x: 388, y: 152, w: 40, h: 22 },
    // and Ice Bolt and Lightning,
    icebolt: { sheet: 'quest', x: 428, y: 152, w: 32, h: 14 },
    lightning: { sheet: 'quest', x: 428, y: 166, w: 46, h: 12 },
    // the reticle, what the guard of a hero covers, the two frames of the stars over somebody who is staggered,
    reticle: { sheet: 'quest', x: 380, y: 30, w: 30, h: 30 },
    guard: { sheet: 'quest', x: 440, y: 0, w: 16, h: 44 },
    stars0: { sheet: 'quest', x: 320, y: 92, w: 32, h: 14 },
    stars1: { sheet: 'quest', x: 352, y: 92, w: 32, h: 14 },
    // the NPCs, by the look that the server gives them,
    maren: { sheet: 'quest', x: 288, y: 360, w: 32, h: 36 },
    tobb: { sheet: 'quest', x: 324, y: 360, w: 32, h: 36 },
    hangedMan: { sheet: 'quest', x: 360, y: 360, w: 56, h: 72 },
    ilse: { sheet: 'quest', x: 420, y: 360, w: 32, h: 36 },
    peddler: { sheet: 'quest', x: 456, y: 360, w: 32, h: 40 },
    cart: { sheet: 'quest', x: 420, y: 404, w: 64, h: 36 },
    pell: { sheet: 'quest', x: 492, y: 360, w: 24, h: 30 },
    dace: { sheet: 'quest', x: 520, y: 360, w: 32, h: 36 },
    aldous: { sheet: 'quest', x: 492, y: 400, w: 32, h: 40 },
    woodenHorse: { sheet: 'quest', x: 528, y: 400, w: 28, h: 28 },
    ragDoll: { sheet: 'quest', x: 288, y: 400, w: 20, h: 26 },
    tinWhistle: { sheet: 'quest', x: 312, y: 400, w: 28, h: 18 },
    inscription: { sheet: 'quest', x: 288, y: 428, w: 36, h: 36 },
    // and the fire of a checkpoint: out, and lit in two frames
    fireOut: { sheet: 'quest', x: 320, y: 60, w: 28, h: 32 },
    fireLit0: { sheet: 'quest', x: 348, y: 60, w: 28, h: 32 },
    fireLit1: { sheet: 'quest', x: 376, y: 60, w: 28, h: 32 },

    ...Object.fromEntries(tileFrames),
};

function createCanvas(width, height) {
    const canvas = document.createElement('canvas');
    Object.assign(canvas, { width, height });
    return canvas;
}

export class Sprites {
    constructor() {
        this.requested = false;
        this.images = {}; // loaded sheets by name
        this.filled = new Map(); // canvases by frame name and colour
        this.coloured = new Map(); // canvases by layer and colour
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
    // mirrored left to right if flip is set, and all in a colour if fill is given
    draw(canvasCtx, name, x, y, { flip = false, fill = null } = {}) {
        const { sheet, x: left, y: top, w: width, h: height } = FRAMES[name];

        canvasCtx.save();
        // Resizing a canvas turns smoothing back on, so this is set on every draw
        canvasCtx.imageSmoothingEnabled = false;
        if (flip) {
            canvasCtx.translate(2 * x + width, 0);
            canvasCtx.scale(-1, 1);
        }
        if (fill) {
            canvasCtx.drawImage(this.filledFrame(name, fill), x, y, width, height);
        } else {
            canvasCtx.drawImage(this.images[sheet], left, top, width, height, x, y, width, height);
        }
        canvasCtx.restore();
    }

    filledFrame(name, color) {
        const key = `${name} ${color}`;
        if (!this.filled.has(key)) {
            const { sheet, x, y, w, h } = FRAMES[name];
            const canvas = createCanvas(w, h);
            const ctx = canvas.getContext('2d');
            ctx.drawImage(this.images[sheet], x, y, w, h, 0, 0, w, h);
            // Only where the frame is
            ctx.globalCompositeOperation = 'source-in';
            ctx.fillStyle = color;
            ctx.fillRect(0, 0, w, h);
            this.filled.set(key, canvas);
        }
        return this.filled.get(key);
    }

    // Draws a picture of a loaded layer of an actor that stands at (x, y): one of a part and a clip in ACTOR_FRAMES, by its
    // number in the clip. With a color, that of a player, what is to have it does
    drawLayer(canvasCtx, layer, part, clip, index, x, y, color = null) {
        const [fromX, fromY, width, height, left, top] = ACTOR_FRAMES[layer][part][clip].slice(6 * index, 6 * index + 6);
        if (!width) return;
        canvasCtx.save();
        canvasCtx.imageSmoothingEnabled = false;
        const image = color ? this.colouredSheet(layer, color) : this.images[layer];
        canvasCtx.drawImage(image, fromX, fromY, width, height, x + left, y + top, width, height);
        canvasCtx.restore();
    }

    // The sheet of a body in the colour of a player, all at once. What is to have the colour is grey, and in the lower half of
    // the picture, at the same place as the rest of its frame in the upper one
    colouredSheet(layer, color) {
        const key = `${layer} ${color}`;
        if (!this.coloured.has(key)) {
            const image = this.images[layer];
            const [width, height] = [image.width, image.height / 2];
            const canvas = createCanvas(width, height);
            const ctx = canvas.getContext('2d');
            const drawGrey = () => ctx.drawImage(image, 0, height, width, height, 0, 0, width, height);
            drawGrey();
            ctx.globalCompositeOperation = 'multiply';
            ctx.fillStyle = color;
            ctx.fillRect(0, 0, width, height);
            // The fill also covered the transparent pixels: cut it back to the grey ones
            ctx.globalCompositeOperation = 'destination-in';
            drawGrey();
            ctx.globalCompositeOperation = 'source-over';
            ctx.drawImage(image, 0, 0, width, height, 0, 0, width, height);
            this.coloured.set(key, canvas);
        }
        return this.coloured.get(key);
    }

    // Drops what was coloured. The sheets stay loaded.
    reset() {
        this.filled.clear();
        this.coloured.clear();
    }
}

// The sheets, shared by everything that draws
export const sprites = new Sprites();
