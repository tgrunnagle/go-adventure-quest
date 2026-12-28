/**
 * Manages and renders short-lived animations on a canvas context.
 */

import { Constants } from './Constants.js';

// The flash of a caught arrow: a ring that grows from (x, y) and fades
export function createCatchFlash(x, y) {
    const startMs = performance.now();

    return (canvasCtx, timestamp) => {
        const progress = Math.max(0, timestamp - startMs) / 1000 / Constants.CATCH_FLASH_TIME_SEC;
        if (progress >= 1) return false;

        const growth = Constants.CATCH_FLASH_MAX_RADIUS_PX - Constants.CATCH_FLASH_MIN_RADIUS_PX;
        canvasCtx.save();
        canvasCtx.globalAlpha = 1 - progress;
        canvasCtx.strokeStyle = Constants.CATCH_FLASH_COLOR;
        canvasCtx.lineWidth = 5;
        canvasCtx.beginPath();
        canvasCtx.arc(x, y, Constants.CATCH_FLASH_MIN_RADIUS_PX + progress * growth, 0, Math.PI * 2);
        canvasCtx.stroke();
        canvasCtx.restore();
        return true;
    };
}

export class AnimationsManager {
    constructor() {
        this.animations = new Set();
        this.render = this.render.bind(this);
    }

    /**
     * Register a new animation to be rendered.
     * @param {Function} animationFunction - Function that returns true while animation is active, false when complete
     */
    registerAnimation(animationFunction) {
        if (!animationFunction) return;
        this.animations.add(animationFunction);
    }

    createCollisionAnimation(data) {
        const startTime = performance.now();

        const blinkAnimation = (canvasCtx, timestamp) => {

            canvasCtx.fillStyle = '#cf4c19';
            canvasCtx.beginPath();
            canvasCtx.arc(data.x, data.y, 2, 0, Math.PI * 2);
            canvasCtx.fill();
            // debugger;

            return (timestamp - startTime) / 1000.0 < Constants.COLLISION_ANIMATION_TIME_SEC;
        };

        this.registerAnimation(blinkAnimation);
    }

    /**
     * Render game objects and all active animations.
     * @param {number} timestamp - Current animation frame timestamp
     */
    render(canvasCtx, timestamp) {

        // Then render all active animations and remove completed ones
        for (const animation of this.animations) {
            const isActive = animation(canvasCtx, timestamp);
            if (!isActive) {
                this.animations.delete(animation);
            }
        }
    }

    reset() {
        this.animations.clear();
    }
}
