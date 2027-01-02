import { wrapAngle } from '../Aim.js';
import { ACTOR_FRAMES } from '../ActorFrames.js';
import { Animation, RECOVER, RECOVERY, ROLL, STRIKE, WINDUP } from '../Animation.js';
import { CLIPS, directionOf, frameCount, frameOfPart } from '../Clips.js';
import { groundOval, project, projectAngle, projectedLength } from '../Camera.js';
import { Constants } from '../Constants.js';
import { drawNova } from '../NovaEffects.js';
import { playerColor } from '../PlayerColor.js';
import { Cooldowns, levelShare, novaReachOf, skillSlots, sweepOfSkill, tauntRadiusOf } from '../Progression.js';
import { equippedBy } from '../Equipment.js';
import { FRAMES, sprites } from '../Sprites.js';
import { bowPose, MAUL_RAISED_RAD, REST_RAD, SKILL_LOOKS, sweepPose, weaponAngle, weaponOf } from '../Weapons.js';
import { drawAtScale, drawOutlinedText, GameObjectWithPosition } from './GameObject.js';

// The other values of the state `act`: an actor whose guard is up, and one that can do nothing
const GUARD = 'guard';
const STAGGER = 'stagger';
// The state `atk` of an enemy with several attacks in its charge, MechanicCharge on the server
const CHARGE = 'charge';

// The place of a boss on an overlay of a width, which ends at bottom: in the middle, but beside what is shown of the own
// hero at the left and as far from the right edge, and above its active skills. Returns {left, width, bottom}
export function bossSlot(overlayWidth, bottom) {
    const margin = Constants.OVERLAY_MARGIN_PX;
    const beside = Constants.HUD_BAR_WIDTH_PX + 4 * margin;
    const width = Math.max(Constants.HUD_BOSS_MIN_WIDTH_PX, Math.min(Constants.HUD_BOSS_WIDTH_PX, overlayWidth - 2 * beside));
    return {
        left: Math.max((overlayWidth - width) / 2, Math.min(beside, overlayWidth - width - margin)), width,
        bottom: bottom - margin - Constants.HUD_SKILL_HEIGHT_PX - Constants.HUD_BAR_GAP_PX,
    };
}

// What shows of an enemy for each of the 8 directions, 45 degrees apart on the ground, from the east on clockwise: its
// pose in ACTOR_POSES, and whether that is mirrored. East is down to the right on the screen
export const FACINGS = [
    { pose: 'DownSide', flip: false }, { pose: 'Down', flip: false }, { pose: 'DownSide', flip: true }, { pose: 'Side', flip: true },
    { pose: 'UpSide', flip: true }, { pose: 'Up', flip: false }, { pose: 'UpSide', flip: false }, { pose: 'Side', flip: false },
];
const FACING_RAD = 2 * Math.PI / FACINGS.length;
// How far past the middle between two directions an actor turns before it shows the next one. Without it the picture
// would flicker while the aim is there
const FACING_HOLD_RAD = Math.PI / 36;

// The index in FACINGS for a direction on the ground, given the one that showed before, or null
export function facingOf(dir, before = null) {
    if (before !== null && Math.abs(wrapAngle(dir - before * FACING_RAD)) <= FACING_RAD / 2 + FACING_HOLD_RAD) return before;
    const count = FACINGS.length;
    return ((Math.round(dir / FACING_RAD) % count) + count) % count;
}

// Someone with health, who stands upright at its place, walks and strikes. A subclass has its sprite, healthColor, color,
// attackSound, weaponPose(), unless it has a drawSprites() of its own, and as sweep the reach and the arc of its blow, or
// undefined if its weapon does not sweep
class ActorGameObject extends GameObjectWithPosition {
    // The sheets without which it is a plain shape
    sheets = ['quest'];

    constructor(serverState, clientState) {
        super(serverState, clientState);
        this.animation = new Animation();
        this.flashStartMs = null;
        this.facing = null;
    }

    changeSounds(prev, next) {
        const isBlow = prev.sw === WINDUP && [STRIKE, RECOVERY].includes(next.sw);
        const isNewStagger = next.act === STAGGER && prev.act !== STAGGER;
        return [...(isBlow ? [this.attackSound] : []), ...(isNewStagger ? ['stagger'] : [])];
    }

    describe() {
        return { name: this.serverState.name, color: this.color };
    }

    // Whether a spell has slowed it. Only enemies get slow
    get isSlow() {
        return false;
    }

    // The state that the actor is drawn with
    get shown() {
        return this.serverState;
    }

    // The clock that the end of what the actor is shown to do is of, and how far that end can move without a new beginning
    clock(timestamp, simMs) {
        return { clockMs: simMs, slackMs: 0 };
    }

