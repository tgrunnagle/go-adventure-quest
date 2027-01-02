// Reads what the page draws of a hero: which frame of which layer

import { ACTOR_FRAMES } from '../public/ActorFrames.js';
import { CLIPS, frameCount } from '../public/Clips.js';
import { sprites } from '../public/Sprites.js';

export const LAYERS = Object.keys(ACTOR_FRAMES);

// Loads the sheets of a hero, as images that are not drawn, and keeps the one of its body without a colour
export function loadHeroSheets(t, sheets = ['quest', ...LAYERS]) {
    for (const sheet of sheets) sprites.images[sheet] = { sheet };
    t.mock.method(sprites, 'colouredSheet', layer => ({ sheet: layer }));
}

// The frame of a layer that is at a place in its sheet: { layer, part, clip, direction, frame }
export function actorFrameAt(layer, x, y) {
    for (const [part, clips] of Object.entries(ACTOR_FRAMES[layer] ?? {})) for (const [clip, numbers] of Object.entries(clips)) {
        for (let i = 0; i < numbers.length; i += 6) {
            if (!numbers[i + 2] || numbers[i] !== x || numbers[i + 1] !== y) continue;
            const count = frameCount(CLIPS[clip]);
            return { layer, part, clip, direction: Math.floor(i / 6 / count), frame: i / 6 % count };
        }
    }
    return null;
}
