// The art a room can be drawn with, named by `theme` in the files of the server's
// maps (backend/pkg/game/maps/ and backend/pkg/quest/maps/). scripts/generate-room-art.js draws
// each theme's backdrop and its row of tiles, in this order.
export const ROOM_THEMES = {
    meadow: { backdropColor: '#dcedf7' },
    // Seen from above: the backdrop is the ground, repeated over the map, and the Top tiles are
    // the front of a block that has open ground below it
    vale: { backdropColor: '#b5d58c', isTopDown: true },
};

export const DEFAULT_THEME = 'meadow';