    animate(timestamp, simMs) {
        const place = this.place(timestamp); // Also brings what it is shown to do up to date
        const { sw, act, endMs, partMs, dx, dy } = this.shown;
        const { clockMs, slackMs } = this.clock(timestamp, simMs);
        this.animation.show(sw || act || '', { endMs, partMs, slackMs }, timestamp);
        this.animation.run(clockMs, timestamp);
        this.animation.walk(place, dx, dy, this.direction() ?? 0);
    }

    // Shows for a moment that a blow has hit the actor
    flash(nowMs) {
        this.flashStartMs = nowMs;
    }

    isFlashing(timestamp) {
        return this.flashStartMs !== null && timestamp - this.flashStartMs < Constants.ACTOR_HIT_FLASH_MS;
    }

    // Where the actor looks. In an attack, a roll or a stagger it cannot turn, whatever its player aims at
    direction() {
        const { sw, act, dir } = this.shown;
        return sw || (act && act !== GUARD) ? dir : this.interpDirection();
    }

    // Its figure, without its weapon. A dead one is not drawn
    bodyBox(timestamp) {
        if (this.serverState.dead) return null;
        const { x, y } = project(this.place(timestamp));
        const { w, h } = this.bodySize;
        return { left: x - w / 2, top: y - h, right: x + w / 2, bottom: y };
    }

    get bodySize() {
        return FRAMES[this.sprite + 'Down0'];
    }

    // Its shadow, which is the circle that blows hit, and a ring around that if the player has locked its aim on it
    renderGround(canvasCtx, timestamp, viewer, isLocked = false) {
        const { dead, rad } = this.serverState;
        if (dead) return;
        const { x, y } = project(this.place(timestamp));
        canvasCtx.fillStyle = Constants.ACTOR_SHADOW_COLOR;
        canvasCtx.beginPath();
        canvasCtx.ellipse(x, y, ...groundOval(rad), 0, 0, Math.PI * 2);
        canvasCtx.fill();
        if (isLocked) this.drawLockRing(canvasCtx, x, y);
    }

    // Light with a dark outline, so that it stands out from every ground
    drawLockRing(canvasCtx, x, y) {
        canvasCtx.beginPath();
        canvasCtx.ellipse(x, y, ...groundOval(this.serverState.rad + Constants.LOCK_RING_GAP_PX), 0, 0, Math.PI * 2);
        canvasCtx.lineWidth = Constants.LOCK_RING_LINE_WIDTH + 2 * Constants.LOCK_RING_OUTLINE_PX;
        canvasCtx.strokeStyle = Constants.LOCK_RING_OUTLINE_COLOR;
        canvasCtx.stroke();
        canvasCtx.lineWidth = Constants.LOCK_RING_LINE_WIDTH;
        canvasCtx.strokeStyle = Constants.LOCK_RING_COLOR;
        canvasCtx.stroke();
    }

    render(canvasCtx, timestamp) {
        // Its feet are at (x, y)
        const { x, y } = project(this.place(timestamp));
        const dir = this.direction() ?? 0;
        if (this.serverState.dead) return;

        if (sprites.isLoaded(...this.sheets)) {
            this.drawSprites(canvasCtx, timestamp, x, y, dir);
            if (this.shown.act === STAGGER) this.drawStars(canvasCtx, timestamp, x, this.bodyBox(timestamp).top);
        } else {
            this.drawPlain(canvasCtx, x, y - Constants.BODY_HEIGHT_PX, dir);
        }
    }

    renderOver(canvasCtx, timestamp, viewer, gamePxPerOverlayPx) {
        const box = this.bodyBox(timestamp);
        if (box) this.drawOverhead(canvasCtx, (box.left + box.right) / 2, box.top, gamePxPerOverlayPx);
    }

    drawSprites(canvasCtx, timestamp, x, y, dir) {
        this.facing = facingOf(dir, this.facing);
        const { pose, flip } = FACINGS[this.facing];
        const { step } = this.animation;
        const { w, h } = FRAMES[this.sprite + pose + step];
        const [left, top] = [x - w / 2, y - h];
        const middle = y - Constants.BODY_HEIGHT_PX;

        canvasCtx.save();
        if (this.isFlashing(timestamp)) canvasCtx.globalAlpha = 0.5;
        // Away from the viewer the actor hides its weapon
        const isAway = pose.startsWith('Up');
        if (isAway) this.drawWeapon(canvasCtx, timestamp, x, middle, dir);
        sprites.draw(canvasCtx, this.sprite + pose + step, left, top, { flip });
        if (this.isSlow) {
            canvasCtx.save();
            canvasCtx.globalAlpha *= Constants.ACTOR_SLOW_ALPHA;
            sprites.draw(canvasCtx, this.sprite + pose + step, left, top, { flip, fill: Constants.ACTOR_SLOW_COLOR });
            canvasCtx.restore();
        }
        if (!isAway) this.drawWeapon(canvasCtx, timestamp, x, middle, dir);
        canvasCtx.restore();
    }

