import { Constants } from './Constants.js';
import { bossSlot } from './game_objects/ActorGameObject.js';

// The lines in which a text fits into a width, broken between its words. Each has at least one word
function linesOf(canvasCtx, text, maxWidth) {
    const lines = [];
    for (const word of text.split(' ')) {
        const longer = lines.length > 0 ? `${lines.at(-1)} ${word}` : word;
        if (lines.length > 0 && canvasCtx.measureText(longer).width <= maxWidth) lines[lines.length - 1] = longer;
        else lines.push(word);
    }
    return lines;
}

// What the main quest tells the player over the world: the goal of its hero, a new one for a moment, and the last words of
// a boss. All sizes are in pixels of the overlay
export class Story {
    constructor() {
        this.reset();
    }

    reset() {
        // The goal of the hero, or null before the first one
        this.goal = null;
        // The new goal that is shown large, as {text, startMs}, or null. startMs is null until it first shows
        this.news = null;
        // What a boss has just said, as {text, startMs}, or null
        this.words = null;
    }

    // Drops what was said in the zone that the player has left. Its goal is that of the whole world
    leaveZone() {
        this.words = null;
    }

    // Takes over the goal in the state of the hero, which is undefined in a training room. The first one is not new
    setGoal(goal) {
        if (!goal || goal === this.goal) return;
        if (this.goal !== null) this.news = { text: goal, startMs: null };
        this.goal = goal;
    }

    say(text) {
        this.words = { text, startMs: performance.now() };
    }

    // Draws the goal along the lower edge of an overlay of a size, and returns where it begins, which is the lower edge for
    // all else there. That is the edge itself without a goal
    renderGoal(canvasCtx, width, height) {
        if (!this.goal) return height;
        const [margin, padding] = [Constants.OVERLAY_MARGIN_PX, Constants.GOAL_PADDING_PX];
        canvasCtx.font = Constants.HUD_FONT;
        const lines = linesOf(canvasCtx, this.goal, width - 2 * margin - 2 * padding);
        const boxHeight = lines.length * Constants.HUD_LINE_HEIGHT_PX + 2 * padding;
        const top = height - margin - boxHeight;
        const boxWidth = Math.max(...lines.map(line => canvasCtx.measureText(line).width)) + 2 * padding;
        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(margin, top, boxWidth, boxHeight);
        canvasCtx.fillStyle = Constants.GOAL_COLOR;
        canvasCtx.textAlign = 'left';
        canvasCtx.textBaseline = 'top';
        lines.forEach((line, i) => canvasCtx.fillText(line, margin + padding, top + padding + i * Constants.HUD_LINE_HEIGHT_PX));
        return top;
    }

    // Draws the last words of a boss in the lower middle of an overlay that ends at bottom for them, where its health was,
    // and after them the new goal in the upper middle
    render(canvasCtx, timestamp, width, height, bottom) {
        if (this.words && timestamp - this.words.startMs >= Constants.LAST_WORDS_TIME_MS) this.words = null;
        if (this.words) {
            const slot = bossSlot(width, bottom);
            this.drawMiddle(canvasCtx, this.words.text, slot.left + slot.width / 2, slot.width, Constants.LAST_WORDS_COLOR,
                boxHeight => slot.bottom - boxHeight);
            return;
        }
        if (!this.news) return;
        this.news.startMs ??= timestamp;
        if (timestamp - this.news.startMs >= Constants.NEW_GOAL_TIME_MS) {
            this.news = null;
            return;
        }
        this.drawMiddle(canvasCtx, `New goal: ${this.news.text}`, width / 2, Math.min(Constants.NEW_GOAL_WIDTH_PX, width - 2 * Constants.OVERLAY_MARGIN_PX),
            Constants.GOAL_COLOR, () => height / 5);
    }

    // Draws a large text in a box around x that is as wide as it needs, up to maxWidth. topOf returns where the box begins
    // from its height
    drawMiddle(canvasCtx, text, x, maxWidth, color, topOf) {
        const padding = Constants.OVERLAY_MARGIN_PX;
        const lineHeight = Constants.STORY_LINE_HEIGHT_PX;
        canvasCtx.font = Constants.STORY_FONT;
        const lines = linesOf(canvasCtx, text, maxWidth - 2 * padding);
        const boxWidth = Math.max(...lines.map(line => canvasCtx.measureText(line).width)) + 2 * padding;
        const boxHeight = lines.length * lineHeight + 2 * padding;
        const top = topOf(boxHeight);
        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(x - boxWidth / 2, top, boxWidth, boxHeight);
        canvasCtx.fillStyle = color;
        canvasCtx.textAlign = 'center';
        canvasCtx.textBaseline = 'middle';
        lines.forEach((line, i) => canvasCtx.fillText(line, x, top + padding + (i + 0.5) * lineHeight));
    }
}
