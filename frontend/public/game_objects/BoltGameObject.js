import { project, projectAngle, projectedLength } from '../Camera.js';
import { Constants } from '../Constants.js';
import { FRAMES, sprites } from '../Sprites.js';
import { boxAround, GameObjectWithPosition } from './GameObject.js';

// The pictures of bolts, each with the radius that it is drawn for: of Heavy Shot, and of all others
const LOOKS = [{ frame: 'heavyBolt', radius: 8 }, { frame: 'bolt', radius: 5 }];

// What an archer or a hero with a bow shoots in the quest. It flies straight on until the server takes it away
export class BoltGameObject extends GameObjectWithPosition {
    // Its middle on the screen: as high over the ground as its server says, or else as the middle of an actor
    middle(timestamp) {
        const { x, y } = project(this.place(timestamp));
        return { x, y: y - (this.serverState.z ?? Constants.BODY_HEIGHT_PX) };
    }

    // The picture for its radius, or the one that is scaled for a radius that has none
    get look() {
        const { rad } = this.serverState;
        return LOOKS.find(({ radius }) => radius <= rad) ?? LOOKS.at(-1);
    }

    get scale() {
        return this.serverState.rad / this.look.radius;
    }

    bodyBox(timestamp) {
        const reach = FRAMES[this.look.frame].w / 2 * this.scale;
        return boxAround(this.middle(timestamp), reach, reach);
    }

    // Draws along its way around a point of the screen, as long as the projection shows that way and as large as its
    // radius says. draw(from, to) draws between two places on the x axis: its end, and its tip, which is at the front of the
    // circle that hits
    drawAlong(canvasCtx, { x, y }, draw) {
        const { dir } = this.serverState;
        const { frame, radius } = this.look;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        canvasCtx.rotate(projectAngle(dir));
        canvasCtx.scale(this.scale * projectedLength(dir), this.scale);
        draw(radius - FRAMES[frame].w, radius);
        canvasCtx.restore();
    }

    // Its shadow, straight below it
    renderGround(canvasCtx, timestamp) {
        const thickness = FRAMES[this.look.frame].h * Constants.BOLT_SHADOW_SHARE;
        this.drawAlong(canvasCtx, project(this.place(timestamp)), (from, to) => {
            canvasCtx.fillStyle = Constants.BOLT_SHADOW_COLOR;
            canvasCtx.beginPath();
            canvasCtx.ellipse((from + to) / 2, 0, (to - from) / 2, thickness / 2, 0, 0, Math.PI * 2);
            canvasCtx.fill();
        });
    }

    render(canvasCtx, timestamp) {
        const middle = this.middle(timestamp);
        if (sprites.isLoaded('quest')) {
            const { frame } = this.look;
            this.drawAlong(canvasCtx, middle, (from) => sprites.draw(canvasCtx, frame, from, -FRAMES[frame].h / 2));
            return;
        }
        canvasCtx.fillStyle = Constants.BOLT_COLOR;
        canvasCtx.beginPath();
        canvasCtx.arc(middle.x, middle.y, this.serverState.rad, 0, Math.PI * 2);
        canvasCtx.fill();
    }
}
