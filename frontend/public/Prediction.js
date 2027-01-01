// Shows what the inputs of this page's player do to its hero before the server has answered. The page numbers the
// inputs that move a hero. From each state of the hero that the server sends, whose `ack` says which of them it has
// applied, the page replays the others. The rules are those of backend/pkg/quest (rules.move(), Actor.startPressed(),
// Actor.updateGuard(), rules.roll()), and their numbers come from the server as `moves`

import { hasManaFor, manaCostOf, parsePoints } from './Progression.js';

// The server moves a hero once in a tick, by the whole time since the tick before (DefaultTickInterval)
const TICK_MS = 20;
// How long it takes until a wrong prediction does not show any more, and how far off is too far for that
const CORRECTION_MS = 150;
const MAX_CORRECTION_PX = 60;
// How long the hero goes on without a word from the server
const MAX_AHEAD_MS = 1000;
// How many of the last presses that the server has are kept: one of them may still wait, or be the roll of now
const PRESSES_KEPT = 10;

// The parts of an attack (state key `sw`), and the values of `act`
const WINDUP = 'windup';
const RECOVERY = 'recovery';
const ROLL = 'roll';
const RECOVER = 'recover';
const GUARD = 'guard';
const STAGGER = 'stagger';

// What of a state the prediction starts from
const BASE_KEYS = ['x', 'y', 'dx', 'dy', 'sw', 'atk', 'act', 'st', 'mp', 'dead', 'wpn', 'attrs', 'skills', 'cd', 'ack', 'ackMs', 'endMs', 'wait'];
// The types of the inputs that wait as presses until they can begin
const PRESSES = ['attack', 'skill', 'roll'];

// The held keys, in the order they were pressed, after a key is pressed or let go
const withKey = (held, { key, isDown }) => {
    if (isDown && held.includes(key)) return held;
    return isDown ? [...held, key] : held.filter(other => other !== key);
};

// The direction of the held keys, as a vector of length 1 or 0. Of two opposite keys the one pressed last counts
const steer = (held) => {
    let [x, y] = [0, 0];
    for (const key of held) {
        if (key === 'A' || key === 'D') x = key === 'A' ? -1 : 1;
        if (key === 'W' || key === 'S') y = key === 'W' ? -1 : 1;
    }
    const length = Math.hypot(x, y) || 1;
    return [x / length, y / length];
};

// A hero that moves on in the time of the page, by the rules of the server
class PredictedHero {
    constructor(fields, moves, slide) {
        Object.assign(this, { dx: 0, dy: 0, doing: '', skill: '', untilMs: 0, rollLeftMs: 0, rollDirection: 0, pressed: null, startedBy: null }, fields);
        this.moves = moves;
        this.slide = slide;
    }

    // Takes an input of the player, now
    take(input) {
        if (input.type === 'key') this.held = withKey(this.held, input);
        if (input.type === 'guard' && !(input.isDown && this.isDead)) this.isGuardHeld = input.isDown;
        // The press of a skill that the hero has not learned does not count
        const isPress = PRESSES.includes(input.type) && (input.type !== 'skill' || this.ranks.get(input.skill) > 0);
        if (isPress && !this.isDead) this.pressed = input;
        this.settle();
    }

    // Ends what is over, and begins what can begin now
    settle() {
        while (this.doing && this.nowMs >= this.untilMs) {
            if (this.doing === WINDUP) {
                this.doing = RECOVERY;
                // In an attack that this page does not know, until the server says that it is over
                this.untilMs += this.attack?.recoveryMs ?? Infinity;
            } else if (this.doing === ROLL) {
                this.doing = RECOVER;
                this.untilMs += this.moves.roll.recoveryMs;
            } else {
                this.doing = '';
            }
        }
        this.startPressed();
        this.isGuardUp = this.isGuardHeld && !this.doing && !this.isDead && (this.isGuardUp || this.hasStamina);
    }

