import { project, projectAngle } from '../Camera.js';
import { Constants } from '../Constants.js';
import { FRAMES, sprites } from '../Sprites.js';
import { boxAround, GameObjectWithPosition } from './GameObject.js';

// The pictures of bolts, each with the radius that it is drawn for: of Heavy Shot, and of all others
const LOOKS = [{ frame: 'heavyBolt', radius: 8 }, { frame: 'bolt', radius: 5 }];

// What an archer or a hero with a bow shoots in the quest. It flies straight on until the server takes it away
export class BoltGameObject extends GameObjectWithPosition {
    // Its middle on the screen, as high over the ground as the middle of an actor
    middle(timestamp) {
        const { x, y } = project(this.place(timestamp));
        return { x, y: y - Constants.BODY_HEIGHT_PX };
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

    // Over every actor and wall, so that none hides it
    renderOver(canvasCtx, timestamp) {
        const { x, y } = this.middle(timestamp);
        const { dir, rad } = this.serverState;
        canvasCtx.save();
        canvasCtx.translate(x, y);
        if (sprites.isLoaded('quest')) {
            // Its tip is at the front of the circle that hits
            const { frame, radius } = this.look;
            const { w, h } = FRAMES[frame];
            canvasCtx.rotate(projectAngle(dir));
            canvasCtx.scale(this.scale, this.scale);
            sprites.draw(canvasCtx, frame, radius - w, -h / 2);
        } else {
            canvasCtx.fillStyle = Constants.BOLT_COLOR;
            canvasCtx.beginPath();
            canvasCtx.arc(0, 0, rad, 0, Math.PI * 2);
            canvasCtx.fill();
        }
        canvasCtx.restore();
    }
}
