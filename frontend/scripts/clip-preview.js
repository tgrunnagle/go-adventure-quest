// A page that shows each clip with each weapon, towards several sides and at the speed of the game: .preview/clips.html, which is not checked in.
// generate-actor-art.js writes it with --preview
const fs = require('fs');
const path = require('path');

const { BODY, THINGS, clipsOf } = require('./hero');
const { CLIPS, frameCount } = require('../public/Clips.js');
const { Constants } = require('../public/Constants.js');
const { WALK_CYCLE_PX } = require('../public/Animation.js');

const ROOT = path.join(__dirname, '..');
const read = (file) => JSON.parse(fs.readFileSync(path.join(ROOT, '../backend/pkg/quest', file), 'utf8'));

// How long each part of a clip with a weapon takes in the game, in ms. A skill may take longer than the one that is shown
function partTimes(clip, weapon) {
    const { attackSets, weapons } = read('items.json');
    const { hero: { roll } } = read('kinds.json');
    const skill = { bash: 'bash', whirl: 'whirl', cast: 'firebolt', raise: 'nova' }[clip];
    const active = read('progression.json').skillTrees.flatMap(({ skills }) => skills).find(known => known.skill === skill)?.active.attack;
    const { attackSet, primary } = weapons.find(known => known.weapon === weapon) ?? weapons[0];
    const { windupMs, recoveryMs } = active ?? { ...attackSets[attackSet].primary, ...primary };
    return { windup: windupMs, recovery: recoveryMs, roll: roll.movingMs, recover: roll.recoveryMs };
}

// The frames of a clip in the order in which they show, each with how long it does, in ms
function timesOf(name, weapon) {
    const { parts, count } = CLIPS[name];
    if (parts) {
        const times = partTimes(name, weapon);
        return Object.entries(parts).flatMap(([part, starts]) => starts.map((start, i) => ((starts[i + 1] ?? 1) - start) * times[part]));
    }
    const { speedPxPerSec } = read('kinds.json').hero;
    const walkMs = 1000 * WALK_CYCLE_PX / speedPxPerSec / count;
    return Array(count).fill({ stand: Constants.HERO_STAND_FRAME_MS, standTwo: Constants.HERO_STAND_FRAME_MS, stagger: Constants.ACTOR_STAGGER_FRAME_MS }[name] ?? walkMs);
}

// What the page shows: each layer that a hand holds in each of its clips, and the clips without one
function rows() {
    const layers = Object.keys(THINGS).filter(layer => THINGS[layer].hangsOn === 'hand');
    const held = layers.flatMap(layer => clipsOf(THINGS[layer]).map(clip => ({ layer, clip })));
    const alone = Object.keys(CLIPS).filter(clip => !held.some(row => row.clip === clip)).map(clip => ({ layer: null, clip }));
    return [...held, ...alone].map(row => ({ ...row, times: timesOf(row.clip, row.layer), count: frameCount(CLIPS[row.clip]), directions: CLIPS[row.clip].directions }));
}

// Runs in the page
function show({ body, frames, sheets, rows: clips, color }) {
    const images = Object.fromEntries(Object.entries(sheets).map(([layer, src]) => [layer, Object.assign(new Image(), { src })]));
    const [width, height, feet, zoom] = [170, 150, { x: 85, y: 95 }, 2];
    Promise.all(Object.values(images).map(image => image.decode())).then(() => {
        const sheet = images[body];
        const tinted = document.createElement('canvas');
        Object.assign(tinted, { width: sheet.width, height: sheet.height / 2 });
        const ctx = tinted.getContext('2d');
        const half = (y) => ctx.drawImage(sheet, 0, -y);
        half(tinted.height);
        ctx.globalCompositeOperation = 'multiply';
        ctx.fillStyle = color;
        ctx.fillRect(0, 0, tinted.width, tinted.height);
        ctx.globalCompositeOperation = 'destination-in';
        half(tinted.height);
        ctx.globalCompositeOperation = 'source-over';
        // The upper half only, as the sheet is twice as high as the canvas
        half(0);
        const films = clips.map(({ layer, clip, times, count, directions }) => {
            const row = document.body.appendChild(document.createElement('figure'));
            row.appendChild(document.createElement('figcaption')).textContent = `${clip}, ${layer ?? 'nothing in the hands'}: ${Math.round(times.reduce((a, b) => a + b))} ms`;
            const views = Array.from({ length: 8 }, (_, i) => {
                const canvas = row.appendChild(document.createElement('canvas'));
                Object.assign(canvas, { width, height });
                canvas.style.width = `${width * zoom / devicePixelRatio}px`;
                return { ctx: canvas.getContext('2d'), direction: i * directions / 8 };
            });
            return { layer, clip, times, count, views };
        });
        const draw = (to, image, numbers, index) => {
            const [x, y, w, h, left, top] = numbers.slice(6 * index, 6 * index + 6);
            if (w) to.drawImage(image, x, y, w, h, feet.x + left, feet.y + top, w, h);
        };
        const tick = (now) => {
            for (const { layer, clip, times, count, views } of films) {
                let left = now % times.reduce((a, b) => a + b);
                let frame = 0;
                while (frame < count - 1 && left >= times[frame]) left -= times[frame++];
                for (const { ctx: to, direction } of views) {
                    const index = direction * count + frame;
                    to.clearRect(0, 0, width, height);
                    if (layer) draw(to, images[layer], frames[layer].behind[clip], index);
                    draw(to, tinted, frames[body].body[clip], index);
                    if (layer) draw(to, images[layer], frames[layer].front[clip], index);
                }
            }
            requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
    });
}

function writePreview(frames) {
    const sheets = Object.fromEntries(Object.keys(frames).map(layer => [
        layer, `data:image/png;base64,${fs.readFileSync(path.join(ROOT, `public/sprites/actors/${layer}.png`)).toString('base64')}`]));
    const data = { body: BODY, frames, sheets, rows: rows(), color: `hsl(0, ${Constants.PLAYER_COLOR_SATURATION_PCT}%, ${Constants.PLAYER_COLOR_LIGHTNESS_PCT}%)` };
    const style = 'body { background: #3b413a; color: #eee; font: 14px sans-serif } figure { margin: 0 0 1em; white-space: nowrap } figcaption { margin: .5em } canvas { image-rendering: pixelated }';
    const file = path.join(ROOT, '.preview/clips.html');
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, `<!DOCTYPE html><meta charset="utf-8"><title>Clips</title><style>${style}</style><body><script>(${show})(${JSON.stringify(data)})</script>`);
    return file;
}

module.exports = { rows, writePreview };
