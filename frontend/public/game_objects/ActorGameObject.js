import { Constants } from '../Constants.js';
import { ART_SCALE, FRAMES, sprites } from '../Sprites.js';
import { bowPose, weaponAngle, weaponOf, WINDUP } from '../Weapons.js';
import { GameObjectWithPosition } from './GameObject.js';
import { playerColor } from './PlayerGameObject.js';

// The parts of an attack in the state `sw`, SwingWindup, SwingStrike and SwingRecovery on the server.
// Only a charge has a strike
const STRIKE = 'strike';
const RECOVERY = 'recovery';

// The side of an actor that shows when it looks at an angle: down, up or to a side
export function facingOf(dir) {
    const [x, y] = [Math.cos(dir), Math.sin(dir)];
    if (Math.abs(x) >= Math.abs(y)) return { pose: 'Side', flip: x < 0 };
    return { pose: y > 0 ? 'Down' : 'Up', flip: false };
}

// Someone with health, seen from above, who walks and strikes. A subclass has its sprite, healthColor,
// color, attackSound and weaponPose()
class ActorGameObject extends GameObjectWithPosition {
    constructor(serverState, clientState) {
        super(serverState, clientState);
        // When the part of the attack that the actor is in began
        this.swingStartMs = performance.now();
        this.flashStartMs = null;
    }

    get layer() {
        return 1;
    }

    setServerState(state, key = null) {
        const swing = this.serverState.sw;
        super.setServerState(state, key);
        if (this.serverState.sw !== swing) this.swingStartMs = performance.now();
    }

    changeSounds(prev, next) {
        return prev.sw === WINDUP && [STRIKE, RECOVERY].includes(next.sw) ? [this.attackSound] : [];
    }

    describe() {
        return { name: this.serverState.name, color: this.color };
    }

    // Shows for a moment that a blow has hit the actor
    flash(nowMs) {
        this.flashStartMs = nowMs;
    }

    isFlashing(timestamp) {
        return this.flashStartMs !== null && timestamp - this.flashStartMs < Constants.ACTOR_HIT_FLASH_MS;
    }

    // Where the actor looks. In an attack it cannot turn, whatever its player aims at
    direction() {
        return this.serverState.sw ? this.serverState.dir : this.interpDirection();
    }

    render(canvasCtx, timestamp) {
        const { predictedX: x, predictedY: y } = this.interpPosition(timestamp);
        const dir = this.direction() ?? 0;
        if (this.serverState.dead) return;

        if (sprites.isLoaded('quest')) {
            this.drawSprites(canvasCtx, timestamp, x, y, dir);
        } else {
            this.drawPlain(canvasCtx, x, y, dir);
        }
        this.drawOverhead(canvasCtx, x, y - this.serverState.rad);
    }

    drawSprites(canvasCtx, timestamp, x, y, dir) {
        const { pose, flip } = facingOf(dir);
        const isWalking = Boolean(this.serverState.dx || this.serverState.dy);
        const step = isWalking ? Math.floor(timestamp / Constants.ACTOR_WALK_FRAME_MS) % 2 : 0;
        const { w, h } = FRAMES[this.sprite + pose + step];
        // The feet are at the lower edge of the circle that the actor takes up
        const [left, top] = [x - w * ART_SCALE / 2, y + this.serverState.rad - h * ART_SCALE];

        canvasCtx.save();
        if (this.isFlashing(timestamp)) canvasCtx.globalAlpha = 0.5;
        // Away from the viewer the actor hides its weapon
        if (pose === 'Up') this.drawWeapon(canvasCtx, timestamp, x, y, dir);
        sprites.draw(canvasCtx, this.sprite + pose + step, left, top, { flip });
        if (this.tintSprite) sprites.draw(canvasCtx, this.tintSprite + pose + step, left, top, { flip, tint: this.color });
        if (pose !== 'Up') this.drawWeapon(canvasCtx, timestamp, x, y, dir);
        canvasCtx.restore();
    }

    drawWeapon(canvasCtx, timestamp, x, y, dir) {
        const { sw } = this.serverState;
        const sec = Math.max(0, timestamp - this.swingStartMs) / 1000;
        const { frame, angle } = this.weaponPose(sw, sec);
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.rotate(dir + angle);
        sprites.draw(canvasCtx, frame, this.serverState.rad - Constants.ACTOR_WEAPON_INSET_PX, -FRAMES[frame].h * ART_SCALE / 2);
        canvasCtx.restore();
    }

    // Until the sheet loads: a circle with a line to where the actor looks
    drawPlain(canvasCtx, x, y, dir) {
        const { rad } = this.serverState;
        canvasCtx.fillStyle = this.color;
        canvasCtx.beginPath();
        canvasCtx.arc(x, y, rad, 0, Math.PI * 2);
        canvasCtx.fill();
        canvasCtx.strokeStyle = Constants.HEALTH_BAR_BG_COLOR;
        canvasCtx.lineWidth = 3;
        canvasCtx.beginPath();
        canvasCtx.moveTo(x, y);
        canvasCtx.lineTo(x + rad * Math.cos(dir), y + rad * Math.sin(dir));
        canvasCtx.stroke();
    }

