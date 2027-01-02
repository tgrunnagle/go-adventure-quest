import { ROOM_THEMES } from './RoomThemes.js';

// Name of the sheet with a room theme's backdrop
export function backdropSheet(theme) {
    return `backdrop-${theme}`;
}

// File in sprites/ for each sheet. A pixel of it is a game pixel
export const SHEETS = {
    tiles: 'tiles.png',
    quest: 'quest.png', // drawn by scripts/generate-quest-art.js
    // The backdrop of each room theme. Drawn whole, so without frames
    ...Object.fromEntries(Object.keys(ROOM_THEMES).map(theme => [backdropSheet(theme), `${backdropSheet(theme)}.png`])),
};

// The five directions on the screen that an actor is drawn in: towards the viewer, half to the right, to the right, and
// half and fully away. The three to the left are the mirrored ones to the right (see FACINGS in ActorGameObject.js).
// Each has two frames of a step, side by side in the quest sheet, which has a row for each figure
export const ACTOR_POSES = ['Down', 'DownSide', 'Side', 'UpSide', 'Up'];
const actorRow = (kind, y, w, h) => ACTOR_POSES.flatMap((pose, i) => [0, 1].map(
    step => [kind + pose + step, { sheet: 'quest', x: (2 * i + step) * w, y, w, h }]));
// heroTint is what of a hero has the colour of its player
const actorFrames = ['hero', 'heroTint', 'skeleton', 'archer', 'marauder', 'hunter', 'shieldbearer']
    .flatMap((kind, row) => actorRow(kind, row * 36, 32, 36));
// The brute is larger. Its second row has the head down, for its charge
const bruteFrames = ['brute', 'bruteLow'].flatMap((kind, row) => actorRow(kind, 252 + row * 52, 48, 52));

// The Warden and Mother Osk are the largest. The two rows of the Warden are below the rolls, and the second one has the
// Warden bent forward, for the charge
const wardenFrames = ['warden', 'wardenLow'].flatMap((kind, row) => actorRow(kind, 468 + row * 64, 56, 64));
// The two rows of Mother Osk, upright and bent forward too, are below those of the Warden
const oskFrames = ['osk', 'oskLow'].flatMap((kind, row) => actorRow(kind, 596 + row * 64, 56, 64));

// A hero in a roll, in the same directions: four quarters of a turn forward, and the same of what is to be tinted.
// Below the brutes in the sheet, one after the other in rows that are as wide as those of the figures: two for each name
export const ROLL_FRAMES = 4;
const ROLL_TOP = 356;
const ROLL_SIZE = 28;
const ROLL_COLUMNS = 10;
const rollFrames = ['heroRoll', 'heroTintRoll'].flatMap((name, row) => ACTOR_POSES.flatMap((pose, i) => (
    Array.from({ length: ROLL_FRAMES }, (_, turn) => {
        const at = i * ROLL_FRAMES + turn;
        const [column, line] = [at % ROLL_COLUMNS, 2 * row + Math.floor(at / ROLL_COLUMNS)];
        return [name + pose + turn, {
            sheet: 'quest', x: column * ROLL_SIZE, y: ROLL_TOP + line * ROLL_SIZE, w: ROLL_SIZE, h: ROLL_SIZE,
        }];
    }))));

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
    ...Object.fromEntries([...actorFrames, ...bruteFrames, ...wardenFrames, ...oskFrames, ...rollFrames]),
    // To the right of the actors, in the same rows: the weapons, the shield in front of its owner and let down,
    ...Object.fromEntries([...bowFrames('archerBow', 320, 0), ...bowFrames('heroBow', 380, 0), ...bowFrames('hunterBow', 320, 30)]),
    shield: { sheet: 'quest', x: 456, y: 0, w: 12, h: 32 },
    shieldDown: { sheet: 'quest', x: 468, y: 0, w: 12, h: 16 },
    // (each frame of a weapon that sweeps ends at its tip)
    sword: { sheet: 'quest', x: 320, y: 106, w: 28, h: 10 },
    boneClub: { sheet: 'quest', x: 348, y: 106, w: 27, h: 10 },
    mace: { sheet: 'quest', x: 376, y: 106, w: 28, h: 10 },
    longsword: { sheet: 'quest', x: 404, y: 106, w: 36, h: 10 },
    maul: { sheet: 'quest', x: 320, y: 116, w: 32, h: 14 },
    axe: { sheet: 'quest', x: 352, y: 116, w: 28, h: 18 },
    // the glaive of the Warden and what it leaves,
    glaive: { sheet: 'quest', x: 320, y: 134, w: 52, h: 18 },
    greatsword: { sheet: 'quest', x: 372, y: 134, w: 46, h: 14 },
    // the bell on a pole of Mother Osk, which she leaves, and the door that she holds as a shield, up and let down,
    bellMace: { sheet: 'quest', x: 420, y: 134, w: 46, h: 18 },
    oskShield: { sheet: 'quest', x: 458, y: 34, w: 14, h: 46 },
    oskShieldDown: { sheet: 'quest', x: 412, y: 30, w: 18, h: 26 },
    // the larger bolt of Heavy Shot and a plain one,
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
    // the NPCs, to the right of the rolls, by the look that the server gives them,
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
    // mirrored left to right if flip is set and multiplied by tint if given, or all in that colour if isFlat is set
    draw(canvasCtx, name, x, y, { flip = false, tint = null, isFlat = false } = {}) {
        const { sheet, x: left, y: top, w: width, h: height } = FRAMES[name];

        canvasCtx.save();
        // Resizing a canvas turns smoothing back on, so this is set on every draw
        canvasCtx.imageSmoothingEnabled = false;
        if (flip) {
            canvasCtx.translate(2 * x + width, 0);
            canvasCtx.scale(-1, 1);
        }
        if (tint) {
            canvasCtx.drawImage(this.tintedFrame(name, tint, isFlat), x, y, width, height);
        } else {
            canvasCtx.drawImage(this.images[sheet], left, top, width, height, x, y, width, height);
        }
        canvasCtx.restore();
    }

    tintedFrame(name, tint, isFlat = false) {
        const key = `${name} ${tint} ${isFlat}`;
        if (!this.tinted.has(key)) {
            const { sheet, x, y, w, h } = FRAMES[name];
            const canvas = document.createElement('canvas');
            canvas.width = w;
            canvas.height = h;
            const ctx = canvas.getContext('2d');
            const drawFrame = () => ctx.drawImage(this.images[sheet], x, y, w, h, 0, 0, w, h);
            drawFrame();
            ctx.globalCompositeOperation = isFlat ? 'source-over' : 'multiply';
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