    // They circle over the head of a staggered actor
    drawStars(canvasCtx, timestamp, x, headTop) {
        const frame = `stars${Math.floor(timestamp / Constants.ACTOR_STAGGER_FRAME_MS) % 2}`;
        const { w, h } = FRAMES[frame];
        sprites.draw(canvasCtx, frame, x - w / 2, headTop - h / 2);
    }

    // Around the middle of the body at (x, y), pointing along a direction on the ground as it looks on the screen, and as
    // long as that shows what it covers of the ground. The tip of a weapon that sweeps is at the end of its reach
    drawWeapon(canvasCtx, timestamp, x, y, dir) {
        const { frame, angle } = this.weaponPose(this.shown.sw, this.animation.progress);
        const { rad } = this.serverState;
        const grip = rad - Constants.ACTOR_WEAPON_INSET_PX;
        const { w: width, h: height } = FRAMES[frame];
        const length = this.sweep ? rad + this.sweep.reachPx - grip : width;
        const foreshortening = projectedLength(dir + angle);
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.rotate(projectAngle(dir + angle));
        canvasCtx.translate(grip * foreshortening, 0);
        canvasCtx.scale(length / width * foreshortening, 1);
        sprites.draw(canvasCtx, frame, 0, -height / 2);
        canvasCtx.restore();
    }

    // Until the sheet loads: a circle around the middle of the body with a line to where the actor looks
    drawPlain(canvasCtx, x, y, dir) {
        const { rad } = this.serverState;
        const angle = projectAngle(dir);
        canvasCtx.fillStyle = this.isSlow ? Constants.ACTOR_SLOW_COLOR : this.color;
        canvasCtx.beginPath();
        canvasCtx.arc(x, y, rad, 0, Math.PI * 2);
        canvasCtx.fill();
        canvasCtx.strokeStyle = Constants.HEALTH_BAR_BG_COLOR;
        canvasCtx.lineWidth = 3;
        canvasCtx.beginPath();
        canvasCtx.moveTo(x, y);
        canvasCtx.lineTo(x + rad * Math.cos(angle), y + rad * Math.sin(angle));
        canvasCtx.stroke();
    }

    // What is over the head of the actor, from top up. Its health bar grows with it, but not a text
    drawOverhead(canvasCtx, x, top, gamePxPerOverlayPx) {
        this.drawHealthBar(canvasCtx, x, top - 8);
    }

    drawHealthBar(canvasCtx, x, y) {
        const { h, mh } = this.serverState;
        const [width, height] = [Constants.HEALTH_BAR_WIDTH_PX, Constants.HEALTH_BAR_HEIGHT_PX];
        canvasCtx.fillStyle = Constants.HEALTH_BAR_BG_COLOR;
        canvasCtx.fillRect(x - width / 2 - 1, y - 1, width + 2, height + 2);
        canvasCtx.fillStyle = this.healthColor;
        canvasCtx.fillRect(x - width / 2, y, width * h / mh, height);
    }
}

// The layer of its body in ACTOR_FRAMES
const HERO_LAYER = 'hero';

export class HeroGameObject extends ActorGameObject {
    sheets = ['quest', HERO_LAYER];
    // That of a hero that stands, in every clip, so that what is over it and the walls before it stay as they are
    bodySize = { w: Constants.HERO_WIDTH_PX, h: Constants.HERO_HEIGHT_PX };
    healthColor = Constants.HERO_HEALTH_COLOR;
    // Where its last roll goes, as an index in FACINGS
    rollFacing = 0;
    cooldowns = new Cooldowns();
    staminaFlashStartMs = null;
    manaFlashStartMs = null;
    // For the hero of this page's player, its Prediction, and what that said last (see at() there), or null
    prediction = null;
    predicted = null;

    constructor(serverState, clientState) {
        super(serverState, clientState);
        this.cooldowns.note(this.serverState);
    }

    // The hero of this page's player is where its inputs lead, and does what they say
    interpPosition(timestamp) {
        const predicted = this.clientState.isCurrentPlayer ? this.prediction?.at(timestamp) ?? null : null;
        const last = this.shown;
        this.predicted = predicted;
        if (!predicted) return super.interpPosition(timestamp);

        const { x, y, dx, dy, act, startedBy } = predicted;
        // It looks where the player aimed as the attack, the skill or the roll began
        if (startedBy) startedBy.dir ??= this.clientState.dir;
        if (act === ROLL) this.noteRoll(last.act !== ROLL, dx, dy, this.shown.dir);
        return { predictedX: x, predictedY: y };
    }