    startPressed() {
        const press = this.pressed;
        if (!press || this.doing || this.isDead) return;
        // The server says itself which of the presses that it has will still count
        if (press !== this.surePress && this.nowMs - this.countsFromMs(press) > this.moves.pressMs) {
            this.pressed = null;
            return;
        }
        // A spell costs mana in place of stamina. What comes back until the next state does not count, so the server may
        // begin one that the page does not
        const manaCost = press.type === 'skill' ? manaCostOf(this.attrs, press.skill) : null;
        const canPay = manaCost === null ? this.hasStamina : hasManaFor(this.mana, manaCost);
        if (!canPay || (press.type === 'skill' && !this.canUse(press.skill))) return;
        this.mana -= manaCost ?? 0;
        this.pressed = null;
        if (press.type === 'attack' && !this.strike) return; // With a weapon that this page does not know
        this.startedBy = press;
        if (press.type === 'roll') {
            this.doing = ROLL;
            this.untilMs = this.nowMs + this.moves.roll.movingMs;
            [this.rollLeftMs, this.rollDirection] = [this.moves.roll.movingMs, press.direction];
            return;
        }
        this.skill = press.type === 'skill' ? press.skill : '';
        this.attack = this.skill ? this.moves.skills[this.skill] : this.strike;
        this.doing = WINDUP;
        this.untilMs = this.nowMs + this.attack.windupMs;
        // How long it is depends on the attributes, so the server has to say when it is over
        if (this.skill) this.cooldowns.set(this.skill, Infinity);
    }

    // Whether the hero can begin a skill that it has learned: with the right weapon, and when its cooldown is over
    canUse(skill) {
        return Boolean(this.moves.skills?.[skill]) && this.canWield(skill) && this.nowMs >= (this.cooldowns.get(skill) ?? 0);
    }

    // Since when the server counts a press: what the page showed then is older than what it predicts
    countsFromMs({ atMs, seenMs }) {
        if (seenMs == null || this.simOffsetMs == null) return atMs;
        return Math.max(atMs - this.moves.maxDelayMs, Math.min(atMs, seenMs + this.simOffsetMs));
    }

    advance(toMs) {
        while (this.nowMs < toMs) {
            let endMs = Math.min(toMs, this.nowMs + TICK_MS);
            if (this.doing) endMs = Math.min(endMs, this.untilMs);
            // A skill begins exactly at the end of its cooldown
            const coolMs = this.pressed?.type === 'skill' ? this.cooldowns.get(this.pressed.skill) : null;
            if (coolMs > this.nowMs) endMs = Math.min(endMs, coolMs);
            if (this.rollLeftMs > 0) endMs = Math.min(endMs, this.nowMs + this.rollLeftMs);
            this.move(endMs - this.nowMs);
            this.nowMs = endMs;
            this.settle();
        }
    }

    move(ms) {
        if (this.rollLeftMs > 0) {
            const { speedPxPerSec } = this.moves.roll;
            [this.dx, this.dy] = [Math.cos(this.rollDirection) * speedPxPerSec, Math.sin(this.rollDirection) * speedPxPerSec];
            this.rollLeftMs = Math.max(0, this.rollLeftMs - ms);
            if (this.rollLeftMs < 1e-6) this.rollLeftMs = 0;
        } else {
            const speed = this.isGuardUp ? this.moves.guardSpeedPxPerSec : this.moves.speedPxPerSec;
            [this.dx, this.dy] = this.doing || this.isDead ? [0, 0] : steer(this.held).map(way => way * speed);
        }
        if (!this.dx && !this.dy) return;
        const [x, y] = this.slide(this.x, this.y, this.radius, this.dx * ms / 1000, this.dy * ms / 1000);
        // Into a wall it does not walk
        if (Math.abs(x - this.x) < 1e-6) this.dx = 0;
        if (Math.abs(y - this.y) < 1e-6) this.dy = 0;
        [this.x, this.y] = [x, y];
    }

    // What clients get of what it does, as `sw`, `atk` and `act`
    get swing() {
        return this.doing === WINDUP || this.doing === RECOVERY ? this.doing : '';
    }

    get usedSkill() {
        return this.swing ? this.skill : '';
    }

    get act() {
        return this.swing ? '' : this.doing || (this.isGuardUp ? GUARD : '');
    }
}

export class Prediction {
    // slide(x, y, radius, moveX, moveY) returns where a circle ends among the walls, as [x, y] (Solids in Movement.js),
    // attackSetOf(weapon) the name of the attack set of a weapon, by its ID, and worksWith(skill, attackSet) whether an
    // active skill works with the weapons of one
    constructor(slide, attackSetOf, worksWith = () => false) {
        this.slide = slide;
        this.attackSetOf = attackSetOf;
        this.worksWith = worksWith;
        this.moves = null;
        this.start(null);
    }

