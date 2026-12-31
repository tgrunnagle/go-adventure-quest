import { Constants } from './Constants.js';

// The part of the world that a canvas of a size shows, as [x, y] in game pixels: the largest one in the shape of the
// canvas that is within VIEW_MAX_*_PX and within what the server sends
export function viewOf([width, height], [sentSizeX, sentSizeY]) {
    const maxX = Math.min(sentSizeX, Constants.VIEW_MAX_X_PX);
    const maxY = Math.min(sentSizeY, Constants.VIEW_MAX_Y_PX);
    const scale = Math.max(width / maxX, height / maxY);
    // Without min() a rounding error could take it past the limit
    return [Math.min(width / scale, maxX), Math.min(height / scale, maxY)];
}

// How many CSS pixels a pixel of the overlay is wide: it grows with the window, but slower than the world, and stays
// readable in a small one
export const overlayScaleOf = (width, height) => (
    Math.max(1, Math.min(width / Constants.OVERLAY_WINDOW_X_PX, height / Constants.OVERLAY_WINDOW_Y_PX))
);
