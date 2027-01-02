// The art a room can be drawn with, named by `theme` in the files of the server's
// maps (backend/pkg/quest/maps/). scripts/generate-room-art.js draws each theme's backdrop, which is the
// ground and repeats over the map, and its row of tiles, in this order.
export const ROOM_THEMES = {
    vale: { backdropColor: '#3a403f' },
    crypt: { backdropColor: '#3a3844' },
    parish: { backdropColor: '#35423c' },
};

export const DEFAULT_THEME = 'vale';
