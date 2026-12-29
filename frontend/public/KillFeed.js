import { Constants } from './Constants.js';
import { shortenName } from './PlayerName.js';

const UNKNOWN_PLAYER = { name: '?', color: Constants.KILL_FEED_TEXT_COLOR };
const KILLED = { name: ' \u2192 ', color: Constants.KILL_FEED_TEXT_COLOR };
const AND = { name: ' + ', color: Constants.KILL_FEED_TEXT_COLOR };

// The last few kills, newest first. A line keeps the names and colours from the
// time of the kill, so a player who leaves later stays named.
export class KillFeed {
    constructor() {
        this.reset();
    }

    reset() {
        this.lines = [];
    }

    // Adds a line. killers is a list of all who killed together, empty if unknown. Each of them and victim
    // is {name, color}, victim null if unknown.
    add(killers, victim) {
        const shown = (player) => player?.name ? { name: shortenName(player.name), color: player.color } : UNKNOWN_PLAYER;
        const shownKillers = killers.flatMap((player, i) => i > 0 ? [AND, shown(player)] : [shown(player)]);
        const parts = [...(shownKillers.length > 0 ? shownKillers : [UNKNOWN_PLAYER]), KILLED, shown(victim)];
        this.lines.unshift({ startMs: performance.now(), parts });
        this.lines.length = Math.min(this.lines.length, Constants.KILL_FEED_MAX_LINES);
    }

    // Draws the lines down from top, each ending at right
    render(canvasCtx, timestamp, right, top) {
        this.lines = this.lines.filter(({ startMs }) => timestamp - startMs < Constants.KILL_FEED_TIME_MS);

        const padding = Constants.KILL_FEED_PADDING_PX;
        const height = Constants.KILL_FEED_LINE_HEIGHT_PX;
        canvasCtx.font = Constants.KILL_FEED_FONT;
        canvasCtx.textAlign = 'left';
        canvasCtx.textBaseline = 'middle';
        this.lines.forEach(({ parts }, index) => {
            const widths = parts.map(({ name }) => canvasCtx.measureText(name).width);
            const width = widths.reduce((sum, partWidth) => sum + partWidth, 0) + 2 * padding;
            const y = top + index * (height + Constants.KILL_FEED_LINE_GAP_PX);
            canvasCtx.fillStyle = Constants.KILL_FEED_BG_COLOR;
            canvasCtx.fillRect(right - width, y, width, height);

            let x = right - width + padding;
            parts.forEach(({ name, color }, i) => {
                canvasCtx.fillStyle = color;
                canvasCtx.fillText(name, x, y + height / 2);
                x += widths[i];
            });
        });
    }
}
