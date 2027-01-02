// Which frame of a clip shows. A clip is the frames that show what an actor does, with a stretch for each part of that: the
// wind-up, the strike or the recovery of an attack, and the move or the crouch of a roll. Each stretch takes as long as its
// part, which the server says (state keys `endMs` and `partMs`) or for the own hero the prediction. Draws nothing

import { SWEEP_SHARE } from './Clips.js';

// The parts of an attack in the state `sw`: SwingWindup, in which a weapon is raised or drawn, SwingStrike, which only a charge
// has, and SwingRecovery on the server
export const WINDUP = 'windup';
export const STRIKE = 'strike';
export const RECOVERY = 'recovery';
// The parts of a roll in the state `act`, ActRoll, in which a hero moves, and ActRecover on the server
export const ROLL = 'roll';
export const RECOVER = 'recover';

// The length of a part for which neither the server nor the prediction has given one: about that of the server
const DEFAULT_PART_MS = { [WINDUP]: 400, [RECOVERY]: 500, [ROLL]: 400, [RECOVER]: 250 };

// A bow is fully drawn after so much of the wind-up
const DRAWN_SHARE = 0.8;
// How far an actor goes on the ground in one cycle of its walk, and how many frames that has for an enemy: one for each step
export const WALK_CYCLE_PX = 56;
const WALK_FRAMES = 2;
// How long each of these frames shows in the strike of a charge, which has no length: a loop that ends with the state
export const CHARGE_STEP_MS = 160;

const clampShare = (share) => Math.max(0, Math.min(1, share));

// How far a weapon is raised at a progress of the wind-up, from 0 at rest to 1. It goes up fast at first, so that a blow is
// announced early
export const raisedShare = (progress) => 1 - (1 - progress) ** 2;

// Where a blade is at a progress of the recovery: how much of its arc it has crossed, and then how much of the way back to
// its rest it has gone
export const sweepAt = (progress) => ({
    crossed: clampShare(progress / SWEEP_SHARE), returned: clampShare((progress - SWEEP_SHARE) / (1 - SWEEP_SHARE)),
});

export const isFullyDrawn = (progress) => progress >= DRAWN_SHARE;

// The frame of a number of frames that shows at a progress, each for as long as the others
export const frameAt = (progress, count) => Math.min(count - 1, Math.floor(progress * count));

// What one actor shows of its clips
export class Animation {
    // The part that runs, '' without one, and how far it is, from 0 to 1. What is no part of an attack or a roll, such as a
    // stagger, has no progress
    part = '';
    progress = 0;
    endMs = 0;
    partMs = 0;
    // The time of the page for which progress is, and that at which the part began to show
    atMs = 0;
    sinceMs = 0;
    // How far the actor has walked since it stood, less than 0 if that was backwards, and how far behind that it is, as 0 or
    // less, since something put it back. And where it was last
    wayPx = 0;
    lagPx = 0;
    place = null;

    // Notes at a time of the page what the actor does: a part, when it ends, and how long it takes, as the server says, or
    // 0 for what nobody has said. The same part with another end is a new one, unless that is less than slackMs away
    show(part, { endMs = 0, partMs = 0, slackMs = 0 }, nowMs) {
        const isSame = part === this.part && Math.abs(endMs - this.endMs) <= slackMs;
        [this.endMs, this.partMs] = [endMs, partMs];
        if (isSame) return;
        [this.part, this.progress, this.atMs, this.sinceMs] = [part, 0, nowMs, nowMs];
    }

    // Goes on to a time of the page. clockMs is the time then on the clock that endMs is of, or null if that is not known:
    // then the clip runs on by the time of the page. It never goes back within a part, and holds its last frame until
    // the next one
    run(clockMs, nowMs) {
        const isTimed = this.partMs > 0 && clockMs !== null;
        const lengthMs = this.partMs || DEFAULT_PART_MS[this.part] || Infinity;
        const next = isTimed ? 1 - (this.endMs - clockMs) / lengthMs : this.progress + (nowMs - this.atMs) / lengthMs;
        this.progress = clampShare(Math.max(this.progress, next));
        this.atMs = Math.max(this.atMs, nowMs);
    }

    // Notes where the actor is now, how fast it walks and where it looks, in radians
    walk(place, dx, dy, dir) {
        const last = this.place;
        this.place = place;
        const speed = Math.hypot(dx || 0, dy || 0);
        if (!speed) {
            [this.wayPx, this.lagPx] = [0, 0];
            return;
        }
        // Only along its way: what puts it right to the side is no step
        const alongPx = last ? ((place.x - last.x) * dx + (place.y - last.y) * dy) / speed : 0;
        // It did not walk as far as that since the last frame, but was put there
        if (Math.abs(alongPx) > WALK_CYCLE_PX) return;
        const aheadPx = this.lagPx + alongPx;
        this.lagPx = Math.min(0, aheadPx);
        // More than 90 degrees away from where it looks it walks backwards
        const isBackwards = Math.cos(dir) * dx + Math.sin(dir) * dy < -1e-6 * speed;
        this.wayPx += (isBackwards ? -1 : 1) * Math.max(0, aheadPx);
    }

    // The frame of the legs: in a charge by the time, and else by the way, which is the first one for an actor that stands
    get step() {
        if (this.part === STRIKE) return this.loopFrame(WALK_FRAMES, CHARGE_STEP_MS);
        return this.walkFrame(WALK_FRAMES);
    }

    // The frame of a walk of so many frames, by the way
    walkFrame(count) {
        const share = this.wayPx / WALK_CYCLE_PX;
        return frameAt(share - Math.floor(share), count);
    }

    // The frame of a loop of so many frames that goes by the time, since what shows began
    loopFrame(count, frameMs) {
        return Math.floor((this.atMs - this.sinceMs) / frameMs) % count;
    }
}
