import { ROOM_THEMES } from './RoomThemes.js';

// Canvas pixels (in game coordinates) per art pixel, each way
export const ART_SCALE = 2;

// Name of the sheet with a room theme's backdrop
export function backdropSheet(theme) {
    return `backdrop-${theme}`;
}

// File in sprites/ for each sheet, at one image pixel per art pixel
export const SHEETS = {
    player: 'player.png',
    archery: 'archery.png',
    tiles: 'tiles.png',
    cues: 'cues.png', // drawn by scripts/generate-art.js
    quest: 'quest.png', // drawn by scripts/generate-quest-art.js
    // The backdrop of each room theme, the size of a room. Drawn whole, so without frames
    ...Object.fromEntries(Object.keys(ROOM_THEMES).map(theme => [backdropSheet(theme), `${backdropSheet(theme)}.png`])),
};

const playerFrame = (column, row) => ({ sheet: 'player', x: column * 20, y: row * 20, w: 20, h: 20 });
const bowFrame = (column) => ({ sheet: 'archery', x: column * 16, y: 0, w: 16, h: 15 });
const cueFrame = (column) => ({ sheet: 'cues', x: column * 11, y: 0, w: 11, h: 11 });
const catchCueFrame = (column) => ({ sheet: 'cues', x: column * 24, y: 11, w: 24, h: 24 });

// The poses of an actor seen from above, in the order of their columns in the quest sheet, which has a
// row for each figure. Side faces right
export const ACTOR_POSES = ['Down0', 'Down1', 'Up0', 'Up1', 'Side0', 'Side1'];
const ACTOR_ROWS = ['hero', 'heroTint', 'skeleton', 'archer'];
const actorRow = (kind, y) => ACTOR_POSES.map((pose, column) => [kind + pose, { sheet: 'quest', x: column * 16, y, w: 16, h: 18 }]);
const actorFrames = [...ACTOR_ROWS.flatMap((kind, row) => actorRow(kind, row * 18)), ...actorRow('marauder', 156), ...actorRow('hunter', 174)];
// The brute is larger. Its second row has the head down, for its charge
const BRUTE_ROWS = ['brute', 'bruteLow'];
const bruteFrames = BRUTE_ROWS.flatMap((kind, row) => ACTOR_POSES.map(
    (pose, column) => [kind + pose, { sheet: 'quest', x: column * 24, y: 88 + row * 26, w: 24, h: 26 }]));

// The frames of each cue at the bow, in the order they show (see renderShotCue in
// PlayerGameObject.js)
export const SHOT_CUES = {
    fullCharge: ['chargeGlint0', 'chargeGlint1', 'chargeGlint2'],
    broken: ['breakPuff0', 'breakPuff1', 'breakPuff2'],
    ready: ['readyPip0', 'readyPip1'],
};

// The frames of each cue around a catching player, in the order they show (see renderCatchCue
// in PlayerGameObject.js)
export const CATCH_CUES = {
    open: ['catchOpen0', 'catchOpen1'],
    missed: ['catchMiss0', 'catchMiss1'],
    ready: ['catchReady0', 'catchReady1'],
};

// The tiles of a room theme, in the order of their columns in the tile sheet,
// which has a row per theme: inside a block, on top of one, standing on one, and
// hanging from one
export const TILES = [
    'Fill0', 'Fill1', 'Fill2', 'Top0', 'Top1', 'Plant0', 'Plant1', 'Hang',
];
const tileFrames = Object.keys(ROOM_THEMES).flatMap((theme, row) => TILES.map(
    (tile, column) => [theme + tile, { sheet: 'tiles', x: column * 10, y: row * 10, w: 10, h: 10 }]));

// Each named sprite's rectangle in its sheet, in art pixels. Everything with a
// direction is drawn facing right, except the arrow icon.
export const FRAMES = {
    legsIdle: playerFrame(0, 0),
    legsRun0: playerFrame(1, 0),
    legsRun1: playerFrame(2, 0),
    legsRun2: playerFrame(3, 0),
    legsRun3: playerFrame(4, 0),
    legsRise: playerFrame(0, 1),
    legsFall: playerFrame(1, 1),
    // Head and torso without the hood and tunic, which are grey in their own
    // frame so that they can be tinted
    body: playerFrame(2, 1),
    bodyTint: playerFrame(3, 1),

    // Bow and arm, from the string at rest to fully drawn
    bow0: bowFrame(0),
    bow1: bowFrame(1),
    bow2: bowFrame(2),
    bow3: bowFrame(3),
    arrow: { sheet: 'archery', x: 0, y: 16, w: 10, h: 5 },
    arrowIcon: { sheet: 'archery', x: 12, y: 16, w: 5, h: 7 },
    marker: { sheet: 'archery', x: 20, y: 16, w: 7, h: 5 },
    reticle: { sheet: 'archery', x: 28, y: 16, w: 15, h: 15 },
    // At the bow: a glint as a shot is fully charged, a snap and a puff as it breaks, and a
    // pip as the bow is ready again
    ...Object.fromEntries(Object.values(SHOT_CUES).flat().map((name, column) => [name, cueFrame(column)])),
    // Around a player: corners that close in as a catch window opens, spread out at a miss, and
    // show as dots when it can catch again
    ...Object.fromEntries(Object.values(CATCH_CUES).flat().map((name, column) => [name, catchCueFrame(column)])),

    // Actors: what is to be tinted of a hero is grey in its own frame. The weapons point right
    ...Object.fromEntries(actorFrames),
    ...Object.fromEntries(bruteFrames),
    sword: { sheet: 'quest', x: 0, y: 72, w: 14, h: 5 },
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
    hunterBow0: { sheet: 'quest', x: 96, y: 174, w: 10, h: 15 },
    hunterBow1: { sheet: 'quest', x: 106, y: 174, w: 10, h: 15 },
    hunterBow2: { sheet: 'quest', x: 116, y: 174, w: 10, h: 15 },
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
        this.loading = {}; // promises by sheet name, each resolved when its sheet loads
        this.tinted = new Map(); // canvases by frame name and colour
    }

    // Starts loading every sheet, once. The game does not wait for them:
    // whatever needs a sheet draws a plain shape until isLoaded() says it is there.
    load() {
        if (this.requested) return;
        this.requested = true;
        Object.entries(SHEETS).forEach(([sheet, file]) => {
            const image = new Image();
            this.loading[sheet] = new Promise(resolve => {
                image.onload = () => {
                    this.images[sheet] = image;
                    resolve();
                };
            });
            image.onerror = () => console.error(`Failed to load sprite sheet ${file}, drawing plain shapes instead`);
            image.src = new URL(`./sprites/${file}`, import.meta.url).href;
        });
    }

    // Resolves once the sheet has loaded, and never if it fails to. Starts loading
    whenLoaded(sheet) {
        this.load();
        return this.loading[sheet];
    }

    isLoaded(...sheets) {
        return sheets.every(sheet => sheet in this.images);
    }

    // Draws a frame of a loaded sheet with its top left corner at (x, y),
    // mirrored left to right if flip is set and multiplied by tint if given
    draw(canvasCtx, name, x, y, { flip = false, tint = null } = {}) {
        const frame = FRAMES[name];
        const width = frame.w * ART_SCALE;
        const height = frame.h * ART_SCALE;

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
