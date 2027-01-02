
import { wrapAngle } from '../Aim.js';
import { Constants } from '../Constants.js';

export const defaultClientState = () => {
    return {
        isCurrentPlayer: false,
        dir: Math.PI * 3 / 2,
        lastUpdateFromServer: performance.now(),
    };
}

// Draws at a place of the world with a scale of its own: draw() draws around (0, 0)
export function drawAtScale(canvasCtx, x, y, scale, draw) {
    canvasCtx.save();
    canvasCtx.translate(x, y);
    canvasCtx.scale(scale, scale);
    draw();
    canvasCtx.restore();
}

// A box on the screen around a point, for bodyBox()
export const boxAround = ({ x, y }, halfWidth, halfHeight) => (
    { left: x - halfWidth, top: y - halfHeight, right: x + halfWidth, bottom: y + halfHeight });

// Draws a text at (0, 0) that can be read over anything in the world: light, or in a color of its own, with a dark outline
export function drawOutlinedText(canvasCtx, text, color = Constants.WORLD_TEXT_COLOR) {
    canvasCtx.lineJoin = 'round';
    canvasCtx.lineWidth = Constants.WORLD_TEXT_OUTLINE_PX * 2;
    canvasCtx.strokeStyle = Constants.WORLD_TEXT_OUTLINE_COLOR;
    canvasCtx.strokeText(text, 0, 0);
    canvasCtx.fillStyle = color;
    canvasCtx.fillText(text, 0, 0);
}

// The same with its middle at (0, 0), for an item or a passage
export function drawLabel(canvasCtx, text) {
    canvasCtx.font = Constants.ITEM_PROMPT_FONT;
    canvasCtx.textAlign = 'center';
    canvasCtx.textBaseline = 'middle';
    drawOutlinedText(canvasCtx, text);
}

export class GameObject {
    constructor(serverState, clientState) {
        this.serverState = serverState ? { ...serverState } : {};
        this.clientState = clientState ? { ...clientState } : defaultClientState();
        this.setServerState = this.setServerState.bind(this);
        this.setClientState = this.setClientState.bind(this);
        this.render = this.render.bind(this);
    }

    setServerState(state, key = null) {
        if (key) {
            this.serverState[key] = state;
            return;
        }
        this.serverState = state
            ? {
                ...state,
            }
            : {};
        if (key) return;
        // only update rendersSinceUpdate if is a full state update
        this.setClientState(0, 'rendersSinceUpdate');
        this.setClientState(performance.now(), 'lastUpdateFromServer');
    }

    setClientState(state, key = null) {
        if (key) {
            this.clientState[key] = state;
            return;
        }
        this.clientState = state
            ? { ...state }
            : {};
    }

    // Where on the ground the object is drawn, as {x, y}
    place(timestamp) {
        return { x: this.serverState.x, y: this.serverState.y };
    }

    // Brings its animation up to a time of the page, before it is drawn. simMs is the time of the sim clock that the page shows
    // then, or null before the first update
    animate(timestamp, simMs) {
        return;
    }

    // The three parts of drawing it, each where project() puts its place: what lies flat on the ground, what stands there
    // and is behind whatever is nearer to the viewer, and what is over everything. viewer is the object of
    // this page's player, or undefined for a spectator. Texts are drawn gamePxPerOverlayPx times as large, in game
    // pixels (see drawAtScale()). isLocked says whether the object is the locked target of the player
    renderGround(canvasCtx, timestamp, viewer, isLocked) {
        return;
    }

    render(canvasCtx, timestamp, viewer) {
        return;
    }

    renderOver(canvasCtx, timestamp, viewer, gamePxPerOverlayPx) {
        return;
    }

    // What the object takes up on the screen, as { left, top, right, bottom } where project() puts it. Walls in front of
    // that get see-through. Null for one that they may hide
    bodyBox(timestamp) {
        return null;
    }

    // What stands on the ground, as parts that are each behind whatever is nearer to the viewer: { depth, box, render }
    // with x + y of its place, its bodyBox() and what draws it. An object that is long has more than one
    parts(timestamp) {
        const { x, y } = this.place(timestamp);
        return [{ depth: x + y, box: this.bodyBox(timestamp), render: (...args) => this.render(...args) }];
    }