    // Begins anew after a rejoin, with the `moves` of the server: the next input has the number 1. In another zone the
    // numbers go on after lastNumber, as inputs that were on their way arrive there too. Until the next state the hero
    // stays where it is. Without moves, as in a training room, nothing is predicted
    start(moves, lastNumber = 0) {
        this.stop();
        this.moves = moves ?? null;
        if (!this.moves) this.hero = null;
        this.lastNumber = lastNumber;
        this.state = null;
        // Whether the first state of the hero is still to come
        this.isStarting = true;
    }

    // Without a connection the hero stands where the newest state says
    stop() {
        if (this.hero) {
            Object.assign(this.hero, {
                x: this.state?.x ?? this.hero.x, y: this.state?.y ?? this.hero.y, dx: 0, dy: 0, isStopped: true,
            });
        }
        this.corrections = [];
        this.forgetInputs();
    }

    // There is no hero of this player in the room now
    leave() {
        this.stop();
        [this.hero, this.state, this.isStarting] = [null, null, false];
    }

    forgetInputs() {
        // The inputs that the server is not known to have, oldest first
        this.pending = [];
        // What the inputs that it has come to: the held keys, the button of the guard, and the last presses
        this.held = [];
        this.isGuardHeld = false;
        this.presses = [];
        // The newest input that it has, and the end and the direction of the last roll
        this.newest = null;
        this.roll = null;
    }

    // The number of the next input, or null if it needs none
    nextNumber() {
        const isNumbered = this.moves && (this.state ? this.hero && !this.hero.isStopped : this.isStarting);
        return isNumbered ? this.lastNumber + 1 : null;
    }

    // Notes an input that was sent: { n, atMs, seenMs, type }, where type is 'key' (with key and isDown), 'guard' (with
    // isDown), 'attack', 'skill' (with skill, its ID), 'roll' (with direction) or null for one that does nothing
    note(input) {
        this.lastNumber = input.n;
        const isLost = this.hero && input.atMs > this.endMs();
        this.pending.push(input);
        if (!this.hero || this.hero.isStopped) return;
        // It has stood since then, or its state is long overdue
        if (isLost) this.hero.nowMs = input.atMs;
        this.hero.advance(input.atMs);
        this.hero.take(input);
    }

    // How far the hero goes on: without an answer to an input, and without news of a hero that walks, only so long
    endMs() {
        return Math.max(this.cameAtMs, this.pending[0]?.atMs ?? -Infinity) + MAX_AHEAD_MS;
    }

    // Applies a state of the hero, newer than those before, that was read at simMs
    setState(state, simMs, nowMs) {
        const before = this.state;
        if (!this.moves) return;
        // To where the page would show it now, which the new state may correct
        const drawnMs = Math.max(nowMs, this.hero?.nowMs ?? nowMs);
        if (this.hero && !this.hero.isStopped) this.hero.advance(Math.min(drawnMs, this.endMs()));
        this.isStarting = false;
        this.state = state;
        this.cameAtMs = nowMs;
        // Numbers that this page has not given come from another page of the same player
        if (state.ack == null || simMs == null || state.ack > this.lastNumber) {
            this.hero = null;
            this.corrections = [];
            return;
        }
        // At a reset the server lets go of all inputs. That shows as `ack` going back. While `ack` is 0 no input has
        // moved the hero, so a hero that moves was reset too, unless it still is in a roll from before a rejoin. What
        // was sent less than a round trip ago comes after the reset, and stays pending
        const isMoved = before !== null && (state.x !== before.x || state.y !== before.y);
        const isReset = before !== null
            && (state.ack < before.ack || (isMoved && state.ack === 0 && before.act !== ROLL));
        if (isReset) {
            const onTheWay = this.pending.filter(({ atMs }) => atMs > nowMs - (this.roundTripMs ?? 0));
            this.forgetInputs();
            this.pending = onTheWay;
        }
        this.acknowledge(state.ack, nowMs);
        const isSame = before && BASE_KEYS.every(key => state[key] === before[key]);
        // Such a state can have been read between two ticks, so the time of the first one is better
        if (isSame && this.hero) return;

        // A blow that breaks the guard lets go of its button. A press after that, in the stagger, counts at its end
        if (state.act === STAGGER && !(before?.act === STAGGER && before.endMs === state.endMs)) this.isGuardHeld = false;
        const [old, hero] = [this.hero, this.heroOf(state, simMs, nowMs)];
        for (const input of this.pending) {
            hero.advance(input.atMs);
            hero.take(input);
        }
        hero.advance(drawnMs);
        this.hero = hero;
        if (!old) return;
        const [offX, offY] = [old.x - hero.x, old.y - hero.y];
        const isTooFar = Math.hypot(offX, offY) > MAX_CORRECTION_PX;
        if (isTooFar || isReset || (before?.dead && !state.dead)) this.corrections = [];
        else if (offX || offY) this.corrections.push({ offX, offY, fromMs: drawnMs });
    }

