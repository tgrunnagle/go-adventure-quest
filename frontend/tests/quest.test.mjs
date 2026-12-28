import assert from 'node:assert/strict';
import { beforeEach, test } from 'node:test';

import { drawBackdrop, tileCells } from '../public/BlockLayer.js';
import { Camera } from '../public/Camera.js';
import { Constants } from '../public/Constants.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { RENDERERS } from '../public/game_objects/registry.js';
import { facingOf, weaponAngle } from '../public/game_objects/ActorGameObject.js';
import { ACTOR_POSES, ART_SCALE, backdropSheet, FRAMES, sprites } from '../public/Sprites.js';
import { FakeCanvas, installFakeBrowser } from './fake-browser.mjs';
import { loadGameWithInput, PLAYER_ID } from './fake-game.mjs';

installFakeBrowser();
beforeEach(() => { sprites.images = {}; });

const actor = (objectType, id, state) => ({
    id, objectType, name: id, x: 1000, y: 700, dx: 0, dy: 0, dir: 0, rad: 14, h: 100, mh: 100, dead: false, sw: '', ...state,
});
const hero = (id, state) => actor('hero', id, { kills: 0, cp: '', ...state });
const enemy = (id, state) => actor('enemy', id, state);
const fire = (id, x, y) => ({ id, objectType: 'checkpoint', x, y });
const byId = (...states) => Object.fromEntries(states.map(state => [state.id, state]));

// A manager on an 800x600 canvas in a world of 2000x1500, whose player is ann
const questWith = (...states) => {
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 600);
    manager.setWorldSize(2000, 1500);
    manager.setCurrentPlayerObjectId('ann');
    manager.handleGameStateUpdate({ seq: 1, fullUpdate: true, objectStates: byId(...states) });
    return manager;
};
const drawnBy = (manager, now = performance.now()) => {
    const { ctx } = new FakeCanvas(800, 600);
    manager.render(ctx, now);
    return ctx.drawn;
};
const textsOf = (manager) => drawnBy(manager).filter(({ name }) => name === 'fillText').map(({ args }) => args[0]);

test('the camera shows a point in the middle, but nothing past the edges of the world', () => {
    const camera = new Camera();
    const at = (x, y, world = [2000, 1500]) => {
        camera.lookAt(x, y, [800, 600], world);
        return [camera.x, camera.y];
    };
    assert.deepEqual(at(1000, 700), [600, 400]);
    assert.deepEqual(at(10, 20), [0, 0]);
    assert.deepEqual(at(1990, 1490), [1200, 900]);
    assert.deepEqual(at(700, 500, [800, 600]), [0, 0], 'a world as large as the canvas never moves');
    at(1000, 700);
    assert.deepEqual(camera.toCanvas({ x: 1000, y: 700 }), { x: 400, y: 300 });
    assert.deepEqual(camera.toWorld({ x: 400, y: 300 }), { x: 1000, y: 700 });
});

test('a hero is drawn in the middle of the canvas, and others next to it', () => {
    const circles = drawnBy(questWith(hero('ann'), enemy('bones', { x: 1100, y: 650 }))).filter(({ name }) => name === 'arc');
    assert.deepEqual(circles.map(({ x, y }) => [x, y]), [[500, 250], [400, 300]], 'heroes over enemies');
});

test('a spectator sees what is around the first living hero', () => {
    const manager = questWith(hero('bob', { dead: true, x: 1500 }), enemy('bones', { x: 300 }), hero('cat', { x: 1200 }));
    drawnBy(manager);
    assert.deepEqual([manager.camera.x, manager.camera.y], [800, 400]);
});

