/**
 * Manages and renders short-lived animations on a canvas context.
 */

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
