// Draws the hero in all its poses and what it can hold, one sheet for each layer in public/sprites/actors/, and writes public/ActorFrames.js,
// which says where each frame is. All of these are checked in. Run from frontend/ after a change to poses.js, hero.js or
// solids.js, to the clips in public/Clips.js, or to the reach, the half arc or the clips of a weapon in public/Weapons.js:
//
//   node scripts/generate-actor-art.js              all layers, in less than a minute
//   node scripts/generate-actor-art.js sword        only one
//   node scripts/generate-actor-art.js --preview    also a page that shows the clips at their speed: .preview/clips.html, which is not checked in
const fs = require('fs');
const path = require('path');

const { writePreview } = require('./clip-preview');
const { BODY, THINGS, clipsOf, cutOut, drawBody, drawThing, partsOf } = require('./hero');
const { Picture } = require('./pixel-art');
const { CLIPS, frameCount } = require('../public/Clips.js');

const PUBLIC = path.join(__dirname, '../public');
const SHEET_WIDTH = 1024;

// Puts pictures into rows of a sheet, the highest ones first. Returns the height of the sheet, and sets x and y of each
function pack(pictures) {
    let [x, y, rowHeight] = [0, 0, 0];
    for (const entry of [...pictures].sort((a, b) => b.picture.height - a.picture.height)) {
        const { width, height } = entry.picture;
        if (x + width > SHEET_WIDTH) [x, y, rowHeight] = [0, y + rowHeight, 0];
        Object.assign(entry, { x, y });
        x += width;
        rowHeight = Math.max(rowHeight, height);
    }
    return y + rowHeight;
}

// Draws every frame of a layer. Returns its sheet, and by part and clip the numbers of its frames: x, y, width and height in the sheet, and where
// its left and its upper edge are from the place of the hero on the ground, one direction after the other. An empty frame has only zeros.
// The sheet of a body has a second half below, with what of each frame has the colour of a player
function drawLayer(layer) {
    const isBody = layer === BODY;
    const frames = {};
    const pictures = [];
    for (const clip of isBody ? Object.keys(CLIPS) : clipsOf(THINGS[layer])) {
        for (let direction = 0; direction < CLIPS[clip].directions; direction++) for (let frame = 0; frame < frameCount(CLIPS[clip]); frame++) {
            const body = drawBody(clip, direction, frame);
            const parts = isBody ? { body: body.base.over(body.tint) } : drawThing(THINGS[layer], clip, direction, frame, body);
            for (const part of partsOf(layer)) {
                const cut = cutOut(parts[part]);
                const numbers = (frames[part] ??= {})[clip] ??= [];
                const at = numbers.length;
                numbers.push(0, 0, 0, 0, 0, 0);
                if (!cut) continue;
                const entry = { ...cut, place: () => numbers.splice(at, 6, entry.x, entry.y, cut.picture.width, cut.picture.height, cut.left, cut.top) };
                if (isBody) entry.halves = [body.base, body.tint].map(half => half.part(cut.box));
                pictures.push(entry);
            }
        }
    }
    const height = pack(pictures);
    const sheet = new Picture(SHEET_WIDTH, isBody ? 2 * height : height);
    for (const { picture, halves = [picture], x, y, place } of pictures) {
        halves.forEach((half, i) => sheet.paste(half, x, y + i * height));
        place();
    }
    return { sheet, frames };
}

const moduleText = (frames) => `// Written by scripts/generate-actor-art.js together with the sheets in sprites/actors/, so do not change it by hand.
// By layer, part and clip, six numbers for each frame, one direction after the other: x, y, width and height in the sheet, and where its
// left and its upper edge are from the place of the actor on the ground. An empty frame has only zeros
export const ACTOR_FRAMES = {
${Object.entries(frames).map(([layer, parts]) => `    ${layer}: {
${Object.entries(parts).map(([part, clips]) => `        ${part}: {
${Object.entries(clips).map(([clip, numbers]) => `            ${clip}: [${numbers.join(',')}],`).join('\n')}
        },`).join('\n')}
    },`).join('\n')}
};
`;

const LAYERS = [BODY, ...Object.keys(THINGS)];

function main(args) {
    const names = args.filter(arg => !arg.startsWith('--'));
    const unknown = names.find(name => !LAYERS.includes(name));
    if (unknown) throw new Error(`There is no layer ${unknown}, only ${LAYERS.join(', ')}`);
    const file = path.join(PUBLIC, 'ActorFrames.js');
    const known = names.length && fs.existsSync(file) ? require(file).ACTOR_FRAMES : {};
    fs.mkdirSync(path.join(PUBLIC, 'sprites/actors'), { recursive: true });
    const frames = {};
    for (const layer of LAYERS) {
        // One that the module does not have yet is drawn too, as the module has to have all
        if (names.length && !names.includes(layer) && known[layer]) {
            frames[layer] = known[layer];
            continue;
        }
        const drawn = drawLayer(layer);
        frames[layer] = drawn.frames;
        drawn.sheet.save(path.join(PUBLIC, `sprites/actors/${layer}.png`));
    }
    fs.writeFileSync(file, moduleText(frames));
    if (args.includes('--preview')) console.log(writePreview(frames));
}

if (require.main === module) main(process.argv.slice(2));

module.exports = { drawLayer };