    // The names in SOUNDS (see Sounds.js) of what changed from one server state
    // to the next. Not called for the first state, so joining a game is silent.
    changeSounds(prev, next) {
        return [];
    }

    // The name and colour that the kill feed shows for the object, as { name, color }, or null
    // for one that cannot kill or die
    describe() {
        return null;
    }

    // Whether the object is a part of the walls, which BlockLayer and Walls draw
    get isBlock() {
        return false;
    }

    // The polygon of a wall that the object is now, as a list of points {X, Y}, or null for one that is none
    get wall() {
        return null;
    }

    // Whether the camera of a spectator can follow the object
    get isFollowed() {
        return false;
    }

    // Whether the mouse aims at where the object stands while it is on its figure
    get isAimedAt() {
        return false;
    }

    // The ID of the player who causes this object's sounds
    soundPlayerId() {
        return this.serverState.id;
    }

    // Draws over the world what the player of this object sees of it, such as its health, on an overlay of a size, of
    // which it ends at bottom, at a time of the page and one of the sim clock
    drawHud(canvasCtx, width, height, bottom, timestamp, simMs) {
        return;
    }

    onCreateAnimation(eventData) {
        return null;
    }

    onDestroyAnimation(eventData) {
        return null;
    }
}

export class GameObjectWithPosition extends GameObject {
    constructor(serverState, clientState, positionInterpolationSpeed = 0.2, directionInterpolationSpeed = 0.1) {
        super(serverState, clientState);
        this.positionInterpolationSpeed = positionInterpolationSpeed;
        this.directionInterpolationSpeed = directionInterpolationSpeed;
        if (!this.clientState.x) {
            this.clientState.x = this.serverState.x;
        }
        if (!this.clientState.y) {
            this.clientState.y = this.serverState.y;
        }
        if (!this.clientState.dir) {
            this.clientState.dir = this.serverState.dir;
        }

        this.predictPosition = this.interpPosition.bind(this);
        this.predictDirection = this.interpDirection.bind(this);
    }

    place(timestamp) {
        const { predictedX: x, predictedY: y } = this.interpPosition(timestamp);
        return { x, y };
    }
        
    interpPosition(timestamp) {
        if (this.clientState.x == null) {
            this.clientState.x = this.serverState.x;
        }
        if (this.clientState.y == null) {
            this.clientState.y = this.serverState.y;
        }

        // Update interpolated position
        const shouldInterp = this.clientState.rendersSinceUpdate >= (1. / this.positionInterpolationSpeed);
        this.clientState.x += (this.serverState.x - this.clientState.x) * (shouldInterp ? this.positionInterpolationSpeed : 1);
        this.clientState.y += (this.serverState.y - this.clientState.y) * (shouldInterp ? this.positionInterpolationSpeed : 1);

        // Apply velocity for prediction
        const timeDelta = (timestamp - this.clientState.lastUpdateFromServer) / 1000; // Convert to seconds
        const predictedX = this.clientState.x + (this.serverState.dx || 0) * timeDelta;
        const predictedY = this.clientState.y + (this.serverState.dy || 0) * timeDelta;

        return { predictedX, predictedY };
    }

    interpDirection() {
        if (this.clientState.dir == null) {
            this.clientState.dir = this.serverState.dir;
        }

        if (this.clientState.dir == null) {
            return null;
        }

        if (this.clientState.isCurrentPlayer) {
            return this.clientState.dir;
        }

        // A state without a direction leaves the last one
        if (this.serverState.dir == null) {
            return this.clientState.dir;
        }

        // Turn the short way round
        const diff = wrapAngle(this.serverState.dir - this.clientState.dir);
        if (diff === 0.0) {
            return this.clientState.dir;
        }

        // Update interpolated direction
        const shouldInterp = this.clientState.rendersSinceUpdate >= (1. / this.directionInterpolationSpeed);
        this.clientState.dir = wrapAngle(
            this.clientState.dir + diff * (shouldInterp ? this.directionInterpolationSpeed : 1)
        );
        return this.clientState.dir;
    }
}