test('an object that left the area of the player goes, and one that is destroyed waits for its event', (t) => {
    const manager = questWith(hero('ann'), enemy('bones'), enemy('dust'));
    manager.handleGameStateUpdate({ seq: 2, objectStates: { bones: null }, events: [] });
    assert.deepEqual(Object.keys(manager.gameObjects), ['ann', 'dust']);

    const onDestroyed = t.mock.method(manager.gameObjects.dust, 'onDestroyAnimation');
    manager.handleGameStateUpdate({ seq: 3, objectStates: { dust: null }, events: [{ type: 'object_destroyed', data: { objectID: 'dust' } }] });
    assert.equal(onDestroyed.mock.callCount(), 1);
    assert.deepEqual(Object.keys(manager.gameObjects), ['ann']);

    // Back in the area. An older update must not take it away again
    manager.handleGameStateUpdate({ seq: 5, objectStates: { bones: enemy('bones') } });
    manager.handleGameStateUpdate({ seq: 4, objectStates: { bones: null } });
    assert.deepEqual(Object.keys(manager.gameObjects), ['ann', 'bones']);
});

test('the kill feed names all who killed an enemy together, and only those it knows', (t) => {
    t.mock.method(performance, 'now', () => 1000);
    const manager = questWith(hero('ann'), hero('bob'), enemy('bones'));
    const died = (killerIDs) => manager.handleGameStateUpdate({
        objectStates: {}, events: [{ type: 'actor_died', data: { objectID: 'bones', killerIDs, x: 1, y: 1 } }],
    });
    const newest = () => manager.killFeed.lines[0].parts.map(({ name }) => name).join('');
    died(['bob', 'ann']);
    assert.equal(newest(), 'bob + ann \u2192 bones');
    died(['ann', 'far away']);
    assert.equal(newest(), 'ann \u2192 bones');
    died([]);
    assert.equal(newest(), '? \u2192 bones');
    assert.equal(manager.animationManager.animations.size, 3, 'a burst each');
});

test('a blow makes its victim flash, and sounds louder to who strikes or is struck', (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    const manager = questWith(hero('ann'), hero('bob'), enemy('bones'));
    const played = t.mock.method(manager.sounds, 'play', () => {});
    const hit = (attackerID, objectID) => manager.handleGameStateUpdate({
        objectStates: {}, events: [{ type: 'actor_hit', data: { objectID, attackerID, damage: 1, x: 1, y: 1 } }],
    });
    hit('ann', 'bones');
    hit('bones', 'ann');
    hit('bob', 'bones');
    hit('bob', 'gone');
    assert.deepEqual(played.mock.calls.map(({ arguments: args }) => args), [['hit', true], ['hit', true], ['hit', false], ['hit', false]]);
    assert.equal(manager.gameObjects.bones.isFlashing(now), true);
    now += Constants.ACTOR_HIT_FLASH_MS;
    assert.equal(manager.gameObjects.bones.isFlashing(now), false);
});

test('a player sees the health and kills of its hero, and that it is dead', () => {
    const shown = textsOf(questWith(hero('ann', { h: 35, kills: 2 })));
    assert.ok(shown.includes('Health: 35') && shown.includes('Kills: 2') && !shown.includes(Constants.HUD_DEAD_TEXT), String(shown));
    assert.ok(textsOf(questWith(hero('ann', { h: 0, dead: true }))).includes(Constants.HUD_DEAD_TEXT));
    assert.ok(!textsOf(questWith(hero('bob'))).some(text => text.startsWith('Health')), 'not a spectator');
});

test('the fire where the hero comes back burns, and the others are out', () => {
    ['quest', 'tiles'].forEach(sheet => { sprites.images[sheet] = { sheet }; });
    const drawn = drawnBy(questWith(hero('ann', { cp: 'near' }), fire('near', 900, 700), fire('other', 1100, 700)), 0)
        .filter(({ name, args }) => name === 'drawImage' && args[0].sheet === 'quest').map(({ args }) => args.slice(1, 3));
    const frame = ({ x, y }) => [x, y];
    assert.ok(drawn.some(at => String(at) === String(frame(FRAMES.fireLit0))));
    assert.equal(drawn.filter(at => String(at) === String(frame(FRAMES.fireOut))).length, 1);
});