    get shown() {
        if (!this.predicted) return this.serverState;
        const { dx, dy, sw, atk, act, endMs, partMs, startedBy } = this.predicted;
        return { ...this.serverState, dx, dy, sw, atk, act, endMs, partMs, dir: startedBy?.dir ?? this.serverState.dir };
    }

    // The prediction gives the ends in the time of the page, and moves them a bit with each state. A new part of the same
    // kind ends more than `partMs` after the last one, so a smaller shift is the same part
    clock(timestamp, simMs) {
        return this.predicted ? { clockMs: timestamp, slackMs: this.predicted.partMs } : super.clock(timestamp, simMs);
    }

    get weapon() {
        return weaponOf(this.serverState.wpn);
    }

    get attackSound() {
        return SKILL_LOOKS.get(this.serverState.atk)?.sound ?? this.weapon.sound;
    }

    // That of the skill that it uses, or else of its weapon
    get sweep() {
        return sweepOfSkill(this.serverState, this.shown.atk) ?? this.weapon.sweep;
    }

    // Which clip it shows: that of the skill, unless there are no pictures of its weapon in that, or of the weapon
    get clip() {
        const { sw, atk, act, dx, dy } = this.shown;
        const { clips, layer } = this.weapon;
        if (act === ROLL) return 'roll';
        if (act === RECOVER) return 'crouch';
        if (act === STAGGER) return 'stagger';
        if (sw) {
            const { clip } = SKILL_LOOKS.get(atk) ?? {};
            return clip && clip in ACTOR_FRAMES[layer].front ? clip : clips.strike;
        }
        if (act === GUARD) return 'guard';
        return dx || dy ? clips.walk : clips.stand;
    }

    // The picture that it shows now if it looks along dir: a clip, one of its directions and one of its frames
    pictureAt(dir) {
        const name = this.clip;
        const clip = CLIPS[name];
        const { animation } = this;
        this.facing = facingOf(dir, this.facing);
        const direction = name === 'roll' || name === 'crouch' ? this.rollFacing
            : clip.directions === FACINGS.length ? this.facing : directionOf(clip, dir);
        if (clip.parts) return { clip: name, direction, frame: frameOfPart(clip, animation.part, animation.progress) };
        const isLoop = name === 'stagger' || name === this.weapon.clips.stand;
        const loopMs = name === 'stagger' ? Constants.ACTOR_STAGGER_FRAME_MS : Constants.HERO_STAND_FRAME_MS;
        return { clip: name, direction, frame: isLoop ? animation.loopFrame(clip.count, loopMs) : animation.walkFrame(clip.count) };
    }

    get isFollowed() {
        return true;
    }

    get color() {
        return playerColor(this.serverState.id ?? '');
    }

    changeSounds(prev, next) {
        const isNewCheckpoint = Boolean(next.cp) && next.cp !== prev.cp;
        const isNewRoll = next.act === ROLL && prev.act !== ROLL;
        const isNewLevel = next.lvl > prev.lvl;
        return [
            ...super.changeSounds(prev, next), ...(isNewCheckpoint ? ['checkpoint'] : []), ...(isNewRoll ? ['roll'] : []),
            ...(isNewLevel ? ['level'] : []),
        ];
    }

    setServerState(state, key = null) {
        const { act } = this.serverState;
        super.setServerState(state, key);
        this.cooldowns.note(this.serverState);
        // interpPosition() notes a predicted roll
        if (!this.predicted && this.serverState.act === ROLL) {
            this.noteRoll(act !== ROLL, this.serverState.dx, this.serverState.dy, this.serverState.dir);
        }
    }

    noteRoll(isNew, dx, dy, dir) {
        if (isNew) this.rollFacing = facingOf(dir);
        // Against a wall it goes on turning the same way
        if (Math.hypot(dx || 0, dy || 0) > 1) this.rollFacing = facingOf(Math.atan2(dy, dx), this.rollFacing);
    }

    // Over its shadow, while it taunts, a ring on the ground as far as that goes: faint in the wind-up, and then bright until
    // it fades. And the ring of ice of a spell that strikes all around it
    renderGround(canvasCtx, timestamp) {
        super.renderGround(canvasCtx, timestamp);
        const { x, y } = project(this.place(timestamp)); // Also brings what it is shown to do up to date
        const { sw, atk, dead } = this.shown;
        if (!sw || dead) return;
        const { progress } = this.animation;
        const reach = novaReachOf(atk);
        if (reach !== null) drawNova(canvasCtx, x, y, this.serverState.rad + reach, sw === WINDUP ? null : progress);
        const radius = tauntRadiusOf(this.serverState, atk);
        if (radius === null) return;
        canvasCtx.save();
        canvasCtx.globalAlpha = sw === WINDUP ? Constants.HERO_TAUNT_WINDUP_ALPHA : 1 - progress;
        canvasCtx.strokeStyle = Constants.HERO_TAUNT_COLOR;
        canvasCtx.lineWidth = 3;
        canvasCtx.beginPath();
        canvasCtx.ellipse(x, y, ...groundOval(radius), 0, 0, Math.PI * 2);
        canvasCtx.stroke();
        canvasCtx.restore();
    }