    // What is over the head of the actor, from top up
    drawOverhead(canvasCtx, x, top) {
        this.drawHealthBar(canvasCtx, x, top - 16);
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

export class HeroGameObject extends ActorGameObject {
    sprite = 'hero';
    tintSprite = 'heroTint';
    healthColor = Constants.HERO_HEALTH_COLOR;

    get weapon() {
        return weaponOf(this.serverState.wpn);
    }

    get attackSound() {
        return this.weapon.sound;
    }

    weaponPose(swing, sec) {
        return this.weapon.pose(swing, sec);
    }

    get layer() {
        return 2;
    }

    get isFollowed() {
        return true;
    }

    get color() {
        return playerColor(this.serverState.id ?? '');
    }

    changeSounds(prev, next) {
        const isNewCheckpoint = Boolean(next.cp) && next.cp !== prev.cp;
        return [...super.changeSounds(prev, next), ...(isNewCheckpoint ? ['checkpoint'] : [])];
    }

    drawOverhead(canvasCtx, x, top) {
        super.drawOverhead(canvasCtx, x, top);
        canvasCtx.fillStyle = Constants.AIM_LINE_COLOR;
        canvasCtx.font = '16px VT323, Arial';
        canvasCtx.textAlign = 'center';
        canvasCtx.textBaseline = 'alphabetic';
        canvasCtx.fillText(this.serverState.name, x, top - 21);
    }

    // Its health, kills and weapon, and that it is dead
    drawHud(canvasCtx, width, height) {
        const { h, mh, kills, dead } = this.serverState;
        const padding = Constants.OVERLAY_MARGIN_PX;
        const [barWidth, barHeight] = [Constants.HUD_BAR_WIDTH_PX, Constants.HUD_BAR_HEIGHT_PX];
        const boxHeight = barHeight + 3 * padding + 16 + Constants.HUD_LINE_HEIGHT_PX;
        const [left, top] = [padding, height - padding - boxHeight];

        canvasCtx.fillStyle = Constants.HUD_BG_COLOR;
        canvasCtx.fillRect(left, top, barWidth + 2 * padding, boxHeight);
        canvasCtx.fillStyle = Constants.HEALTH_BAR_BG_COLOR;
        canvasCtx.fillRect(left + padding, top + padding, barWidth, barHeight);
        canvasCtx.fillStyle = Constants.HERO_HEALTH_COLOR;
        canvasCtx.fillRect(left + padding, top + padding, barWidth * h / mh, barHeight);

        canvasCtx.fillStyle = Constants.HUD_TEXT_COLOR;
        canvasCtx.font = Constants.HUD_FONT;
        canvasCtx.textBaseline = 'top';
        canvasCtx.textAlign = 'left';
        const textY = top + barHeight + 2 * padding;
        canvasCtx.fillText(`Health: ${h}`, left + padding, textY);
        canvasCtx.textAlign = 'right';
        canvasCtx.fillText(`Kills: ${kills}`, left + padding + barWidth, textY);
        canvasCtx.textAlign = 'left';
        canvasCtx.fillText(`Weapon: ${this.weapon.name}`, left + padding, textY + Constants.HUD_LINE_HEIGHT_PX);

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
// that of its wind-up and strike, its colour, the sound of its blow, and the frame and the angle of its
// weapon, from the direction of the enemy, in a part of its attack that began sec ago
const ENEMY_LOOKS = new Map([
    ['skeleton', {
        sprite: 'skeleton',
        color: Constants.SKELETON_COLOR,
        attackSound: 'swing',
        weaponPose: (swing, sec) => ({ frame: 'boneClub', angle: weaponAngle(swing, sec) }),
    }],
    ['archer', {
        sprite: 'archer',
        color: Constants.ARCHER_COLOR,
        attackSound: 'shot',
        weaponPose: bowPose(['archerBow0', 'archerBow1', 'archerBow2'], Constants.ACTOR_BOW_DRAW_SEC),
    }],
    ['brute', {
        sprite: 'brute',
        attackSprite: 'bruteLow',
        color: Constants.BRUTE_COLOR,
        attackSound: 'swing',
        // Held back while it charges: it is the brute that hits
        weaponPose: (swing, sec) => ({ frame: 'maul', angle: weaponAngle([WINDUP, STRIKE].includes(swing) ? WINDUP : '', sec) }),
    }],
    ['marauder', {
        sprite: 'marauder',
        color: Constants.MARAUDER_COLOR,
        attackSound: 'swing',
        weaponPose: (swing, sec) => ({ frame: 'axe', angle: weaponAngle(swing, sec) }),
    }],
    ['hunter', {
        sprite: 'hunter',
        color: Constants.HUNTER_COLOR,
        attackSound: 'shot',
        weaponPose: bowPose(['hunterBow0', 'hunterBow1', 'hunterBow2'], Constants.ACTOR_BOW_DRAW_SEC),
    }],
]);

export class EnemyGameObject extends ActorGameObject {
    healthColor = Constants.ENEMY_HEALTH_COLOR;

    // One of a kind that this client does not know looks like a skeleton
    get look() {
        return ENEMY_LOOKS.get(this.serverState.kind) ?? ENEMY_LOOKS.get('skeleton');
    }

    get sprite() {
        const { sprite, attackSprite } = this.look;
        return attackSprite && [WINDUP, STRIKE].includes(this.serverState.sw) ? attackSprite : sprite;
    }

    get attackSound() {
        return this.look.attackSound;
    }

    get color() {
        return this.look.color;
    }

    weaponPose(swing, sec) {
        return this.look.weaponPose(swing, sec);
    }
}