test('an actor shows the side that it looks to, and has a frame for each', () => {
    const shown = (degrees) => facingOf(degrees * Math.PI / 180);
    assert.deepEqual(shown(0), { pose: 'Side', flip: false });
    assert.deepEqual(shown(180), { pose: 'Side', flip: true });
    assert.deepEqual(shown(90), { pose: 'Down', flip: false });
    assert.deepEqual(shown(-90), { pose: 'Up', flip: false });
    ['hero', 'heroTint', 'skeleton', 'archer', 'brute', 'bruteLow'].forEach(kind => ACTOR_POSES.forEach(pose => assert.ok(FRAMES[kind + pose], kind + pose)));
});

test('a weapon is raised before the blow, crosses the arc in it, and rests without one', () => {
    const arc = Constants.ACTOR_SWING_ARC_RAD;
    assert.ok(weaponAngle('windup', 0.1) < -arc);
    assert.equal(weaponAngle('recovery', 0), -arc);
    assert.equal(weaponAngle('recovery', Constants.ACTOR_SWING_SEC), arc);
    assert.equal(weaponAngle('recovery', 10), arc);
    assert.equal(weaponAngle('', 0), weaponAngle('', 5));
});

// What an enemy draws from the quest sheet, sec after its attack came to the part sw: each frame's name,
// and the angle its canvas is turned by, in degrees
const framesOf = (t, state, sec = 0) => {
    sprites.images = { quest: { sheet: 'quest' } };
    let now = 1000;
    const clock = t.mock.method(performance, 'now', () => now);
    const bones = new (RENDERERS.get('enemy'))(enemy('bones', { ...state, sw: '' }));
    bones.setServerState({ ...bones.serverState, sw: state.sw ?? '' });
    now += sec * 1000;
    const { ctx } = new FakeCanvas();
    const drawn = [];
    ctx.drawImage = (image, x, y) => {
        const [cos, sin] = ctx.matrix;
        const name = Object.keys(FRAMES).find(name => FRAMES[name].sheet === image.sheet && FRAMES[name].x === x && FRAMES[name].y === y);
        drawn.push(`${name} ${Math.round(Math.atan2(sin, cos) * 180 / Math.PI)}`);
    };
    bones.render(ctx, now);
    clock.mock.restore();
    return drawn;
};
const SIDES = { right: 0, down: Math.PI / 2, left: Math.PI, up: -Math.PI / 2 };

test('AC3.1: each kind of enemy has sprites of its own, and a wind-up that its walk does not show', (t) => {
    const errors = t.mock.method(console, 'error');
    const kinds = ['skeleton', 'archer', 'brute'];
    const seen = {};
    for (const [side, dir] of Object.entries(SIDES)) {
        for (const kind of kinds) {
            // Both frames of the walk, and standing still
            const walk = [{ dx: 0 }, ...[0, 1].map(step => ({ dx: 50, step }))].flatMap(({ dx, step = 0 }) =>
                framesOf(t, { kind, dir, dx }, step * Constants.ACTOR_WALK_FRAME_MS / 1000));
            assert.equal(new Set(walk).size, 3, `${kind} ${side}: a weapon and two frames of a step, not ${walk}`);
            // From its first moment to its last
            for (const sec of [0, 0.1, 0.4, 0.79]) {
                const windup = framesOf(t, { kind, dir, sw: 'windup' }, sec);
                assert.equal(windup.length, 2);
                assert.ok(windup.some(frame => !walk.includes(frame)), `${kind} ${side} after ${sec} s: ${windup} is in its walk`);
            }
            seen[kind] = new Set([...(seen[kind] ?? []), ...walk, ...framesOf(t, { kind, dir, sw: 'windup' })].map(frame => frame.split(' ')[0]));
        }
    }
    const all = kinds.flatMap(kind => [...seen[kind]]);
    assert.equal(new Set(all).size, all.length, 'no frame is of two kinds');
    assert.equal(errors.mock.callCount(), 0);
});

