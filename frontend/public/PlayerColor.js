import { Constants } from './Constants.js';

// The colour of the player with this ID, the same on every page. Players differ only in hue.
export function playerColor(id) {
    // Simple hash function to choose a hue from the player ID
    let hash = 0;
    for (let i = 0; i < id.length; i++) {
        hash = id.charCodeAt(i) + ((hash << 5) - hash) | 0;
    }

    return `hsl(${Math.abs(hash) % 360}, ${Constants.PLAYER_COLOR_SATURATION_PCT}%, ${Constants.PLAYER_COLOR_LIGHTNESS_PCT}%)`;
}