    // Notes that the server has the inputs up to a number
    acknowledge(ack, nowMs) {
        while (this.pending[0]?.n <= ack) {
            const input = this.pending.shift();
            if (input.type === 'key') this.held = withKey(this.held, input);
            if (input.type === 'guard') this.isGuardHeld = input.isDown;
            if (PRESSES.includes(input.type)) this.presses = [...this.presses, input].slice(-PRESSES_KEPT);
            this.newest = input;
            this.roundTripMs = nowMs - input.atMs;
        }
    }

    // The hero as a state shows it, in the time of the page
    heroOf(state, simMs, nowMs) {
        const { ack, ackMs, endMs, wait, act, st, dead } = state;
        // A tick moves the hero for the time before it, so an input counts from a tick before the one that applied it.
        // The input tells which time of the page that was. Before the first one the state is as new as can be
        const isKnown = ack > 0 && this.newest?.n === ack;
        const fromMs = isKnown ? this.newest.atMs + simMs - ackMs + TICK_MS : Math.min(nowMs, this.pending[0]?.atMs ?? nowMs);
        const simOffsetMs = fromMs - TICK_MS - simMs;
        const doing = state.sw || (act === GUARD ? '' : act ?? '');
        // The button of the guard is not held in a state in which the guard could be up but is not
        if (!doing && st > 0) this.isGuardHeld = act === GUARD;
        const surePress = wait ? this.presses.find(({ n }) => n === wait) ?? null : null;

        let rollLeftMs = 0;
        if (act === ROLL) {
            const { movingMs } = this.moves.roll;
            const ticks = Math.floor((simMs - (endMs - movingMs)) / TICK_MS) + 1;
            rollLeftMs = Math.max(0, movingMs - ticks * TICK_MS);
            if (this.roll?.endMs !== endMs) {
                const press = this.presses.findLast(({ type, n }) => type === 'roll' && n !== wait);
                this.roll = { endMs, direction: press?.direction ?? Math.atan2(state.dy, state.dx) };
            }
        }
        const attackSet = this.attackSetOf(state.wpn);
        const strike = this.moves.attackSets[attackSet];
        return new PredictedHero({
            nowMs: fromMs, simOffsetMs, x: state.x, y: state.y, dx: state.dx, dy: state.dy, radius: state.rad,
            held: this.held, isGuardHeld: this.isGuardHeld, isGuardUp: act === GUARD, isDead: Boolean(dead), hasStamina: st > 0,
            mana: state.mp ?? 0, attrs: state.attrs,
            strike, attack: state.atk ? this.moves.skills?.[state.atk] : strike, skill: state.atk ?? '',
            canWield: (skill) => this.worksWith(skill, attackSet), ranks: parsePoints(state.skills),
            cooldowns: new Map([...parsePoints(state.cd)].map(([skill, ms]) => [skill, ms + simOffsetMs])), doing, untilMs: endMs + simOffsetMs,
            rollLeftMs, rollDirection: this.roll?.direction, pressed: surePress, surePress,
        }, this.moves, this.slide);
    }

    // Where the hero is drawn at a time of the page and what it does, as { x, y, dx, dy, sw, atk, act, startedBy }:
    // startedBy is the input of an attack, a skill or a roll that the server has not shown yet, or null. null if nothing is predicted
    at(nowMs) {
        const { hero } = this;
        if (!hero) return null;
        if (!hero.isStopped) hero.advance(Math.min(nowMs, this.endMs()));
        this.corrections = this.corrections.filter(({ fromMs }) => nowMs - fromMs < CORRECTION_MS);
        let { x, y } = hero;
        for (const { offX, offY, fromMs } of this.corrections) {
            const left = 1 - Math.max(0, nowMs - fromMs) / CORRECTION_MS;
            x += offX * left;
            y += offY * left;
        }
        return { x, y, dx: hero.dx, dy: hero.dy, sw: hero.swing, atk: hero.usedSkill, act: hero.act, startedBy: hero.doing ? hero.startedBy : null };
    }
}