test('AC3.1: an enemy of an unknown kind, or without one, is drawn as a skeleton', (t) => {
    const errors = t.mock.method(console, 'error');
    for (const sw of ['', 'windup', 'strike', 'recovery']) {
        const skeleton = framesOf(t, { kind: 'skeleton', sw });
        for (const kind of ['dragon', 'constructor', undefined]) {
            assert.deepEqual(framesOf(t, { kind, sw }), skeleton);
        }
    }
    const { gameObjects: { bones } } = questWith(hero('ann'), enemy('bones', { kind: 'dragon' }));
    assert.equal(bones.describe().color, Constants.SKELETON_COLOR);
    assert.equal(errors.mock.callCount(), 0);
});

test('the archer draws its bow where it shoots, and the brute keeps its head down in its charge', (t) => {
    assert.deepEqual(framesOf(t, { kind: 'archer', sw: 'windup' }), ['archerSide0 0', 'archerBow1 0']);
    assert.deepEqual(framesOf(t, { kind: 'archer', sw: 'windup' }, Constants.ACTOR_BOW_DRAW_SEC), ['archerSide0 0', 'archerBow2 0']);
    assert.deepEqual(framesOf(t, { kind: 'archer', sw: 'recovery' }), ['archerSide0 0', 'archerBow0 0']);
    assert.equal(framesOf(t, { kind: 'brute', sw: 'windup' })[0], 'bruteLowSide0 0');
    assert.equal(framesOf(t, { kind: 'brute', sw: 'strike', dx: 450 })[0], 'bruteLowSide0 0');
    assert.equal(framesOf(t, { kind: 'brute', sw: 'recovery' })[0], 'bruteSide0 0');
});

test('an attack sounds as its wind-up ends', () => {
    const { gameObjects } = questWith(enemy('bones', { kind: 'skeleton' }), enemy('bow', { kind: 'archer' }), enemy('bull', { kind: 'brute' }), hero('ann'));
    const sounds = (id, prev, next) => gameObjects[id].changeSounds({ sw: prev }, { sw: next });
    assert.deepEqual(['bones', 'bow', 'bull', 'ann'].map(id => sounds(id, 'windup', id === 'bull' ? 'strike' : 'recovery')),
        [['swing'], ['shot'], ['swing'], ['swing']]);
    assert.deepEqual(sounds('bull', 'strike', 'recovery'), []);
    assert.deepEqual(sounds('bow', 'windup', ''), [], 'not when it dies');
});

test('a bolt is drawn over the actors, pointing where it flies, and moves on between updates', (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    const bolt = { id: 'bolt-1', objectType: 'bolt', x: 1000, y: 700, dx: 0, dy: 320, dir: Math.PI / 2, rad: 5 };
    const manager = questWith(hero('ann'), bolt);
    now += 100;
    const plain = drawnBy(manager, now).filter(({ name }) => name === 'arc');
    assert.deepEqual(plain.map(({ x, y }) => [x, y]), [[400, 300], [400, 332]]);

    ['quest', 'tiles'].forEach(sheet => { sprites.images[sheet] = { sheet }; });
    const { ctx } = new FakeCanvas();
    manager.gameObjects['bolt-1'].render(ctx, now);
    const [{ args, x, y }] = ctx.drawn;
    assert.deepEqual(args.slice(1, 3), [FRAMES.bolt.x, FRAMES.bolt.y]);
    // Its tail is behind it, and half of its height to the side
    assert.deepEqual([x, y].map(Math.round), [1000 + FRAMES.bolt.h, 732 + 5 - FRAMES.bolt.w * ART_SCALE]);

    manager.handleGameStateUpdate({ seq: 2, objectStates: { 'bolt-1': null }, events: [{ type: 'object_destroyed', data: { objectID: 'bolt-1' } }] });
    assert.ok(!('bolt-1' in manager.gameObjects));
});

