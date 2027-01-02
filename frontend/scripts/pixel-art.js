// What the scripts that draw the game's pixel art share
const fs = require('fs');
const zlib = require('zlib');

// Random numbers that are the same on every run, so that the pictures are too
function createRandom(seed) {
    const random = () => {
        seed = (seed * 1103515245 + 12345) % 2147483648;
        return seed / 2147483648;
    };
    const randomInt = (min, max) => min + Math.floor(random() * (max - min + 1));
    const pick = (list) => list[randomInt(0, list.length - 1)];
    return { random, randomInt, pick };
}

const rgb = (hex) => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));

class Picture {
    constructor(width, height) {
        this.width = width;
        this.height = height;
        this.data = Buffer.alloc(width * height * 4);
    }

    set(x, y, color) {
        if (x < 0 || y < 0 || x >= this.width || y >= this.height) return;
        this.data.set([...rgb(color), 255], (y * this.width + x) * 4);
    }

    rect(x, y, w, h, color) {
        for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) this.set(i, j, color);
    }

    // [r, g, b, a] of a pixel
    at(x, y) {
        return [...this.data.subarray((y * this.width + x) * 4, (y * this.width + x + 1) * 4)];
    }

    isSet(x, y) {
        return x >= 0 && y >= 0 && x < this.width && y < this.height && this.data[(y * this.width + x) * 4 + 3] > 0;
    }

    // Puts a line of one pixel around everything drawn so far, inside of the picture
    outline(color) {
        const edge = [];
        for (let y = 0; y < this.height; y++) for (let x = 0; x < this.width; x++) {
            if (!this.isSet(x, y) && [[1, 0], [-1, 0], [0, 1], [0, -1]].some(([dx, dy]) => this.isSet(x + dx, y + dy))) edge.push([x, y]);
        }
        edge.forEach(([x, y]) => this.set(x, y, color));
        return this;
    }

    // Copies another picture to (x, y), without its clear pixels
    paste(picture, x, y) {
        for (let j = 0; j < picture.height; j++) for (let i = 0; i < picture.width; i++) {
            if (!picture.isSet(i, j)) continue;
            const from = (j * picture.width + i) * 4;
            this.data.set(picture.data.subarray(from, from + 4), ((y + j) * this.width + x + i) * 4);
        }
    }

    // This picture and another one of the same size under it, as a new one
    over(picture) {
        const both = new Picture(this.width, this.height);
        both.paste(picture, 0, 0);
        both.paste(this, 0, 0);
        return both;
    }

    // A rectangle of it, as a picture of its own
    part({ x, y, w, h }) {
        const part = new Picture(w, h);
        for (let j = 0; j < h; j++) this.data.copy(part.data, j * w * 4, ((y + j) * this.width + x) * 4, ((y + j) * this.width + x + w) * 4);
        return part;
    }

    // A copy with only the pixels that are wanted, by their numbers from the top left corner on, row by row
    only(isWanted) {
        const copy = new Picture(this.width, this.height);
        for (let at = 0; at < this.width * this.height; at++) {
            if (this.data[at * 4 + 3] && isWanted(at)) this.data.copy(copy.data, at * 4, at * 4, at * 4 + 4);
        }
        return copy;
    }

    save(file) {
        const chunk = (type, body) => {
            const typed = Buffer.concat([Buffer.from(type), body]);
            const out = Buffer.alloc(typed.length + 8);
            out.writeUInt32BE(body.length, 0);
            typed.copy(out, 4);
            out.writeUInt32BE(zlib.crc32(typed), typed.length + 4);
            return out;
        };
        const header = Buffer.alloc(13);
        header.writeUInt32BE(this.width, 0);
        header.writeUInt32BE(this.height, 4);
        header.set([8, 6, 0, 0, 0], 8); // 8 bits per channel, RGBA
        const stride = this.width * 4;
        const rows = [];
        for (let y = 0; y < this.height; y++) {
            rows.push(Buffer.from([0]), this.data.subarray(y * stride, (y + 1) * stride));
        }
        fs.writeFileSync(file, Buffer.concat([
            Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
            chunk('IHDR', header),
            chunk('IDAT', zlib.deflateSync(Buffer.concat(rows), { level: 9 })),
            chunk('IEND', Buffer.alloc(0)),
        ]));
    }
}

const BAYER = [[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]];

module.exports = { BAYER, Picture, createRandom };
