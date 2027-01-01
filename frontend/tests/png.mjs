// Reads the pictures of the game, which scripts/pixel-art.js writes: 8 bit RGBA, each row without a filter

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { inflateSync } from 'node:zlib';

// Returns {width, height, at}, where at(x, y) is [r, g, b, a]. The file is in public/sprites/
export function readSprites(file) {
    const png = readFileSync(new URL(`../public/sprites/${file}`, import.meta.url));
    const [width, height] = [png.readUInt32BE(16), png.readUInt32BE(20)];
    assert.deepEqual([...png.subarray(24, 26)], [8, 6], `${file} is 8 bit RGBA`);
    const parts = [];
    for (let at = 8; at < png.length;) {
        const size = png.readUInt32BE(at);
        if (png.toString('latin1', at + 4, at + 8) === 'IDAT') parts.push(png.subarray(at + 8, at + 8 + size));
        at += size + 12;
    }
    const data = inflateSync(Buffer.concat(parts));
    const rowSize = 1 + 4 * width;
    for (let y = 0; y < height; y++) assert.equal(data[y * rowSize], 0, `${file}: row ${y} has a filter`);
    return { width, height, at: (x, y) => [...data.subarray(y * rowSize + 1 + 4 * x, y * rowSize + 5 + 4 * x)] };
}

// How bright a colour looks, from 0 to 255
export const brightness = ([r, g, b]) => 0.299 * r + 0.587 * g + 0.114 * b;

// [r, g, b] of '#rrggbb' or 'hsl(h, s%, l%)'
export function rgbOf(color) {
    const hex = color.match(/^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i);
    if (hex) return hex.slice(1).map(part => parseInt(part, 16));
    const [h, s, l] = color.match(/^hsl\((\d+), (\d+)%, (\d+)%\)$/).slice(1).map(Number);
    const reach = s / 100 * Math.min(l / 100, 1 - l / 100);
    return [0, 8, 4].map((n) => {
        const k = (n + h / 30) % 12;
        return 255 * (l / 100 - reach * Math.max(-1, Math.min(k - 3, 9 - k, 1)));
    });
}