test('while it strikes, a hero is drawn as the server says and not as its player points', () => {
    const { gameObjects: { ann } } = questWith(hero('ann', { dir: 1 }));
    ann.setClientState(2, 'dir');
    assert.equal(ann.direction(), 2);
    ann.setServerState({ ...ann.serverState, sw: 'windup' });
    assert.equal(ann.direction(), 1);
});

test('seen from above, a rock shows its front where open ground is below it, with a shadow', () => {
    const framesAt = (tiles, row) => tiles.filter(tile => tile.row === row).map(({ frame }) => frame);
    const cells = [3, 4, 5].flatMap(column => [[column, 7], [column, 8]]);
    const tiles = tileCells(cells, 'vale');
    assert.ok(framesAt(tiles, 7).every(frame => /^valeFill/.test(frame)) && framesAt(tiles, 7).length === 3);
    assert.ok(framesAt(tiles, 8).every(frame => /^valeTop/.test(frame)) && framesAt(tiles, 8).length === 3);
    assert.deepEqual(framesAt(tiles, 9), ['valeHang', 'valeHang', 'valeHang']);
});

test('the ground repeats at its own size over a large world, and the sky of a room is stretched', () => {
    sprites.images = { [backdropSheet('vale')]: {}, [backdropSheet('meadow')]: {} };
    const draws = (theme) => {
        const { ctx } = new FakeCanvas();
        drawBackdrop(ctx, theme, 2000, 1500);
        return ctx.drawn.map(({ args }) => args.slice(1));
    };
    assert.deepEqual(draws('meadow'), [[0, 0, 2000, 1500]]);
    const ground = draws('vale');
    assert.equal(ground.length, 9);
    assert.ok(ground.every(([x, y, w, h]) => x % 800 === 0 && y % 600 === 0 && w === 400 * ART_SCALE && h === 300 * ART_SCALE));
});

// The game client in a room of the quest, with its hero in the middle of the world
const questGame = async (t) => {
    const input = await loadGameWithInput(t);
    const { game } = input;
    const messageOf = (type, payload) => game.handleMessage({ data: JSON.stringify({ type, payload }) });
    const rejoin = (extra) => messageOf('RejoinGameResponse', { success: true, playerId: PLAYER_ID, mapTheme: 'vale', ...extra });
    rejoin({ game: 'quest', mapSizeX: 2000, mapSizeY: 1500 });
    messageOf('GameState', { seq: 1, fullUpdate: true, objectStates: byId(hero(PLAYER_ID)) });
    game.gameStateManager.updateCamera(performance.now());
    return { ...input, rejoin };
};

test('a click goes to the place in the world that the canvas shows there', async (t) => {
    const { game } = await questGame(t);
    assert.deepEqual(game.toGameCoordinates({ clientX: 0, clientY: 0 }), { x: 600, y: 400 });
    assert.deepEqual(game.toGameCoordinates({ clientX: 500, clientY: 300 }), { x: 1100, y: 700 });
});

test('after a dropped connection all four walk keys that are held go out again', async (t) => {
    const { game, press, rejoin } = await questGame(t);
    ['w', 'd', ' '].forEach(key => press(key));
    const before = game.socket.sent.length;
    rejoin({ game: 'quest' });
    const again = () => game.socket.sent.slice(before).filter(({ type }) => type === 'Key').map(({ payload }) => payload.key);
    assert.deepEqual(again(), ['W', 'D']);
    rejoin({ game: 'archery' });
    assert.deepEqual(again(), ['W', 'D', 'D'], 'the archery walks with A and D only');
});

test('the trigger of a controller strikes along the aim', async (t) => {
    const { game, padFrame } = await questGame(t);
    padFrame({});
    padFrame({ axes: { 2: 1 }, buttons: { 7: 1 } });
    const click = game.socket.sent.find(({ type, payload }) => type === 'Click' && payload.isDown);
    assert.deepEqual(click?.payload, { x: 1000 + Constants.PAD_RETICLE_DISTANCE_PX, y: 700, isDown: true, button: 0 });
});