    // What it holds behind its body, its body, what it wears, and what it holds in front of that. A weapon whose sheet is not
    // there is left out, and in a roll none shows
    drawSprites(canvasCtx, timestamp, x, y, dir) {
        const { clip, direction, frame } = this.pictureAt(dir);
        const index = direction * frameCount(CLIPS[clip]) + frame;
        const things = equippedBy(this.serverState).filter(({ layer }) => sprites.isLoaded(layer));
        const drawPart = (part, isHeld) => things.filter(({ hangsOn }) => (hangsOn === 'hand') === isHeld).forEach(({ layer }) => {
            if (ACTOR_FRAMES[layer][part][clip]) sprites.drawLayer(canvasCtx, layer, part, clip, index, x, y);
        });
        const isAway = FACINGS[this.facing].pose.startsWith('Up');
        const middle = y - Constants.BODY_HEIGHT_PX;
        canvasCtx.save();
        if (this.isFlashing(timestamp)) canvasCtx.globalAlpha = 0.5;
        if (isAway) this.drawAhead(canvasCtx, x, middle, dir);
        drawPart('behind', true);
        sprites.drawLayer(canvasCtx, HERO_LAYER, 'body', clip, index, x, y, this.color);
        drawPart('worn', false);
        drawPart('front', true);
        if (!isAway) this.drawAhead(canvasCtx, x, middle, dir);
        canvasCtx.restore();
    }

    // What is ahead of a hero whose middle is at (x, y) and that looks along dir: the arc that its guard covers, or what its spell makes
    drawAhead(canvasCtx, x, y, dir) {
        const { act, rad } = this.shown;
        if (act !== GUARD) {
            this.drawCast(canvasCtx, x, y, dir);
            return;
        }
        const { h } = FRAMES.guard;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.rotate(projectAngle(dir));
        sprites.draw(canvasCtx, 'guard', rad + Constants.HERO_GUARD_GAP_PX, -h / 2);
        canvasCtx.restore();
    }

    // The flame, the ice or the spark of a spell in the wind-up of its cast: it grows in front of the hero,
    // as long as the projection shows that way
    drawCast(canvasCtx, x, y, dir) {
        const { sw, atk, rad } = this.shown;
        const { cast } = SKILL_LOOKS.get(atk) ?? {};
        if (!cast || sw !== WINDUP) return;
        const size = this.animation.progress;
        const { w, h } = FRAMES[cast];
        const foreshortening = projectedLength(dir);
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.rotate(projectAngle(dir));
        canvasCtx.translate(rad * foreshortening, 0);
        canvasCtx.scale(size * foreshortening, size);
        sprites.draw(canvasCtx, cast, -w / 4, -h / 2);
        canvasCtx.restore();
    }

    // Shows for a moment that there is no stamina for what the player wants to do
    flashStamina(nowMs) {
        this.staminaFlashStartMs = nowMs;
    }

    isStaminaFlashing(timestamp) {
        return this.staminaFlashStartMs !== null && timestamp - this.staminaFlashStartMs < Constants.HUD_BAR_FLASH_MS;
    }

    // And that there is too little mana for a spell
    flashMana(nowMs) {
        this.manaFlashStartMs = nowMs;
    }

    isManaFlashing(timestamp) {
        return this.manaFlashStartMs !== null && timestamp - this.manaFlashStartMs < Constants.HUD_BAR_FLASH_MS;
    }

    drawOverhead(canvasCtx, x, top, gamePxPerOverlayPx) {
        super.drawOverhead(canvasCtx, x, top, gamePxPerOverlayPx);
        canvasCtx.font = '16px VT323, Arial';
        canvasCtx.textAlign = 'center';
        canvasCtx.textBaseline = 'alphabetic';
        drawAtScale(canvasCtx, x, top - 13, gamePxPerOverlayPx, () => drawOutlinedText(canvasCtx, this.serverState.name));
    }

