// The art a room can be drawn with, named by `theme` in the files of the server's
// maps (backend/pkg/game/maps/). scripts/generate-room-art.js draws
// each theme's backdrop and its row of tiles, in this order.
export const ROOM_THEMES = {
    meadow: { backdropColor: '#dcedf7' },
};

export const DEFAULT_THEME = 'meadow';
