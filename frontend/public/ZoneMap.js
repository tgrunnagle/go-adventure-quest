import { project } from './Camera.js';
import { Constants } from './Constants.js';
import { playerColor } from './PlayerColor.js';
import { shortenName } from './PlayerName.js';

// The marks for the zone map (see drawZoneMap), given the players of the newest Party message and the name of the
// zone that the page is in. Between the arrival in a zone and its first Party, that is one of the zone before, whose
// places do not count here. The own hero has its place from the page
export const marksOf = (players, zoneName, ownId) => players
    .filter(({ id, zone }) => id != null && zone === zoneName && id !== ownId)
    .map(({ id, name, x, y, dead }) => ({ id, name, x, y, dead, isOwn: false }));

// Who has no mark: the players in other zones and the spectators, as { name, zone, isSpectator }
export const unmarkedOf = (players, zoneName, ownId) => players
    .filter(({ id, zone, isSpectator }) => isSpectator || (zone !== zoneName && (id == null || id !== ownId)))
    .map(({ name, zone, isSpectator }) => ({ name, zone, isSpectator }));

// The size of the diamond that a zone is on the map, which is turned like the game: up on it is up on the screen
export const zoneMapSize = (worldSizeX, worldSizeY) => {
    const [left, right] = [project({ x: 0, y: worldSizeY }).x, project({ x: worldSizeX, y: 0 }).x];
    return [right - left, project({ x: worldSizeX, y: worldSizeY }).y];
};

// How many pixels of the page a pixel of that gets, so that the whole zone fits into a part of the game's canvas
export const zoneMapScale = (worldSizeX, worldSizeY, canvasWidth, canvasHeight) => {
    const [width, height] = zoneMapSize(worldSizeX, worldSizeY);
    return Constants.ZONE_MAP_PART * Math.min(canvasWidth / width, canvasHeight / height);
};

// Draws a zone over the whole canvas of ctx, whose resolution has the proportions of zoneMapSize(). walls are the polygons
// of the blocks as the server has them, and marks are { id, name, x, y, dead, isOwn }, all in places of the zone.
// scale is that of zoneMapScale(), so that the marks and names have the same size on a map of any size
export function drawZoneMap(ctx, { worldSizeX, worldSizeY, walls, marks, scale }) {
    const { width, height } = ctx.canvas;
    const [sizeX, sizeY] = zoneMapSize(worldSizeX, worldSizeY);
    ctx.setTransform(width / sizeX, 0, 0, height / sizeY, 0, 0);
    ctx.clearRect(0, 0, sizeX, sizeY);
    // The west corner is at the left edge
    ctx.translate(-project({ x: 0, y: worldSizeY }).x, 0);
    const trace = (places) => {
        places.map(project).forEach(({ x, y }, i) => (i === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y)));
        ctx.closePath();
    };
    ctx.fillStyle = Constants.ZONE_MAP_GROUND_COLOR;
    ctx.beginPath();
    trace([{ x: 0, y: 0 }, { x: worldSizeX, y: 0 }, { x: worldSizeX, y: worldSizeY }, { x: 0, y: worldSizeY }]);
    ctx.fill();

    // One path, or the edge between two blocks would show
    ctx.fillStyle = Constants.ZONE_MAP_WALL_COLOR;
    ctx.beginPath();
    walls.forEach(points => trace(points.map(({ X, Y }) => ({ x: X, y: Y }))));
    ctx.fill();

    // The own one last, over the others
    [...marks].sort((a, b) => a.isOwn - b.isOwn).forEach((mark) => {
        const { x, y } = project(mark);
        const fromLeft = x - project({ x: 0, y: worldSizeY }).x;
        drawMark(ctx, { ...mark, x, y }, [fromLeft * scale, (sizeX - fromLeft) * scale], scale);
    });
}

// (x, y) is where project() puts it, toLeft and toRight how far it is from the edges of the map in pixels of the page
function drawMark(ctx, { id, name, x, y, dead, isOwn }, [toLeft, toRight], scale) {
    const radius = Constants.ZONE_MAP_MARK_RADIUS_PX;
    ctx.save();
    if (dead) ctx.globalAlpha = Constants.ZONE_MAP_DEAD_ALPHA;
    // From here on in pixels of the page around the place
    ctx.translate(x, y);
    ctx.scale(1 / scale, 1 / scale);

    ctx.beginPath();
    if (isOwn) {
        // A diamond, larger than the circles of the others
        const reach = radius * 1.6;
        ctx.moveTo(0, -reach);
        ctx.lineTo(reach, 0);
        ctx.lineTo(0, reach);
        ctx.lineTo(-reach, 0);
        ctx.closePath();
    } else {
        ctx.arc(0, 0, radius, 0, Math.PI * 2);
    }
    ctx.lineWidth = Constants.ZONE_MAP_OUTLINE_PX * 2;
    ctx.strokeStyle = Constants.ZONE_MAP_OUTLINE_COLOR;
    ctx.stroke();
    ctx.fillStyle = isOwn ? Constants.ZONE_MAP_OWN_COLOR : playerColor(id);
    ctx.fill();

    const text = isOwn ? 'You' : shortenName(name);
    ctx.font = Constants.ZONE_MAP_FONT;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    // Beside the edge of the map the name moves in, and at the upper one it is below the mark
    const half = ctx.measureText(text).width / 2 + Constants.ZONE_MAP_OUTLINE_PX;
    const textX = Math.max(half - toLeft, 0) || Math.min(toRight - half, 0);
    const offY = Constants.ZONE_MAP_NAME_OFFSET_PX;
    const textY = y * scale < 2 * offY ? offY : -offY;
    ctx.strokeText(text, textX, textY);
    ctx.fillText(text, textX, textY);
    ctx.restore();
}