    // The bar with its active skills to the right of its numbers, from left on and down to bottom. Behind the texts of a slot a
    // shade sinks as the cooldown runs down, and as that is over the slot flashes
    drawSkills(canvasCtx, left, bottom, timestamp, simMs) {
        const [width, height] = [Constants.HUD_SKILL_WIDTH_PX, Constants.HUD_SKILL_HEIGHT_PX];
        const [top, padding] = [bottom - height, Constants.HUD_SKILL_PADDING_PX];
        canvasCtx.textBaseline = 'top';
        this.cooldowns.show(timestamp, simMs);
        skillSlots(this.serverState, simMs, this.cooldowns).forEach(({ key, id, name, isDimmed, secondsLeft, shareLeft }, i) => {
            const x = left + i * (width + Constants.HUD_BAR_GAP_PX);
            canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
            canvasCtx.fillRect(x, top, width, height);
            if (shareLeft > 0) {
                canvasCtx.fillStyle = Constants.HUD_SKILL_SHADE_COLOR;
                canvasCtx.fillRect(x, bottom - height * shareLeft, width, height * shareLeft);
            } else if (this.cooldowns.isFlashing(id, timestamp)) {
                canvasCtx.fillStyle = Constants.HUD_SKILL_READY_COLOR;
                canvasCtx.fillRect(x, top, width, height);
            }
            canvasCtx.save();
            if (!name || isDimmed || secondsLeft > 0) canvasCtx.globalAlpha = Constants.HUD_SKILL_DIMMED_ALPHA;
            canvasCtx.fillStyle = Constants.HUD_TEXT_COLOR;
            canvasCtx.font = Constants.HUD_FONT;
            canvasCtx.textAlign = 'left';
            canvasCtx.fillText(key, x + padding, top + padding);
            if (name) {
                canvasCtx.font = Constants.HUD_SKILL_FONT;
                canvasCtx.fillText(name, x + padding, top + padding + Constants.HUD_LINE_HEIGHT_PX);
            }
            canvasCtx.restore();
            if (!name || secondsLeft === 0) return;
            canvasCtx.fillStyle = Constants.HUD_SKILL_COOLDOWN_COLOR;
            canvasCtx.font = Constants.HUD_FONT;
            canvasCtx.textAlign = 'right';
            canvasCtx.fillText(`${secondsLeft} s`, x + width - padding, top + padding);
        });
    }

    // Its level and the way to the next, its health, stamina, mana, kills and weapon, its active skills, and that it is dead
    drawHud(canvasCtx, width, height, bottom, timestamp, simMs = null) {
        const { h, mh, st, mst, mp, mmp, kills, dead, lvl, xp } = this.serverState;
        const padding = Constants.OVERLAY_MARGIN_PX;
        const [barWidth, barHeight] = [Constants.HUD_BAR_WIDTH_PX, Constants.HUD_BAR_HEIGHT_PX];
        const barsHeight = 3 * barHeight + 2 * Constants.HUD_BAR_GAP_PX;
        const xpBarHeight = Constants.HUD_XP_BAR_HEIGHT_PX;
        const levelHeight = Constants.HUD_LINE_HEIGHT_PX + xpBarHeight + Constants.HUD_BAR_GAP_PX;
        const boxHeight = levelHeight + barsHeight + 3 * padding + 16 + Constants.HUD_LINE_HEIGHT_PX;
        const [left, top] = [padding, bottom - padding - boxHeight];

        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(left, top, barWidth + 2 * padding, boxHeight);
        const drawBar = (y, share, color, background, thickness = barHeight) => {
            canvasCtx.fillStyle = background;
            canvasCtx.fillRect(left + padding, y, barWidth, thickness);
            canvasCtx.fillStyle = color;
            canvasCtx.fillRect(left + padding, y, barWidth * share, thickness);
        };
        drawBar(top + padding + Constants.HUD_LINE_HEIGHT_PX, levelShare(lvl, xp), Constants.HERO_XP_COLOR,
            Constants.HEALTH_BAR_BG_COLOR, xpBarHeight);
        const barsTop = top + padding + levelHeight;
        drawBar(barsTop, h / mh, Constants.HERO_HEALTH_COLOR, Constants.HEALTH_BAR_BG_COLOR);
        drawBar(barsTop + barHeight + Constants.HUD_BAR_GAP_PX, st / mst, Constants.HERO_STAMINA_COLOR,
            this.isStaminaFlashing(timestamp) ? Constants.HUD_BAR_FLASH_COLOR : Constants.HEALTH_BAR_BG_COLOR);
        drawBar(barsTop + 2 * (barHeight + Constants.HUD_BAR_GAP_PX), mp / mmp, Constants.HERO_MANA_COLOR,
            this.isManaFlashing(timestamp) ? Constants.HUD_BAR_FLASH_COLOR : Constants.HEALTH_BAR_BG_COLOR);

        canvasCtx.fillStyle = Constants.HUD_TEXT_COLOR;
        canvasCtx.font = Constants.HUD_FONT;
        canvasCtx.textBaseline = 'top';
        canvasCtx.textAlign = 'left';
        canvasCtx.fillText(`Level ${lvl}`, left + padding, top + padding);
        const textY = barsTop + barsHeight + padding;
        canvasCtx.fillText(`Health: ${h}`, left + padding, textY);
        canvasCtx.textAlign = 'right';
        canvasCtx.fillText(`Kills: ${kills}`, left + padding + barWidth, textY);
        canvasCtx.textAlign = 'left';
        canvasCtx.fillText(`Weapon: ${this.weapon.name}`, left + padding, textY + Constants.HUD_LINE_HEIGHT_PX);

        this.drawSkills(canvasCtx, left + barWidth + 2 * padding + Constants.HUD_BAR_GAP_PX, top + boxHeight, timestamp, simMs);

        if (dead) {
            canvasCtx.font = Constants.HUD_DEAD_FONT;
            canvasCtx.textAlign = 'center';
            const textWidth = canvasCtx.measureText(Constants.HUD_DEAD_TEXT).width;
            canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
            canvasCtx.fillRect((width - textWidth) / 2 - 20, height / 2 - 34, textWidth + 40, 68);
            canvasCtx.fillStyle = Constants.ENEMY_HEALTH_COLOR;
            canvasCtx.textBaseline = 'middle';
            canvasCtx.fillText(Constants.HUD_DEAD_TEXT, width / 2, height / 2);
        }
    }
}

