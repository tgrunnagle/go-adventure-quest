// Shows what the inputs of this page's player do to its hero before the server has answered. The page numbers the
// inputs that move a hero. From each state of the hero that the server sends, whose `ack` says which of them it has
// applied, the page replays the others. The rules are those of backend/pkg/quest (rules.move(), Actor.startPressed(),
// Actor.updateGuard(), rules.roll()). Their numbers come from the server: those for moving as `moves`, and the times of the
// attacks as the key `times` of the hero

import { RECOVER, RECOVERY, ROLL, WINDUP } from './Animation.js';
import { Constants } from './Constants.js';
import { hasManaFor, manaCostOf, parsePoints, parseTimes } from './Progression.js';

// The server moves a hero once in a tick, by the whole time since the tick before (DefaultTickInterval)
const TICK_MS = 20;
// How long it takes until a wrong prediction does not show any more, and how far off is too far for that
const CORRECTION_MS = 150;
const MAX_CORRECTION_PX = 60;
// How long the hero goes on without a word from the server
const MAX_AHEAD_MS = 1000;
// How many of the last presses that the server has are kept: one of them may still wait, or be the roll of now
const PRESSES_KEPT = 10;

// The other values of the state key `act`
const GUARD = 'guard';
const STAGGER = 'stagger';

// What of a state the prediction starts from
const BASE_KEYS = ['x', 'y', 'dx', 'dy', 'sw', 'atk', 'act', 'st', 'mp', 'dead', 'wpn', 'attrs', 'skills', 'times', 'cd', 'ack', 'ackMs', 'endMs', 'partMs', 'wait'];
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
        Object.assign(this, { dx: 0, dy: 0, doing: '', skill: '', untilMs: 0, partMs: 0, rollLeftMs: 0, rollDirection: 0, pressed: null, startedBy: null }, fields);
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
                // In an attack whose times the server has not said, until it says that it is over
                this.untilMs += this.attack?.recoveryMs ?? Infinity;
                this.partMs = this.attack?.recoveryMs ?? 0;
            } else if (this.doing === ROLL) {
                this.doing = RECOVER;
                this.partMs = this.moves.roll.recoveryMs;
                this.untilMs += this.partMs;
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
        if (!canPay || (press.type === 'skill' && !this.canUse(press))) return;
        this.mana -= manaCost ?? 0;
        this.pressed = null;
        const attack = this.timesOf(press);
        if (press.type === 'attack' && !attack) return; // The server has not said how long a strike takes
        this.startedBy = press;
        if (press.type === 'roll') {
            this.doing = ROLL;
            this.partMs = this.moves.roll.movingMs;
            this.untilMs = this.nowMs + this.partMs;
            [this.rollLeftMs, this.rollDirection] = [this.moves.roll.movingMs, press.direction];
            return;
        }
        this.skill = press.type === 'skill' ? press.skill : '';
        this.attack = attack;
        this.doing = WINDUP;
        this.partMs = attack.windupMs;
        this.untilMs = this.nowMs + this.partMs;
        if (this.skill) this.cooldowns.set(this.skill, this.nowMs + (attack.cooldownMs ?? Infinity));
    }

    // The times of a strike, or of a skill, that would begin now, or undefined if the hero has none with its weapon
    timesOf({ type, skill }) {
        const weapon = this.weaponAt(this.nowMs);
        return this.times.get(type === 'skill' ? `${weapon}+${skill}` : weapon);
    }

    // Whether the hero can begin a skill that it has learned: with the right weapon, and when its cooldown is over
    canUse(press) {
        return Boolean(this.timesOf(press)) && this.nowMs >= (this.cooldowns.get(press.skill) ?? 0);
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
    // slide(x, y, radius, moveX, moveY) returns where a circle ends among the walls, as [x, y] (Solids in Movement.js)
    constructor(slide) {
        this.slide = slide;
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

    // Notes that the player has asked for the weapon of a kind, or with null for something that takes the place of that on
    // the server
    wantWeapon(kind, atMs) {
        this.wanted = [...this.wanted.filter(wanted => atMs - wanted.atMs < Constants.WEAPON_WANTED_MS), { kind, atMs }];
    }

    // The weapon with which an attack begins at a time: the one in hand, or the one that the player has asked for last, until
    // a state shows that. The server does not say that it has refused one, so that counts only so long
    weaponAt(atMs) {
        const last = this.wanted.findLast(wanted => wanted.atMs <= atMs);
        return last?.kind && atMs - last.atMs < Constants.WEAPON_WANTED_MS ? last.kind : this.state.wpn;
    }

    forgetInputs() {
        // The inputs that the server is not known to have, oldest first
        this.pending = [];
        // What the inputs that it has come to: the held keys, the button of the guard, and the last presses
        this.held = [];
        this.isGuardHeld = false;
        this.presses = [];
        // The newest input that it has, the end and the direction of the last roll, and the end of the wind-up of the last
        // attack, with its times
        this.newest = null;
        this.roll = null;
        this.attack = null;
        // The weapons that the player has asked for and no state has shown, oldest first, as { kind, atMs }
        this.wanted = [];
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
        if (before && state.wpn !== before.wpn) {
            this.wanted = this.wanted.slice(this.wanted.findLastIndex(({ kind }) => kind === state.wpn) + 1);
        }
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
        const times = parseTimes(state.times);
        const skill = state.atk ?? '';
        // Its times are those that it began with, also if they change meanwhile. If the first state of it came without them,
        // the hero of this page may have begun it too
        if (state.sw === WINDUP && this.attack?.endMs !== endMs) {
            const own = this.hero?.swing && this.hero.skill === skill ? this.hero.attack : undefined;
            this.attack = { endMs, times: times.get(skill ? `${state.wpn}+${skill}` : state.wpn) ?? own };
        }
        return new PredictedHero({
            nowMs: fromMs, simOffsetMs, x: state.x, y: state.y, dx: state.dx, dy: state.dy, radius: state.rad,
            held: this.held, isGuardHeld: this.isGuardHeld, isGuardUp: act === GUARD, isDead: Boolean(dead), hasStamina: st > 0,
            mana: state.mp ?? 0, attrs: state.attrs,
            times, weaponAt: (atMs) => this.weaponAt(atMs), attack: this.attack?.times, skill, ranks: parsePoints(state.skills),
            cooldowns: new Map([...parsePoints(state.cd)].map(([skill, ms]) => [skill, ms + simOffsetMs])), doing, untilMs: endMs + simOffsetMs, partMs: state.partMs ?? 0,
            rollLeftMs, rollDirection: this.roll?.direction, pressed: surePress, surePress,
        }, this.moves, this.slide);
    }

    // Where the hero is drawn at a time of the page and what it does, as { x, y, dx, dy, sw, atk, act, endMs, partMs, startedBy }:
    // endMs is when the part that it is in ends, in the time of the page, and partMs how long that takes in all, or 0 both.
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
        const isTimed = Boolean(hero.doing) && hero.partMs > 0;
        return {
            x, y, dx: hero.dx, dy: hero.dy, sw: hero.swing, atk: hero.usedSkill, act: hero.act,
            endMs: isTimed ? hero.untilMs : 0, partMs: isTimed ? hero.partMs : 0, startedBy: hero.doing ? hero.startedBy : null,
        };
    }
}