// How each kind of enemy looks and sounds, by its state `kind`: its sprite and, if it has one of its own,
// that of the wind-up and the strike of its charge, its colour, the sound of its blow, and the frame and the angle of
// its weapon, from the direction of the enemy, at a progress of a part of its attack. One with a sweep has the reach
// and the arc of it, which are those of backend/pkg/quest/kinds.json, which a test compares. One with several attacks
// is told which it is. One that can guard has the frames of its shield too
export const ENEMY_LOOKS = new Map([
    ['skeleton', {
        sprite: 'skeleton',
        color: Constants.SKELETON_COLOR,
        attackSound: 'swing',
        sweep: { reachPx: 28, halfArcRad: 0.8 },
        weaponPose: sweepPose('boneClub'),
    }],
    ['archer', {
        sprite: 'archer',
        color: Constants.ARCHER_COLOR,
        attackSound: 'shot',
        weaponPose: bowPose(['archerBow0', 'archerBow1', 'archerBow2']),
    }],
    ['brute', {
        sprite: 'brute',
        attackSprite: 'bruteLow',
        color: Constants.BRUTE_COLOR,
        attackSound: 'swing',
        // Held back while it charges: it is the brute that hits
        weaponPose: (swing) => ({ frame: 'maul', angle: [WINDUP, STRIKE].includes(swing) ? MAUL_RAISED_RAD : REST_RAD }),
    }],
    ['marauder', {
        sprite: 'marauder',
        color: Constants.MARAUDER_COLOR,
        attackSound: 'swing',
        sweep: { reachPx: 28, halfArcRad: 0.8 },
        weaponPose: sweepPose('axe'),
    }],
    ['hunter', {
        sprite: 'hunter',
        color: Constants.HUNTER_COLOR,
        attackSound: 'shot',
        weaponPose: bowPose(['hunterBow0', 'hunterBow1', 'hunterBow2']),
    }],
    ['shieldbearer', {
        sprite: 'shieldbearer',
        color: Constants.SHIELDBEARER_COLOR,
        attackSound: 'swing',
        sweep: { reachPx: 28, halfArcRad: 0.8 },
        weaponPose: sweepPose('mace'),
        shield: { up: 'shield', down: 'shieldDown' },
    }],
    ['warden', {
        sprite: 'warden',
        attackSprite: 'wardenLow',
        color: Constants.WARDEN_COLOR,
        attackSound: 'swing',
        // Raised to one side for a sweep, and pointed ahead for a charge, after which it is at rest
        sweep: { reachPx: 44, halfArcRad: 1.2 },
        weaponPose: (swing, progress, sweep, attack) => {
            if (attack !== CHARGE) return { frame: 'glaive', angle: weaponAngle(swing, progress, sweep) };
            return { frame: 'glaive', angle: swing === RECOVERY ? REST_RAD : 0 };
        },
    }],
]);

export class EnemyGameObject extends ActorGameObject {
    healthColor = Constants.ENEMY_HEALTH_COLOR;
    // When a hero has taunted it last
    tauntedAtMs = null;

    get isAimedAt() {
        return !this.serverState.dead;
    }

    // Shows for a second that a hero has taunted it
    markTaunted(nowMs) {
        this.tauntedAtMs = nowMs;
    }

    get isSlow() {
        return this.serverState.slow > 0;
    }

    // One of a kind that this client does not know looks like a skeleton
    get look() {
        return ENEMY_LOOKS.get(this.serverState.kind) ?? ENEMY_LOOKS.get('skeleton');
    }

    // Only a boss has several attacks, and says which it is in
    get isBoss() {
        return this.serverState.atk !== undefined;
    }

    get sprite() {
        const { sprite, attackSprite } = this.look;
        const { sw, atk } = this.serverState;
        return attackSprite && [WINDUP, STRIKE].includes(sw) && (!this.isBoss || atk === CHARGE) ? attackSprite : sprite;
    }

    get attackSound() {
        return this.look.attackSound;
    }

    get color() {
        return this.look.color;
    }

    get sweep() {
        return this.look.sweep;
    }

    weaponPose(swing, progress) {
        return this.look.weaponPose(swing, progress, this.sweep, this.serverState.atk);
    }

    renderOver(canvasCtx, timestamp, viewer, gamePxPerOverlayPx) {
        super.renderOver(canvasCtx, timestamp, viewer, gamePxPerOverlayPx);
        const box = this.bodyBox(timestamp);
        if (!box || this.tauntedAtMs === null || timestamp - this.tauntedAtMs >= Constants.ENEMY_TAUNTED_MS) return;
        canvasCtx.font = Constants.ENEMY_TAUNTED_FONT;
        canvasCtx.textAlign = 'center';
        canvasCtx.textBaseline = 'alphabetic';
        // Above its health bar
        drawAtScale(canvasCtx, (box.left + box.right) / 2, box.top - 13, gamePxPerOverlayPx,
            () => drawOutlinedText(canvasCtx, Constants.ENEMY_TAUNTED_TEXT, Constants.ENEMY_TAUNTED_COLOR));
    }

    // The name and the health of a boss that fights, in the middle of the lower edge, which is at bottom, wherever it is
    drawBossBar(canvasCtx, width, bottom) {
        const { name, h, mh, eng, dead } = this.serverState;
        if (!this.isBoss || !eng || dead) return;
        const padding = Constants.OVERLAY_MARGIN_PX;
        const { left, width: boxWidth, bottom: boxBottom } = bossSlot(width, bottom);
        const boxHeight = Constants.HUD_LINE_HEIGHT_PX + Constants.HUD_BAR_HEIGHT_PX + 2 * padding;
        const top = boxBottom - boxHeight;
        const barWidth = boxWidth - 2 * padding;

        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(left, top, boxWidth, boxHeight);
        const barTop = top + padding + Constants.HUD_LINE_HEIGHT_PX;
        canvasCtx.fillStyle = Constants.HEALTH_BAR_BG_COLOR;
        canvasCtx.fillRect(left + padding, barTop, barWidth, Constants.HUD_BAR_HEIGHT_PX);
        canvasCtx.fillStyle = this.healthColor;
        canvasCtx.fillRect(left + padding, barTop, barWidth * h / mh, Constants.HUD_BAR_HEIGHT_PX);
        canvasCtx.font = Constants.HUD_FONT;
        canvasCtx.textBaseline = 'top';
        canvasCtx.textAlign = 'left';
        canvasCtx.fillStyle = this.color;
        canvasCtx.fillText(name, left + padding, top + padding);
        canvasCtx.textAlign = 'right';
        canvasCtx.fillStyle = Constants.HUD_TEXT_COLOR;
        canvasCtx.fillText(`${h} / ${mh}`, left + padding + barWidth, top + padding);
    }

    // With its shield, if it has one: in front of it while its guard is up, and else at its side
    drawWeapon(canvasCtx, timestamp, x, y, dir) {
        super.drawWeapon(canvasCtx, timestamp, x, y, dir);
        const { shield } = this.look;
        if (!shield) return;
        const isUp = this.serverState.act === GUARD;
        const frame = isUp ? shield.up : shield.down;
        const { w, h } = FRAMES[frame];
        canvasCtx.save();
        canvasCtx.translate(x, y);
        if (isUp) {
            canvasCtx.rotate(projectAngle(dir));
            canvasCtx.translate(this.serverState.rad, 0);
        } else {
            // Upright, on the side away from its weapon
            const side = Math.sign(Math.cos(projectAngle(dir + Constants.ENEMY_SHIELD_DOWN_RAD)));
            canvasCtx.translate(side * Constants.ENEMY_SHIELD_DOWN_PX, Constants.ENEMY_SHIELD_DOWN_Y_PX);
        }
        sprites.draw(canvasCtx, frame, -w / 2, -h / 2);
        canvasCtx.restore();
    }
}
