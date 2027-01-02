import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { beforeEach, test } from 'node:test';

import { ACTOR_FRAMES } from '../public/ActorFrames.js';
import { Animation } from '../public/Animation.js';
import { drawBackdrop } from '../public/BlockLayer.js';
import { Camera, groundOval, project, projectedLength, unprojectAngle } from '../public/Camera.js';
import { CLIPS } from '../public/Clips.js';
import { Constants } from '../public/Constants.js';
import { EQUIPMENT } from '../public/Equipment.js';
import { GameStateManager } from '../public/GameStateManager.js';
import { RENDERERS } from '../public/game_objects/registry.js';
import { ENEMY_LOOKS, FACINGS, facingOf } from '../public/game_objects/ActorGameObject.js';
import { weaponsOf } from '../public/Inventory.js';
import { ACTIVE_PER_POINT, ATTRIBUTES, damageOf, heroSheet, LAST_LEVEL, levelShare, levelStart, POINTS_PER_LEVEL, rangeText, SKILL_POINTS_PER_LEVEL, SKILL_TREES, XP_FACTOR } from '../public/Progression.js';
import { SOUNDS } from '../public/Sounds.js';
import { DEFAULT_WEAPON, HERO_RADIUS_PX, MELEE_SWEEP, REST_RAD, weaponAngle, WEAPONS } from '../public/Weapons.js';
import { ROOM_THEMES } from '../public/RoomThemes.js';
import { ACTOR_POSES, backdropSheet, FRAMES, SHEETS, sprites } from '../public/Sprites.js';
import actorArt from '../scripts/hero.js';
import poses from '../scripts/poses.js';
import { actorFrameAt, loadHeroSheets } from './actor-frames.mjs';
import { assertNear, FakeCanvas, fakeClock, installFakeBrowser, playInWindow, shownAt } from './fake-browser.mjs';
import { aimStick, loadGameWithInput, overPlace, PLAYER_ID } from './fake-game.mjs';
import { brightness, readSprites, rgbOf } from './png.mjs';

installFakeBrowser();
beforeEach(() => { sprites.images = {}; });

const actor = (objectType, id, state) => ({
    id, objectType, name: id, x: 1000, y: 700, dx: 0, dy: 0, dir: 0, rad: 14, h: 100, mh: 100, dead: false, sw: '', ...state,
});
const hero = (id, state) => actor('hero', id, { act: '', st: 100, mst: 100, mp: 100, mmp: 100, kills: 0, cp: '', lvl: 1, xp: 0, ...state });
const enemy = (id, state) => actor('enemy', id, state);
const fire = (id, x, y) => ({ id, objectType: 'checkpoint', x, y });
const item = (id, state) => ({ id, objectType: 'item', kind: 'bow', x: 1000, y: 700, own: '', ...state });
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
const drawnBy = (manager, now = performance.now(), simMs = null) => {
    const { ctx } = new FakeCanvas(800, 600);
    manager.render(ctx, now, simMs);
    return ctx.drawn;
};
// What of its layers a hero draws, in order (see actorFrameAt())
const heroDrawn = (shown, now) => {
    const { ctx } = new FakeCanvas();
    shown.render(ctx, now);
    return ctx.drawn.filter(({ name }) => name === 'drawImage').map(({ args: [image, x, y] }) => actorFrameAt(image.sheet, x, y)).filter(Boolean);
};
const textsOf = (manager) => drawnBy(manager).filter(({ name }) => name === 'fillText').map(({ args }) => args[0]);

test('the camera shows a point in the middle, also at the edges of the world', () => {
    const camera = new Camera();
    for (const [x, y] of [[1000, 700], [10, 20], [1990, 1490], [0, 1500]]) {
        camera.lookAt(x, y, [800, 600]);
        const shown = camera.toCanvas({ x, y });
        assert.ok(Math.abs(shown.x - 400) <= 0.5 && Math.abs(shown.y - 300) <= 0.5, `${x}, ${y} at ${shown.x}, ${shown.y}`);
    }
});

test('a hero is drawn in the middle of the canvas, and others next to it', () => {
    const circles = drawnBy(questWith(hero('ann'), enemy('bones', { x: 1100, y: 650 }))).filter(({ name }) => name === 'arc');
    // The body is over the place, and the one that is further south-east is over the other
    const over = Constants.BODY_HEIGHT_PX;
    assert.deepEqual(circles.map(({ x, y }) => [x, y].map(Math.round)), [[400, 300 - over], [505, Math.round(317.5 - over)]]);
});

test('a passage is drawn where it is, with its light under the heroes and the name of the zone behind it over them', () => {
    const passage = { id: 'passage-moor', objectType: 'passage', x: 1010, y: 690, name: 'The Moor' };
    const drawn = drawnBy(questWith(hero('ann'), passage));
    const light = drawn.findIndex(({ name, x, y }) => name === 'ellipse' && Math.round(x) === 414 && Math.round(y) === 300);
    const label = drawn.findIndex(({ name, args }) => name === 'fillText' && args[0] === 'The Moor');
    const circle = drawn.findIndex(({ name }) => name === 'arc');
    assert.ok(light >= 0 && light < circle && circle < label, `light ${light}, hero ${circle}, label ${label}`);
    const [, , halfWidth, halfHeight] = drawn[light].args;
    assert.ok(Math.abs(halfWidth - 2 * halfHeight) < 1e-9, 'it lies flat on the ground');
    assert.equal(Constants.PASSAGE_RADIUS_PX, 24, 'PassageTouchPx in backend/pkg/quest/constants.go');
});

const gateState = (left, right, open = false) => ({
    id: 'gate-1', objectType: 'gate', x: (left + right) / 2, y: 670, lever: { X: 1050, Y: 720 }, open,
    pts: [[left, 660], [right, 660], [right, 680], [left, 680]].map(([X, Y]) => ({ X, Y })),
});
const isBar = ({ name, fillStyle, args }) => name === 'fillRect' && fillStyle === Constants.GATE_BAR_COLOR && args[3] === Constants.GATE_HEIGHT_PX;

test('a closed gate stands with bars and an open one without, each with its posts and its lever', () => {
    const look = (open) => {
        const manager = questWith(hero('ann'), gateState(970, 1030, open));
        const drawn = drawnBy(manager);
        const knobs = drawn.filter(({ name, args }) => name === 'fillRect' && args[2] === 8 && args[3] === 8).map(({ fillStyle }) => fillStyle);
        // The foot of each bar is on the line in the middle of the gate
        const feet = drawn.filter(isBar).map(({ x, y, args: [, , width, height] }) => (
            manager.camera.toWorld({ x: x + width / 2, y: y + height })));
        const posts = drawn.filter(({ name, fillStyle, args }) => name === 'fillRect' && fillStyle === Constants.GATE_FRAME_COLOR && args[3] > args[2]);
        return { feet: feet.map(({ x, y }) => [x, y].map(Math.round)), posts: posts.length, knobs };
    };
    assert.deepEqual(look(false), { feet: [975, 985, 995, 1005, 1015, 1025].map(x => [x, 670]), posts: 2, knobs: [Constants.LEVER_CLOSED_COLOR] });
    assert.deepEqual(look(true), { feet: [], posts: 2, knobs: [Constants.LEVER_OPEN_COLOR] });
});

// AC3.4: such a gate opens as a boss falls, and the server sends no lever of it
test('a gate without a lever stands closed and open like any other, with its posts only', () => {
    for (const [open, bars] of [[false, 6], [true, 0]]) {
        const { lever, ...gate } = gateState(970, 1030, open);
        const manager = questWith(hero('ann'), gate);
        const drawn = drawnBy(manager);
        assert.equal(drawn.filter(isBar).length, bars, `open: ${open}`);
        assert.equal(manager.wallPolygons().length, open ? 0 : 1, `open: ${open}`);
        const ofFrame = drawn.filter(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.GATE_FRAME_COLOR);
        assert.equal(ofFrame.length, 2, 'the posts, and no foot of a lever');
        assert.ok(!drawn.some(({ fillStyle }) => [Constants.LEVER_CLOSED_COLOR, Constants.LEVER_OPEN_COLOR].includes(fillStyle)));
    }
});

test('a hero is in front of a long gate on its south side and behind it on its north side, at both ends', () => {
    for (const x of [910, 1090]) {
        for (const [y, isInFront] of [[694, true], [646, false]]) {
            const drawn = drawnBy(questWith(hero('ann', { x, y }), gateState(900, 1100)));
            const body = drawn.findIndex(({ name }) => name === 'arc');
            // The bars that share a part of the screen with the hero in its middle
            const bars = drawn.map((entry, i) => ({ ...entry, i })).filter(entry => isBar(entry) && Math.abs(entry.x + entry.args[2] / 2 - 400) < 14);
            assert.ok(bars.length > 0, `${bars.length} bars`);
            bars.forEach(({ i }) => assert.equal(i < body, isInFront, `the hero at ${x}, ${y}`));
        }
    }
});

test('a wall in front of a lever gets see-through', (t) => {
    const clock = fakeClock(t);
    const wall = { id: 'wall', objectType: 'block', pts: [[1000, 740], [1100, 740], [1100, 760], [1000, 760]].map(([X, Y]) => ({ X, Y })) };
    const alphaWith = (...states) => {
        const manager = questWith(hero('ann', { x: 1300, y: 900 }), wall, ...states);
        for (let i = 0; i < 2; i++, clock.now += 1000) drawnBy(manager, clock.now);
        return Math.min(...manager.walls.pieces.map(({ alpha }) => alpha));
    };
    assert.equal(alphaWith(), 1);
    assert.equal(alphaWith(gateState(970, 1030)), Constants.WALL_FADED_ALPHA);
});

test('a spectator sees what is around the first living hero', () => {
    const manager = questWith(hero('bob', { dead: true, x: 1500 }), enemy('bones', { x: 300 }), hero('cat', { x: 1200 }));
    drawnBy(manager);
    assert.deepEqual(shownAt(manager, 1200, 700), { x: 400, y: 300 });
});

test('a spectator sees the middle of the world until there is a hero, and stays where the last one was', () => {
    const manager = questWith(enemy('bones'));
    const middle = { x: manager.worldSizeX / 2, y: manager.worldSizeY / 2 };
    drawnBy(manager);
    // The camera is at a whole pixel
    const { x, y } = shownAt(manager, middle.x, middle.y);
    assert.ok(Math.abs(x - 400) <= 0.5 && Math.abs(y - 300) <= 0.5, `${x}, ${y}`);
    manager.handleGameStateUpdate({ seq: 2, objectStates: { bob: hero('bob', { x: 1200 }) } });
    drawnBy(manager);
    manager.handleGameStateUpdate({ seq: 3, objectStates: { bob: null } });
    drawnBy(manager);
    assert.deepEqual(shownAt(manager, 1200, 700), { x: 400, y: 300 });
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

test('a taunt shows a ring as far as it goes, and a mark for a second over each enemy that it reaches', (t) => {
    const clock = fakeClock(t);
    const ringOf = (state) => {
        const manager = questWith(hero('ann', { wpn: 'sword', attrs: 'con:10', ...state }));
        // The shadow of the hero is an oval too
        const [shadowWidth] = groundOval(14);
        return drawnBy(manager, clock.now).filter(({ name, args }) => name === 'ellipse' && args[2] !== shadowWidth).map(({ args, alpha }) => [args.slice(0, 4).map(Math.round), alpha]);
    };
    const { x, y } = project({ x: 1000, y: 700 });
    const ring = [x, y, ...groundOval(280)].map(Math.round);
    assert.deepEqual(ringOf({ sw: 'windup', atk: 'challenge' }), [[ring, Constants.HERO_TAUNT_WINDUP_ALPHA]]);
    assert.deepEqual(ringOf({ sw: 'recovery', atk: 'challenge' }), [[ring, 1]]);
    for (const state of [{}, { sw: 'windup', atk: '' }, { sw: 'windup', atk: 'bash' }]) assert.deepEqual(ringOf(state), []);

    // It fades over the recovery
    const { ann } = questWith(hero('ann', { wpn: 'sword', attrs: 'con:10', sw: 'recovery', atk: 'challenge', endMs: 1400, partMs: 400 })).gameObjects;
    const alphaAt = (simMs) => {
        const { ctx } = new FakeCanvas();
        ann.animate(simMs, simMs);
        ann.renderGround(ctx, simMs);
        return ctx.drawn.filter(({ name }) => name === 'ellipse').at(-1).alpha;
    };
    assert.deepEqual([1000, 1200, 1400].map(alphaAt), [1, 0.5, 0]);

    const manager = questWith(hero('ann'), enemy('bones'), enemy('other', { x: 1100 }));
    const marks = () => drawnBy(manager, clock.now).filter(({ name, args }) => name === 'fillText' && args[0] === Constants.ENEMY_TAUNTED_TEXT).length;
    assert.equal(marks(), 0);
    const taunted = (objectID) => ({ type: 'actor_taunted', data: { objectID, attackerID: 'ann', x: 1, y: 1 } });
    const errors = t.mock.method(console, 'error', () => {});
    manager.handleGameStateUpdate({ seq: 2, objectStates: {}, events: [taunted('bones'), taunted('far away')] });
    assert.equal(marks(), 1);
    clock.now += Constants.ENEMY_TAUNTED_MS - 1;
    assert.equal(marks(), 1);
    clock.now += 1;
    assert.equal(marks(), 0);
    assert.equal(errors.mock.callCount(), 0);
});

test('a player sees the health and kills of its hero, and that it is dead', () => {
    const shown = textsOf(questWith(hero('ann', { h: 35, kills: 2 })));
    assert.ok(shown.includes('Health: 35') && shown.includes('Kills: 2') && !shown.includes(Constants.HUD_DEAD_TEXT), String(shown));
    assert.ok(textsOf(questWith(hero('ann', { h: 0, dead: true }))).includes(Constants.HUD_DEAD_TEXT));
    assert.ok(!textsOf(questWith(hero('bob'))).some(text => text.startsWith('Health')), 'not a spectator');
});

// The bars of the HUD, as [colour, width] by their order, with their background
const barsOf = (manager, timestamp = 0) => drawnBy(manager, timestamp)
    .filter(({ name, args }) => name === 'fillRect' && args[3] === Constants.HUD_BAR_HEIGHT_PX)
    .map(({ fillStyle, args }) => [fillStyle, args[2]]);

// What the game draws in a window, with where it is and how large in CSS pixels
const drawnInWindow = async (size, states, pixelRatio = 1) => {
    const { default: game } = await import('../public/GameModule.js');
    const { frame } = playInWindow(game, size, states, { pixelRatio });
    const css = (drawn) => ({ ...drawn, x: drawn.x / pixelRatio, y: drawn.y / pixelRatio, scale: drawn.scale / pixelRatio });
    return frame().map(css);
};

test('AC2.1: the HUD keeps its size in small windows, and grows in large ones with its distance from the edges', async () => {
    for (const [size, pixelRatio, width, margin] of [
        [[1280, 720], 1, 210, 10], [[1024, 576], 1, 210, 10], [[1920, 1080], 1, 315, 15], [[1920, 1080], 2, 315, 15],
    ]) {
        const drawn = await drawnInWindow(size, [hero('ann')], pixelRatio);
        const health = drawn.findIndex(({ name, args }) => name === 'fillText' && String(args[0]).startsWith('Health'));
        // The box is the first and widest of what is drawn for the HUD
        const box = drawn.slice(0, health).findLast(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.HUD_BG_COLOR);
        const [, , boxWidth, boxHeight] = box.args;
        assertNear(boxWidth * box.scale, width, `width at ${size}`);
        assertNear(box.x, margin, `left at ${size}`);
        assertNear(size[1] - (box.y + boxHeight * box.scale), margin, `bottom at ${size}`);
    }
});

test('AC2.2: the name over a hero has the size of the overlay, in the middle over its health bar', async () => {
    for (const [size, pixelRatio, height] of [[[1280, 720], 1, 16], [[1920, 1080], 1, 24], [[1920, 1080], 1.5, 24]]) {
        const drawn = await drawnInWindow(size, [hero('ann')], pixelRatio);
        const at = drawn.findIndex(({ name, args }) => name === 'fillText' && args[0] === 'ann');
        const name = drawn[at];
        assertNear(parseInt(name.font, 10) * name.scale, height, `height at ${size}`);
        const bar = drawn.slice(0, at).findLast(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.HEALTH_BAR_BG_COLOR);
        assertNear(name.x, bar.x + bar.args[2] * bar.scale / 2, `middle at ${size}`);
        assert.ok(name.y < bar.y && bar.y - name.y < 16, `${name.y} is just over ${bar.y}`);
        // The bar grows with the hero
        assertNear(bar.scale, size[0] / 800, `bar at ${size}`);
    }
});

test('the texts at an item, at a fire and at a passage have the size of the overlay, at their places in the world', async () => {
    for (const [size, scale] of [[[1280, 720], 1], [[1920, 1080], 1.5]]) {
        const world = size[0] / 800;
        const passage = { id: 'passage-moor', objectType: 'passage', x: 1010, y: 690, name: 'The Moor' };
        const drawn = await drawnInWindow(size, [hero('ann', { fires: 'camp,hall' }), item('bow', { x: 1020, y: 710 }), fire('camp', 1005, 720), passage]);
        for (const [text, [east, south], below] of [['E: Bow', [20, 10], Constants.ITEM_PROMPT_OFFSET_PX],
            ['T to travel', [5, 20], Constants.FIRE_PROMPT_OFFSET_PX], ['The Moor', [10, -10], -34]]) {
            const { x, y, scale: shown } = drawn.find(({ name, args }) => name === 'fillText' && args[0] === text);
            assertNear(shown, scale, text);
            const { x: offX, y: offGround } = project({ x: east, y: south });
            const offY = offGround + below;
            // Within the pixel that the camera is rounded to
            assert.ok(Math.abs(x - (size[0] / 2 + offX * world)) <= 1 && Math.abs(y - (size[1] / 2 + offY * world)) <= 1, `${text} at ${x}, ${y}`);
        }
    }
});

test('a player sees the stamina and the mana of its hero in bars, which flash for a moment when there is too little', () => {
    const full = Constants.HUD_BAR_WIDTH_PX;
    const health = [[Constants.HEALTH_BAR_BG_COLOR, full], [Constants.HERO_HEALTH_COLOR, full]];
    const stamina = (width, background = Constants.HEALTH_BAR_BG_COLOR) => [[background, full], [Constants.HERO_STAMINA_COLOR, width]];
    const mana = (width, background = Constants.HEALTH_BAR_BG_COLOR) => [[background, full], [Constants.HERO_MANA_COLOR, width]];
    assert.deepEqual(barsOf(questWith(hero('ann'))), [...health, ...stamina(full), ...mana(full)]);
    assert.deepEqual(barsOf(questWith(hero('ann', { st: 25, mp: 60, mmp: 120 }))), [...health, ...stamina(full / 4), ...mana(full / 2)]);

    const manager = questWith(hero('ann', { st: 0 }));
    manager.gameObjects.ann.flashStamina(1000);
    assert.deepEqual(barsOf(manager, 1000), [...health, ...stamina(0, Constants.HUD_BAR_FLASH_COLOR), ...mana(full)]);
    manager.gameObjects.ann.flashMana(1000 + Constants.HUD_BAR_FLASH_MS);
    assert.deepEqual(barsOf(manager, 1000 + Constants.HUD_BAR_FLASH_MS), [...health, ...stamina(0), ...mana(full, Constants.HUD_BAR_FLASH_COLOR)]);
    assert.deepEqual(barsOf(manager, 1000 + 2 * Constants.HUD_BAR_FLASH_MS), [...health, ...stamina(0), ...mana(full)]);
});

test('AC1.6: a player sees its level, and in a bar the way to the next, which is empty at its start and full at level 20', () => {
    const full = Constants.HUD_BAR_WIDTH_PX;
    for (const [lvl, xp, share] of [
        [1, 0, 0], [1, 10, 0.25], [1, 39, 39 / 40], [2, 40, 0], [2, 100, 0.5], [3, 160, 0], [19, 45600, 0], [20, 53200, 1],
    ]) {
        const manager = questWith(hero('ann', { lvl, xp }));
        const bars = drawnBy(manager).filter(({ name, fillStyle }) => name === 'fillRect' && fillStyle === Constants.HERO_XP_COLOR);
        assert.deepEqual(bars.map(({ args }) => args[3]), [Constants.HUD_XP_BAR_HEIGHT_PX]);
        assert.ok(Math.abs(bars[0].args[2] - full * share) < 1e-9, `level ${lvl} with ${xp}: ${bars[0].args[2]} px of ${full}`);
        assert.ok(textsOf(manager).includes(`Level ${lvl}`));
    }
});

// AC2.1 of the active skills and of the slots
test('beside its health a player sees the skills in its slots with their keys, dimmed without the weapon or stamina, and the seconds of a cooldown', () => {
    const slots = (state, simMs = 10_000) => {
        const manager = questWith(hero('ann', { wpn: 'sword', ...state }));
        const { ctx } = new FakeCanvas(800, 600);
        manager.render(ctx, performance.now(), simMs);
        const shown = ctx.drawn.filter(({ name }) => name === 'fillText').map(({ args, alpha }) => [args[0], alpha]);
        return shown.slice(shown.findIndex(([text]) => text === '1')).map(([text, alpha]) => (alpha < 1 ? `(${text})` : text)).join(' ');
    };
    assert.equal(slots({}), '(1) (2) (3) (4)');
    const skills = 'bash:1,heavy:2';
    assert.equal(slots({ skills }), '(1) (2) (3) (4)');
    assert.equal(slots({ skills, bar: ',heavy,,bash' }), '(1) (2) (Heavy Shot) (3) 4 Bash');
    assert.equal(slots({ bar: 'challenge,leap,,' }), '1 Challenge (2) (leap) (3) (4)', 'with a skill that the page does not know');
    assert.equal(slots({ bar: 'challenge,,,', wpn: 'bow', cd: 'challenge:40000' }), '(1) (Challenge) 30 s (2) (3) (4)');
    const bar = 'bash,,heavy,';
    assert.equal(slots({ skills, bar }), '1 Bash (2) (3) (Heavy Shot) (4)');
    assert.equal(slots({ skills, bar, wpn: 'bow' }), '(1) (Bash) (2) 3 Heavy Shot (4)');
    assert.equal(slots({ skills, bar, st: 0 }), '(1) (Bash) (2) (3) (Heavy Shot) (4)');
    assert.equal(slots({ skills, bar, cd: 'bash:13900' }), '(1) (Bash) 4 s (2) (3) (Heavy Shot) (4)');
    // A spell works with any weapon and without stamina, but not with too little mana
    const spells = { skills: 'firebolt:1,fireball:1', bar: 'firebolt,fireball,,' };
    for (const wpn of ['sword', 'bow']) assert.equal(slots({ ...spells, wpn, st: 0, mp: 25 }), '1 Firebolt 2 Fireball (3) (4)');
    assert.equal(slots({ ...spells, mp: 24 }), '1 Firebolt (2) (Fireball) (3) (4)');
    assert.equal(slots({ ...spells, mp: 24, attrs: 'int:20' }), '1 Firebolt 2 Fireball (3) (4)');
    assert.equal(slots({ ...spells, mp: 11 }), '(1) (Firebolt) (2) (Fireball) (3) (4)');
    // The time goes on without a new state
    assert.equal(slots({ skills, bar, cd: 'bash:13900' }, 13_899), '(1) (Bash) 1 s (2) (3) (Heavy Shot) (4)');
    assert.equal(slots({ skills, bar, cd: 'bash:13900' }, 13_900), '1 Bash (2) (3) (Heavy Shot) (4)');
});

// no e2e because test/e2e/skills.spec.js shows the seconds on the same path
test('AC3.1: a shade over the slot of a skill shrinks from full to nothing in its cooldown, and then the slot flashes once', () => {
    const { HUD_SKILL_SHADE_COLOR: shadeColor, HUD_SKILL_READY_COLOR: readyColor, HUD_SKILL_WIDTH_PX: slotWidth, HUD_SKILL_HEIGHT_PX: slotHeight } = Constants;
    for (const lengthMs of [4000, 2860]) {
        const timesOf = (cooldownMs) => `sword:140:260,sword+bash:300:400:${cooldownMs},longsword+bash:400:600:${cooldownMs}`;
        const state = { wpn: 'sword', skills: 'bash:1,heavy:1', bar: 'heavy,bash,,', times: timesOf(lengthMs), cd: '' };
        const manager = questWith(hero('ann', state));
        let seq = 1;
        const update = (changes) => manager.handleGameStateUpdate({ seq: ++seq, objectStates: byId(hero('ann', { ...state, ...changes })) });
        // How high the shade is in shares of the slot, and whether it flashes, some ms after the start of the cooldown. The clock of
        // the page shows another time than the sim clock
        const shown = (ms) => {
            const { ctx } = new FakeCanvas(800, 600);
            manager.render(ctx, 70_000 + ms, 10_000 + ms);
            const boxes = (color) => ctx.drawn.filter(({ name, fillStyle }) => name === 'fillRect' && fillStyle === color).map(({ args }) => args);
            const [shades, flashes] = [boxes(shadeColor), boxes(readyColor)];
            assert.ok(shades.length + flashes.length <= 1);
            const slots = boxes(Constants.HUD_BG_COLOR).filter(([, , width, height]) => width === slotWidth && height === slotHeight);
            for (const [x, y, width, height] of [...shades, ...flashes]) {
                assert.deepEqual([x, width], [slots[1][0], slotWidth], 'in the slot of Bash');
                assertNear(y + height, slots[1][1] + slotHeight, 'it stands on the lower edge');
            }
            return [shades.length ? shades[0][3] / slotHeight : 0, flashes.length > 0];
        };
        const shadeIs = (ms, share, isFlashing = false) => {
            const [height, flashes] = shown(ms);
            assertNear(height, share, `the shade of ${lengthMs} ms after ${ms}`);
            assert.equal(flashes, isFlashing, `after ${ms} of ${lengthMs} ms`);
        };
        shadeIs(-20, 0);
        const cd = `bash:${10_000 + lengthMs}`;
        update({ cd });
        shadeIs(0, 1);
        shadeIs(lengthMs / 4, 0.75);
        // More Strength in between counts for the next cooldown
        update({ cd, attrs: 'str:10', times: timesOf(lengthMs * 0.9) });
        shadeIs(lengthMs / 4 + 1, 0.75 - 1 / lengthMs);
        shadeIs(lengthMs / 2, 0.5);
        shadeIs(lengthMs - 1, 1 / lengthMs);
        // No state comes for a hero that stands still
        shadeIs(lengthMs, 0, true);
        shadeIs(lengthMs + 199, 0, true);
        shadeIs(lengthMs + 200, 0);
        update({ cd, attrs: 'str:10', times: timesOf(lengthMs * 0.9), kills: 1 });
        shadeIs(lengthMs + 220, 0);
        shadeIs(lengthMs + 5000, 0);
        // The next one has its new length, and flashes too, also if the state leaves it out before a frame has shown its end
        const nextMs = 10_000;
        update({ times: timesOf(lengthMs * 0.9), cd: `bash:${20_000 + lengthMs * 0.9}` });
        shadeIs(nextMs, 1);
        shadeIs(nextMs + lengthMs * 0.45, 0.5);
        update({ times: timesOf(lengthMs * 0.9), cd: '' });
        shadeIs(nextMs + lengthMs * 0.9 + 5, 0, true);
        shadeIs(nextMs + lengthMs * 0.9 + 205, 0);
        // A reset takes one back: then nothing gets ready
        update({ cd: 'bash:42000' });
        shadeIs(30_500, 1500 / lengthMs);
        update({ cd: '' });
        shadeIs(30_600, 0);
        shadeIs(32_100, 0);

        // After a rejoin it has the length of now, and is never more than full. One that was over does not flash
        for (const [cooldownMs, share] of [[lengthMs, 0.75], [lengthMs / 2, 1], [lengthMs * 1.5, 0.5]]) {
            const rejoined = questWith(hero('ann', { ...state, cd, times: timesOf(cooldownMs) }));
            manager.gameObjects = rejoined.gameObjects;
            shadeIs(lengthMs / 4, share);
        }
        manager.gameObjects = questWith(hero('ann', { ...state, cd })).gameObjects;
        shadeIs(lengthMs + 50, 0);
    }
});

test('the texts of the skills and of a boss stand out from the ground and the walls, also of a skill that is dimmed', () => {
    const luminance = (color) => {
        const [red, green, blue] = color.map(part => part / 255).map(part => (part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4));
        return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
    };
    const over = (color, behind, alpha) => color.map((part, i) => part * alpha + behind[i] * (1 - alpha));
    const colors = [SHEETS.tiles, ...Object.keys(ROOM_THEMES).map(theme => SHEETS[backdropSheet(theme)])].flatMap((file) => {
        const { width, height, at } = readSprites(file);
        return Array.from({ length: width * height }, (_, i) => at(i % width, Math.floor(i / width))).filter(([, , , alpha]) => alpha);
    });
    const brightest = colors.reduce((best, color) => (luminance(color) > luminance(best) ? color : best));
    const [, r, g, b, alpha] = Constants.HUD_BG_COLOR.match(/^rgba\((\d+), (\d+), (\d+), ([\d.]+)\)$/).map(Number);
    const box = over([r, g, b], brightest, alpha);
    // A skill in its cooldown is over a shade too
    const [, red, green, blue, shadeAlpha] = Constants.HUD_SKILL_SHADE_COLOR.match(/^rgba\((\d+), (\d+), (\d+), ([\d.]+)\)$/).map(Number);
    const shaded = over([red, green, blue], box, shadeAlpha);
    const warden = enemy('boss', { kind: 'warden', name: 'The Warden', atk: '', eng: true, h: 640, mh: 1000, rad: 26 });
    const manager = questWith(hero('ann', { wpn: 'sword', skills: 'bash:1,heavy:2', bar: 'bash,,heavy,', cd: 'bash:13900' }), warden);
    const { ctx } = new FakeCanvas(800, 600);
    manager.render(ctx, performance.now(), 10_000);
    for (const [text, behind] of [['Bash', box], ['Heavy Shot', box], ['2', box], ['4 s', box], ['The Warden', box], ['640 / 1000', box], ['Bash', shaded], ['4 s', shaded]]) {
        const { fillStyle, alpha: shown } = ctx.drawn.find(({ name, args }) => name === 'fillText' && args[0] === text);
        const contrast = (luminance(over(rgbOf(fillStyle), behind, shown)) + 0.05) / (luminance(behind) + 0.05);
        assert.ok(contrast >= 4.5, `${text}: ${contrast}`);
    }
});

test('AC1.6: a new level plays its sound once, and a rejoin, a hero that comes into view and a reset none', (t) => {
    const manager = questWith(hero('ann', { lvl: 2, xp: 50 }));
    const played = t.mock.method(manager.sounds, 'play', () => {});
    const names = () => played.mock.calls.map(({ arguments: [name, isOwn] }) => [name, isOwn]);
    const update = (seq, fullUpdate, ...states) => manager.handleGameStateUpdate({ seq, fullUpdate, objectStates: byId(...states) });
    update(2, false, hero('ann', { lvl: 2, xp: 90 }));
    update(3, true, hero('ann', { lvl: 2, xp: 90 }), hero('bob', { lvl: 7, xp: 2300 }));
    assert.deepEqual(names(), [], 'more experience, a full update and a hero that comes into view');
    // Two levels at once are one sound, and that of another hero is heard only by its own player
    for (const seq of [4, 5]) update(seq, false, hero('ann', { lvl: 4, xp: 400 }), hero('bob', { lvl: 8, xp: 3400 }));
    assert.deepEqual(names(), [['level', true]]);
    update(6, false, hero('ann'));
    // A page that joins again, or comes into another zone, has a new hero
    manager.handleGameStateUpdate({ seq: 7, fullUpdate: true, objectStates: byId(hero('bob')) });
    update(8, true, hero('ann', { lvl: 4, xp: 400 }));
    assert.deepEqual(names(), [['level', true]]);
});

test('the client has the numbers of the levels, the attributes and the skills that the server has', () => {
    const file = new URL('../../backend/pkg/quest/progression.json', import.meta.url);
    const attributes = [...ATTRIBUTES].map(([attribute, numbers]) => ({ attribute, ...numbers }));
    // The page needs no numbers of the mana of its own: it gets what is there and how much is full
    const { mana, ...known } = JSON.parse(readFileSync(file, 'utf8'));
    assert.ok(mana.max > 0);
    assert.deepEqual({ lastLevel: LAST_LEVEL, xpFactor: XP_FACTOR, pointsPerLevel: POINTS_PER_LEVEL, skillPointsPerLevel: SKILL_POINTS_PER_LEVEL, attributes, activePerPoint: ACTIVE_PER_POINT, skillTrees: SKILL_TREES }, known);
    assert.deepEqual([1, 2, 3, 4, 6, 10, 20].map(levelStart), [0, 40, 160, 400, 1400, 6600, 53200]);
    assert.equal(levelShare(2, 100), 0.5);
});

test('a hero that rolls turns once as a ball, to the side where it goes, and then crouches', (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    loadHeroSheets(t);
    const { ann } = questWith(hero('ann')).gameObjects;
    const drawn = () => heroDrawn(ann, now).map(({ layer, clip, direction, frame }) => `${layer} ${clip} ${direction} ${frame}`);
    // Where it goes, and where it looked as it began, which counts while it does not move. East is the first direction
    for (const [dx, dy, dir, direction] of [
        [270, 0, Math.PI, 0], [190, 190, Math.PI, 1], [0, 270, 0, 2], [-190, 190, 0, 3],
        [-270, 0, 0, 4], [-190, -190, 0, 5], [0, -270, Math.PI, 6], [190, -190, Math.PI, 7],
        [0, 0, 0, 0], [0, 0, Math.PI, 4],
    ]) {
        ann.setServerState(hero('ann', { act: '' }));
        ann.setServerState(hero('ann', { act: 'roll', dx, dy, dir, endMs: now + 400, partMs: 400 }));
        // From one turn to the next, and the last until the crouch. No weapon shows
        for (const turn of [0, 1, 2, 3, 4, 5, 6, 7, 7]) {
            ann.animate(now, now);
            assert.deepEqual(drawn(), [`hero roll ${direction} ${turn}`]);
            now += 50;
        }
        ann.setServerState(hero('ann', { act: 'recover', dir, endMs: now + 250, partMs: 250 }));
        for (const [ms, frame] of [[0, 0], [249, 1]]) {
            ann.animate(now + ms, now + ms);
            assert.deepEqual(drawn(), [`hero crouch ${direction} ${frame}`]);
        }
    }
    ann.setServerState(hero('ann'));
    assert.ok(drawn().some(call => call.startsWith('sword')), 'it has its weapon in its hand again');
});

test('the fire where the hero comes back burns, and the others are out', () => {
    ['quest', 'tiles'].forEach(sheet => { sprites.images[sheet] = { sheet }; });
    const drawn = drawnBy(questWith(hero('ann', { cp: 'near' }), fire('near', 900, 700), fire('other', 1100, 700)), 0)
        .filter(({ name, args }) => name === 'drawImage' && args[0].sheet === 'quest').map(({ args }) => args.slice(1, 3));
    const frame = ({ x, y }) => [x, y];
    assert.ok(drawn.some(at => String(at) === String(frame(FRAMES.fireLit0))));
    assert.equal(drawn.filter(at => String(at) === String(frame(FRAMES.fireOut))).length, 1);
});

test('an enemy shows one of eight directions that it looks to, and has a frame for each', () => {
    const shown = (degrees, before) => facingOf(degrees * Math.PI / 180, before);
    // On the ground, from the east on: down to the right, down, and on around
    const looks = ['DownSide', 'Down', 'DownSide flip', 'Side flip', 'UpSide flip', 'Up', 'UpSide', 'Side'];
    looks.forEach((look, i) => {
        for (const off of [-22, 0, 22]) for (const turn of [-360, 0, 360]) {
            const { pose, flip } = FACINGS[shown(i * 45 + off + turn)];
            assert.equal(flip ? `${pose} flip` : pose, look, `${i * 45 + off + turn} degrees`);
        }
    });
    ['skeleton', 'archer', 'brute', 'bruteLow', 'marauder', 'hunter', 'shieldbearer', 'warden', 'wardenLow'].forEach(kind => (
        ACTOR_POSES.forEach(pose => [0, 1].forEach(step => assert.ok(FRAMES[kind + pose + step], kind + pose + step)))));
});

test('between two directions an actor shows one of them, and keeps it while its direction trembles', () => {
    const degrees = count => count * Math.PI / 180;
    for (let i = 0; i < 8; i++) {
        const middle = i * 45 + 22.5;
        assert.ok([i, (i + 1) % 8].includes(facingOf(degrees(middle))), `${middle}`);
        for (const before of [i, (i + 1) % 8]) {
            for (const off of [-2, 1, -1, 2]) assert.equal(facingOf(degrees(middle + off), before), before, `${middle + off} after ${before}`);
        }
        assert.equal(facingOf(degrees(middle + 10), i), (i + 1) % 8, 'a real turn shows');
        assert.equal(facingOf(degrees(middle - 10 - 360), (i + 1) % 8), i, 'also the other way');
    }
    // As it is drawn
    sprites.images = { quest: { sheet: 'quest' } };
    const skeleton = new (RENDERERS.get('enemy'))(enemy('bones', { kind: 'skeleton', dir: degrees(21) }));
    const frames = [21, 24, 21, 24].map((dir) => {
        skeleton.setServerState(enemy('bones', { kind: 'skeleton', dir: degrees(dir) }));
        const { ctx } = new FakeCanvas();
        skeleton.render(ctx, 0);
        return String(ctx.drawn.find(({ name }) => name === 'drawImage').args.slice(1, 3));
    });
    assert.deepEqual(frames, Array(4).fill(String([FRAMES.skeletonDownSide0.x, FRAMES.skeletonDownSide0.y])));
});

test('an enemy that looks away from the viewer hides what it holds, and in the other directions that is in front', (t) => {
    const draw = t.mock.method(sprites, 'draw', () => {});
    sprites.images = { quest: { sheet: 'quest' } };
    const isAway = [false, false, false, false, true, true, true, false]; // clockwise from the east, which is down to the right
    for (const [type, state, body, held] of [
        ['enemy', enemy('guard', { kind: 'shieldbearer', act: 'guard' }), ['shieldbearer'], ['mace', 'shield']],
        ['enemy', enemy('boss', { kind: 'warden', atk: '' }), ['warden'], ['glaive']],
        ['enemy', enemy('guard', { kind: 'shieldbearer' }), ['shieldbearer'], ['mace', 'shieldDown']],
    ]) {
        isAway.forEach((away, i) => {
            draw.mock.resetCalls();
            new (RENDERERS.get(type))({ ...state, dir: i * Math.PI / 4 }).render(new FakeCanvas().ctx, 0);
            const { pose } = FACINGS[i];
            const names = draw.mock.calls.map(({ arguments: [, name] }) => name);
            const figure = body.map(name => `${name}${pose}0`);
            const [first, last] = away ? [held, figure] : [figure, held];
            assert.deepEqual(names.slice(0, first.length).sort(), [...first].sort(), `${body[0]} to ${i * 45} degrees: ${names}`);
            assert.deepEqual(names.slice(first.length).sort(), [...last].sort(), `${body[0]} to ${i * 45} degrees: ${names}`);
        });
    }
});

test('names, the texts at items and passages, and the reticle are light with a dark outline', () => {
    const [isLight, isDark] = [color => brightness(color) >= 180, color => brightness(color) <= 60];
    const passage = { id: 'passage-moor', objectType: 'passage', x: 1010, y: 690, name: 'The Moor' };
    const manager = questWith(hero('ann'), item('bow'), passage);
    manager.handleMouseMove(1200, 700);
    const { ctx } = new FakeCanvas(800, 600);
    manager.render(ctx, 0);
    for (const text of ['ann', 'E: Bow', 'The Moor']) {
        const at = ctx.drawn.findIndex(({ name, args }) => name === 'fillText' && args[0] === text);
        assert.ok(isLight(rgbOf(ctx.drawn[at].fillStyle)), `${text}: ${ctx.drawn[at].fillStyle}`);
        const outline = ctx.strokes.find(({ order, text: outlined }) => outlined === text && order === at);
        assert.ok(isDark(rgbOf(outline.strokeStyle)) && outline.lineWidth >= 3, `${text}: ${JSON.stringify(outline)}`);
    }
    // The plain reticle: its outline and then, thinner, the ring itself
    const [outline, ring] = ctx.strokes.filter(({ text }) => text === undefined).slice(-2);
    assert.ok(isDark(rgbOf(outline.strokeStyle)) && isLight(rgbOf(ring.strokeStyle)) && outline.lineWidth > ring.lineWidth + 1);

    // The one from the sheet has nothing between light and dark, and dark around all that is light
    const { x, y, w, h } = FRAMES.reticle;
    const sheet = readSprites(SHEETS.quest);
    const pixel = (column, row) => (column >= 0 && row >= 0 && column < w && row < h ? sheet.at(x + column, y + row) : [0, 0, 0, 0]);
    let light = 0;
    for (let row = 0; row < h; row++) for (let column = 0; column < w; column++) {
        const color = pixel(column, row);
        if (!color[3]) continue;
        assert.ok(isLight(color) || isDark(color), `${color} at ${column}, ${row}`);
        if (!isLight(color)) continue;
        light++;
        for (const [across, down] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) {
            assert.equal(pixel(column + across, row + down)[3], 255, `an open edge at ${column}, ${row}`);
        }
    }
    assert.ok(light > 60, `${light} light pixels`);
});

test('a weapon is raised before the blow, crosses the arc in it, and rests without one', () => {
    for (const halfArcRad of [0.8, 1.05]) {
        const angle = (swing, progress) => weaponAngle(swing, progress, { halfArcRad });
        assert.equal(angle('windup', 0), REST_RAD);
        assert.ok(angle('windup', 0.3) < 0, 'it goes up fast at first');
        assertNear(angle('windup', 1), -halfArcRad - 0.5, 'the end of the wind-up');
        assertNear(angle('recovery', 0), -halfArcRad, 'the start of the blow');
        assertNear(angle('recovery', 0.15), 0, 'the middle of the blow');
        assertNear(angle('recovery', 0.3), halfArcRad, 'the end of the blow');
        assertNear(angle('recovery', 1), REST_RAD, 'it is back');
        assert.deepEqual([angle('', 0), angle('', 1)], [REST_RAD, REST_RAD]);
    }
});

// The state keys of a part of an attack at a sim time of 0 if it is at a progress
const partAt = (sw, progress) => (sw ? { sw, endMs: 1000 * (1 - progress), partMs: 1000 } : { sw, endMs: 0, partMs: 0 });

// What an actor draws of a frame that lies along a direction, at a progress of the part sw of its attack: where the
// middles of its two ends are from the place of the actor on the screen, and how long and thick it is there
const shapeOf = (t, actorState, frame, sw = '', progress = 0) => {
    sprites.images = { quest: { sheet: 'quest' } };
    const now = 1000;
    const clock = t.mock.method(performance, 'now', () => now);
    const drawnActor = new (RENDERERS.get(actorState.objectType))({ ...actorState, ...partAt(sw, progress) });
    drawnActor.animate(now, 0);
    const { ctx } = new FakeCanvas();
    const shapes = [];
    const feet = project(actorState);
    ctx.drawImage = (image, x, y, w, h, left, top, width, height) => {
        if (!image || x !== FRAMES[frame].x || y !== FRAMES[frame].y) return;
        const at = (right, down) => {
            const [shownX, shownY] = ctx.at(right, down);
            return { x: shownX - feet.x, y: shownY - feet.y };
        };
        const apart = (a, b) => Math.hypot(a.x - b.x, a.y - b.y);
        const [from, to] = [at(left, top + height / 2), at(left + width, top + height / 2)];
        shapes.push({ from, to, length: apart(from, to), thickness: apart(at(left, top), at(left, top + height)) });
    };
    drawnActor.render(ctx, now);
    clock.mock.restore();
    assert.equal(shapes.length, 1, `${frame} in ${sw}`);
    return shapes[0];
};
const SIXTEEN = Array.from({ length: 16 }, (_, i) => i * Math.PI / 8);
// Where the screen shows a place some px of ground away from an actor, as high as the middle of its body
const reachedAt = (dir, px) => {
    const { x, y } = project({ x: px * Math.cos(dir), y: px * Math.sin(dir) });
    return { x, y: y - Constants.BODY_HEIGHT_PX };
};

// Those of heroes are in figures.test.mjs
test('AC1.2: in 16 directions the tip of a weapon of an enemy that strikes is at the end of its reach on the ground', (t) => {
    for (const [actorState, frame, reachPx] of [
        [enemy('bones', { kind: 'skeleton' }), 'boneClub', 42],
        [enemy('bones', { kind: 'marauder' }), 'axe', 42],
        [enemy('bones', { kind: 'shieldbearer' }), 'mace', 42],
        [enemy('bones', { kind: 'warden', atk: 'sweep', rad: 26 }), 'glaive', 70],
    ]) {
        // In the middle of its swing a weapon points where the actor strikes
        for (const dir of SIXTEEN) {
            const { to } = shapeOf(t, { ...actorState, dir }, frame, 'recovery', 0.15);
            const want = reachedAt(dir, reachPx);
            const off = Math.hypot(to.x - want.x, to.y - want.y);
            assert.ok(off < 0.5, `${frame} of ${actorState.kind} at ${dir}: ${off} px off`);
        }
    }
});

test('AC1.3: a bow and a maul are 49.5% as long straight up the screen as on the ground and 99% to the side, and as thick as before', (t) => {
    for (const [actorState, frame, sw] of [
        [enemy('bones', { kind: 'archer' }), 'archerBow1', 'windup'],
        [enemy('bones', { kind: 'hunter' }), 'hunterBow1', 'windup'], [enemy('bones', { kind: 'brute', rad: 22 }), 'maul', ''],
    ]) {
        // The maul is at rest to one side
        const aside = frame === 'maul' ? REST_RAD : 0;
        const { w, h } = FRAMES[frame];
        for (const [side, share] of [['right', 0.99], ['left', 0.99], ['up', 0.495], ['down', 0.495]]) {
            const { from, length, thickness } = shapeOf(t, { ...actorState, dir: SIDES[side] - aside }, frame, sw);
            const shown = (px) => Math.round(1000 * px) / 1000;
            assert.ok(Math.abs(length / w - share) < 1e-3, `${frame} ${side}: ${shown(length)} px`);
            assertNear(thickness, h, `${frame} ${side}`);
            // So is the gap between it and the middle of the actor
            const gap = Math.hypot(from.x, from.y + Constants.BODY_HEIGHT_PX);
            assert.ok(Math.abs(gap / (actorState.rad - Constants.ACTOR_WEAPON_INSET_PX) - share) < 1e-3, `${frame} ${side}: a gap of ${shown(gap)} px`);
        }
    }
});

test('AC1.4: the page has the reach and the arc of each sweep of the server, and the blade of an enemy ends its swing there', (t) => {
    const read = (name) => JSON.parse(readFileSync(new URL(`../../backend/pkg/quest/${name}.json`, import.meta.url), 'utf8'));
    const sweepIn = (...attacks) => {
        const sweep = attacks.find(({ mechanic }) => mechanic === 'sweep');
        return sweep && { reachPx: sweep.reachPx, halfArcRad: sweep.halfArcRad };
    };
    // Half a turn is the most that a blade can go to each side
    const assertEndsAt = (drawnActor, { halfArcRad }, what) => {
        for (const [progress, side] of [[0, -1], [0.3, 1]]) {
            assertNear(drawnActor.weaponPose('recovery', progress).angle, side * Math.min(Math.PI, halfArcRad), what);
        }
    };
    const { attackSets, weapons } = read('items');
    const { ann } = questWith(hero('ann')).gameObjects;
    const sweepOf = (state) => {
        ann.setServerState(hero('ann', state));
        return ann.sweep;
    };
    assert.equal(HERO_RADIUS_PX, read('kinds').hero.radiusPx);
    assert.deepEqual(MELEE_SWEEP, sweepIn(attackSets.melee.primary));
    for (const { weapon, attackSet, primary } of weapons) {
        const sweep = sweepIn({ ...attackSets[attackSet].primary, ...primary });
        assert.deepEqual(WEAPONS.get(weapon).sweep, sweep, weapon);
        assert.deepEqual(sweepOf({ wpn: weapon }), sweep, weapon);
    }
    const { enemies } = read('kinds');
    for (const { kind, attack, attacks = [attack] } of enemies) {
        const sweep = sweepIn(...attacks);
        assert.deepEqual(ENEMY_LOOKS.get(kind).sweep, sweep, kind);
        if (sweep) assertEndsAt(new (RENDERERS.get('enemy'))(enemy('bones', { kind, atk: attacks.length > 1 ? 'sweep' : undefined })), sweep, kind);
    }
    assert.deepEqual([...ENEMY_LOOKS.keys()].sort(), enemies.map(({ kind }) => kind).sort());
    const actives = read('progression').skillTrees.flatMap(({ skills }) => skills).filter(({ active }) => active?.attack.mechanic === 'sweep');
    assert.deepEqual(actives.map(({ skill }) => skill), ['bash', 'whirl', 'nova']);
    for (const { skill, active: { attack, mana } } of actives) {
        if (mana) {
            // No blade strikes in a spell: its ring shows how far it reaches
            assert.deepEqual(sweepOf({ wpn: 'sword', atk: skill }), sweepOf({ wpn: 'sword' }), skill);
            continue;
        }
        for (const { weapon, primary } of weapons.filter(({ attackSet }) => attackSet === 'melee')) {
            const own = { ...MELEE_SWEEP, ...primary };
            const { reachPx, halfArcRad } = sweepOf({ wpn: weapon, atk: skill });
            assert.equal(reachPx, attack.reachPx + own.reachPx - MELEE_SWEEP.reachPx, `${skill} with a ${weapon}`);
            assertNear(halfArcRad, Math.min(Math.PI, attack.halfArcRad + own.halfArcRad - MELEE_SWEEP.halfArcRad), `${skill} with a ${weapon}`);
        }
    }
    // AC3.3: how far to each side a strike and Bash go
    for (const [wpn, halfArcRad] of [['sword', 1.05], ['longsword', 1.05], ['greatsword', 1.3]]) {
        for (const atk of ['', 'bash']) {
            assertNear(sweepOf({ wpn, atk }).halfArcRad, halfArcRad, `${atk} with a ${wpn}`);
        }
    }
    // What the page does not know
    const club = shapeOf(t, enemy('bones', { kind: 'skeleton' }), 'boneClub', 'recovery', 1);
    for (const unknown of ['dragon', 'constructor', undefined]) {
        assert.deepEqual(shapeOf(t, enemy('bones', { kind: unknown }), 'boneClub', 'recovery', 1), club);
    }
});

// no e2e because the order of two pages hangs on their load
test('AC2.7: the blows of a sword and a greatsword that begin at once show after 140 and 350 ms, of the own hero as it is predicted and of others as the server says', (t) => {
    const { moves } = JSON.parse(readFileSync(new URL('../../backend/pkg/quest/testdata/recorded_moves.json', import.meta.url), 'utf8'));
    const times = 'sword:140:260,greatsword:350:650';
    const [oneWayMs, pressMs, simPressMs] = [75, 5000, 1000];
    let now = 0;
    t.mock.method(performance, 'now', () => now);
    loadHeroSheets(t);
    for (const isOwn of [true, false]) {
        const blowsAfter = [['sword', 140, 260], ['greatsword', 350, 650]].map(([wpn, windupMs, recoveryMs]) => {
            now = pressMs - 500;
            const id = isOwn ? 'ann' : 'bob';
            const state = { wpn, times, ack: 0, ackMs: 0, endMs: 0, partMs: 0, wait: 0 };
            const manager = questWith(hero('ann', state), hero('bob', state));
            manager.prediction.start(moves);
            let [seq, simTime] = [1, null];
            const update = (changes, simTimeMs) => {
                simTime = { ms: simTimeMs, cameAtMs: now };
                manager.handleGameStateUpdate({ seq: ++seq, simTimeMs, objectStates: byId(hero(id, { ...state, ...changes })) });
            };
            update({}, simPressMs - 500 - oneWayMs);
            // The server begins with the press as it arrives, half a round trip after it, and another half later the page
            // knows. Its ticks are 20 ms apart, and a part ends in the first one that is not before its end
            const beganMs = isOwn ? simPressMs : simPressMs - 2 * oneWayMs;
            const fellMs = beganMs + Math.ceil(windupMs / 20) * 20;
            const ack = isOwn ? { ack: 1, ackMs: beganMs } : {};
            const messages = [
                [beganMs, { ...ack, sw: 'windup', endMs: beganMs + windupMs, partMs: windupMs }],
                [fellMs, { ...ack, sw: 'recovery', endMs: beganMs + windupMs + recoveryMs, partMs: recoveryMs }],
            ].map(([simMs, changes]) => ({ simMs, changes, atMs: pressMs + simMs - simPressMs + 2 * oneWayMs }));
            const begunMs = isOwn ? pressMs : messages[0].atMs;
            const shown = [];
            // A frame every 7 ms, so that none is at the time of a blow
            for (now = pressMs; now < pressMs + 700; now++) {
                if (isOwn && now === pressMs) manager.prediction.note({ n: 1, atMs: now, seenMs: null, type: 'attack' });
                while (messages[0]?.atMs <= now) {
                    const { simMs, changes } = messages.shift();
                    update(changes, simMs);
                }
                if ((now - pressMs) % 7 !== 3) continue;
                drawnBy(manager, now, simTime.ms + now - simTime.cameAtMs);
                const actorShown = manager.gameObjects[id];
                const { sw } = actorShown.shown;
                shown.push({ sw, atMs: now - begunMs, frame: heroDrawn(actorShown, now).find(({ layer }) => layer === wpn).frame });
            }
            const windup = shown.filter(({ sw }) => sw === 'windup');
            const blow = shown.find(({ sw }) => sw === 'recovery');
            const what = `${id} with a ${wpn}`;
            // It rises to the blow, and is up in the last frame before that
            assert.ok(windup.every(({ frame }, i) => i === 0 || frame >= windup[i - 1].frame), what);
            assert.deepEqual([windup[0].frame, windup.at(-1).frame], [0, 3], what);
            // The prediction needs no tick of the server
            const blowMs = isOwn ? windupMs : fellMs - beganMs;
            assert.ok(blow.atMs >= blowMs && blow.atMs <= blowMs + 7, `${what}: the blow shows after ${blow.atMs} ms`);
            assert.ok(windup.at(-1).atMs < blowMs, what);
            assert.equal(blow.frame, 4, `${what}: it crosses`);
            return blow.atMs;
        });
        assert.ok(blowsAfter[1] - blowsAfter[0] > 200, String(blowsAfter));
    }
});

// Of a hero, as both show at a time of the page
const heroAt = (t, state, sw, progress) => {
    loadHeroSheets(t);
    const shown = new (RENDERERS.get('hero'))({ ...hero('ann', state), ...partAt(sw, progress) });
    shown.animate(1000, 0);
    return shown;
};

test('AC1.4: the body of a hero, its name and its health bar stay in place in every frame of every clip', (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    loadHeroSheets(t);
    const manager = questWith(hero('ann', { x: 400 }), hero('bob'));
    const { bob } = manager.gameObjects;
    const placesNow = () => {
        const { ctx } = new FakeCanvas(800, 600);
        manager.render(ctx, now, 0);
        const name = ctx.drawn.find(({ args }) => args[0] === 'bob');
        const bars = ctx.drawn.filter(({ name: call, fillStyle }) => call === 'fillRect' && [Constants.HERO_HEALTH_COLOR, Constants.HEALTH_BAR_BG_COLOR].includes(fillStyle));
        assert.ok(name && bars.length > 0);
        return JSON.stringify([bob.bodyBox(now), name.x, name.y, bars.map(({ x, y, args }) => [x, y, ...args.slice(2)])]);
    };
    const { x, y } = project({ x: 1000, y: 700 });
    assert.deepEqual(bob.bodyBox(now), { left: x - 16, top: y - 36, right: x + 16, bottom: y });
    const standing = placesNow();
    const seen = new Set();
    for (const [what, state] of Object.entries({
        stand: {}, guard: { act: 'guard' }, stagger: { act: 'stagger' }, roll: { act: 'roll' }, crouch: { act: 'recover' },
        strike: { sw: 'windup' }, shot: { sw: 'windup', wpn: 'bow' }, strikeTwo: { sw: 'windup', wpn: 'greatsword' }, standTwo: { wpn: 'greatsword' },
        bash: { sw: 'windup', atk: 'bash' }, whirl: { sw: 'windup', atk: 'whirl' }, cast: { sw: 'windup', atk: 'firebolt' }, raise: { sw: 'windup', atk: 'nova' },
    })) for (const dir of SIXTEEN) for (const sw of state.sw ? ['windup', 'recovery'] : [undefined]) for (let i = 0; i <= 10; i++) {
        bob.setServerState(hero('bob', { ...state, dir, ...(sw && { sw }), endMs: 1000 - 100 * i, partMs: 1000 }));
        now += 100;
        bob.setClientState(bob.serverState.dir, 'dir');
        assert.equal(placesNow(), standing, `${what} ${i}`);
        const shown = heroDrawn(bob, now)[0];
        seen.add(shown.clip);
    }
    // The feet walk in its place here
    for (const wpn of ['sword', 'greatsword']) for (let px = 0; px < 56; px += 5) {
        bob.setServerState(hero('bob', { wpn, dx: 1e-9 }));
        bob.animation.wayPx = px;
        assert.equal(placesNow(), standing, `a walk with a ${wpn}`);
        seen.add(heroDrawn(bob, now)[0].clip);
    }
    assert.deepEqual([...seen].sort(), Object.keys(CLIPS).sort());
});

test('AC1.5: for 360 aims what shows of a bow, of a strike and of Bash in the middle of its arc is off by 11.25 degrees or less on the ground', (t) => {
    const { THINGS } = actorArt;
    for (const [wpn, atk, sw, progress] of [
        ['bow', '', 'windup', 0.9], ['sword', '', 'recovery', 0.15], ['longsword', '', 'recovery', 0.15], ['greatsword', '', 'recovery', 0.15],
        ['sword', 'bash', 'recovery', 0.15], ['longsword', 'bash', 'recovery', 0.15], ['greatsword', 'bash', 'recovery', 0.15],
    ]) {
        const directions = new Set();
        // One hero that turns, as what it showed before must not count
        const shown = heroAt(t, { wpn, atk }, sw, progress);
        for (let degrees = 0; degrees < 360; degrees++) {
            const dir = degrees * Math.PI / 180;
            shown.setServerState({ ...shown.serverState, dir });
            const { clip, direction, frame } = heroDrawn(shown, 1000).find(({ layer }) => layer === wpn);
            directions.add(direction);
            const taken = poses.POSES[clip][frame];
            const held = THINGS[wpn].frame(taken, poses.jointsOf(taken));
            // A bow points along its arrow, and a blade to its tip, from the middle of the hero
            const length = wpn === 'bow' ? 0 : poses.unitsOfGround(HERO_RADIUS_PX + WEAPONS.get(wpn).sweep.reachPx) - poses.HELD_AT;
            const [forward, right] = length ? poses.add(held.at, held.axes[0], length) : held.axes[0];
            const turned = Math.atan2(right, forward) + 2 * Math.PI * direction / CLIPS[clip].directions;
            const off = Math.abs(Math.atan2(Math.sin(turned - dir), Math.cos(turned - dir))) * 180 / Math.PI;
            assert.ok(off <= 11.25 + 1e-3, `${wpn} ${atk} at ${degrees} degrees is ${off} off`);
        }
        assert.equal(directions.size, 16);
    }
});

test('AC2.5: a suit that is added to the equipment is drawn over the body of a hero and under the front part of its weapon', (t) => {
    // A number per frame, and the sheet of its own. What draws it is in figures.test.mjs
    ACTOR_FRAMES.suit = { worn: Object.fromEntries(Object.entries(ACTOR_FRAMES.hero.body).map(([clip, numbers]) => [clip, [...numbers]])) };
    EQUIPMENT.push(() => ({ layer: 'suit', hangsOn: 'chest' }));
    t.after(() => {
        EQUIPMENT.pop();
        delete ACTOR_FRAMES.suit;
    });
    loadHeroSheets(t, ['quest', 'hero', 'sword', 'suit']);
    for (const [state, clip] of [[{}, 'stand'], [{ act: 'guard' }, 'guard'], [{ act: 'roll' }, 'roll'], [{ act: 'stagger' }, 'stagger'], [{ sw: 'recovery' }, 'strike']]) {
        for (let i = 0; i < 8; i++) {
            const shown = new (RENDERERS.get('hero'))(hero('ann', { ...state, dir: i * Math.PI / 4 }));
            shown.animate(1000, 0);
            const drawn = heroDrawn(shown, 1000);
            const parts = drawn.map(({ layer, part }) => `${layer} ${part}`);
            const all = ['sword behind', 'hero body', 'suit worn', 'sword front'];
            assert.deepEqual(parts, all.filter(part => parts.includes(part)), clip);
            assert.ok(parts.includes('suit worn') && parts.includes('sword front') === (clip !== 'roll') || parts.includes('sword behind'), `${clip}: ${parts}`);
            // All of them in the same frame
            assert.equal(new Set(drawn.map(({ clip: shownClip, direction, frame }) => `${shownClip} ${direction} ${frame}`)).size, 1);
            assert.equal(drawn[0].clip, clip);
        }
    }
});

// What an actor draws, at a progress of the part sw of its attack and after a walk of some px: each frame's name in the quest sheet, and the
// angle its canvas is turned by, in degrees, and for a frame of a hero its layer, part, clip, direction and number
// It looks to the right on the screen unless the state says where
const framesOf = (t, state, progress = 0, walkedPx = 0) => framesOfActor(t, enemy('bones', { dir: SIDES.right, ...state }), state.sw, progress, walkedPx);
const framesOfActor = (t, actorState, sw = '', progress = 0, walkedPx = 0, startMs = 1000) => {
    sprites.images = {};
    loadHeroSheets(t);
    let now = startMs;
    const clock = t.mock.method(performance, 'now', () => now);
    const bones = new (RENDERERS.get(actorState.objectType))({ ...actorState, ...partAt(sw, progress) });
    bones.animate(now, 0);
    if (walkedPx) {
        now += 1000 * walkedPx / Math.hypot(actorState.dx, actorState.dy);
        bones.animate(now, 0);
    }
    const { ctx } = new FakeCanvas();
    const drawn = [];
    ctx.drawImage = (image, x, y) => {
        const held = actorFrameAt(image.sheet, x, y);
        if (held) {
            drawn.push(`${held.layer} ${held.part} ${held.clip} ${held.direction} ${held.frame}`);
            return;
        }
        const [cos, sin] = ctx.matrix;
        const name = Object.keys(FRAMES).find(name => FRAMES[name].sheet === image.sheet && FRAMES[name].x === x && FRAMES[name].y === y);
        drawn.push(`${name} ${Math.round(Math.atan2(sin, cos) * 180 / Math.PI)}`);
    };
    bones.render(ctx, now);
    clock.mock.restore();
    return drawn;
};
// On the ground, where an actor looks to this side of the screen, and the angle on the screen in degrees
const DEGREES = { right: 0, down: 90, left: 180, up: -90 };
const SIDES = Object.fromEntries(Object.entries(DEGREES).map(([side, degrees]) => [side, unprojectAngle(degrees * Math.PI / 180)]));

// AC3.7 of the marauder, AC3.2 of the hunter
test('AC3.1: each kind of enemy has sprites of its own, and a wind-up that its walk does not show', (t) => {
    const errors = t.mock.method(console, 'error');
    const { enemies } = JSON.parse(readFileSync(new URL('../../backend/pkg/quest/kinds.json', import.meta.url), 'utf8'));
    const kinds = enemies.map(({ kind }) => kind);
    assert.ok(kinds.includes('marauder') && kinds.includes('hunter'));
    const seen = {};
    // A shieldbearer has its shield too
    const held = (kind) => (kind === 'shieldbearer' ? 2 : 1);
    for (const [side, dir] of Object.entries(SIDES)) {
        for (const kind of kinds) {
            // Both frames of the walk, and standing still
            const walk = [null, 14, 42].flatMap(walkedPx => framesOf(t,
                { kind, dir, ...(walkedPx && { dx: 50 * Math.cos(dir), dy: 50 * Math.sin(dir) }) }, 0, walkedPx ?? 0));
            assert.equal(new Set(walk).size, held(kind) + 2, `${kind} ${side}: what it holds and two frames of a step, not ${walk}`);
            // From its first moments to its last
            for (const progress of [0.02, 0.25, 0.5, 1]) {
                const windup = framesOf(t, { kind, dir, sw: 'windup' }, progress);
                assert.equal(windup.length, held(kind) + 1);
                assert.ok(windup.some(frame => !walk.includes(frame)), `${kind} ${side} at ${progress}: ${windup} is in its walk`);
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

test('AC1.8: a shieldbearer is drawn with its shield up exactly while it guards', (t) => {
    const states = [
        { act: 'guard' }, { act: 'guard', dx: 80 }, { act: '' }, { act: '', dx: 80 }, { act: '', sw: 'windup' }, { act: '', sw: 'recovery' }, { act: 'stagger' },
    ];
    for (const [side, dir] of Object.entries(SIDES)) for (const state of states) {
        const drawn = framesOf(t, { kind: 'shieldbearer', dir, ...state }, 0.1);
        const shields = drawn.filter(frame => /^shield(Down)? /.test(frame));
        const what = `${side} in ${JSON.stringify(state)}: ${drawn}`;
        assert.equal(shields.length, 1, what);
        if (state.act === 'guard') assert.equal(shields[0].replace('-180', '180'), `shield ${DEGREES[side]}`, what);
        else assert.equal(shields[0], 'shieldDown 0', what);
    }
    // No other kind has one, whatever it does
    for (const kind of ['skeleton', 'archer', 'brute', 'marauder', 'hunter']) {
        assert.ok(!framesOf(t, { kind, act: 'guard' }).some(frame => /^shield/.test(frame)), kind);
    }
});

test('the archer and the hunter draw their bows where they shoot, and the brute keeps its head down in its charge', (t) => {
    assert.deepEqual(framesOf(t, { kind: 'archer', sw: 'windup' }), ['archerSide0 0', 'archerBow1 0']);
    assert.deepEqual(framesOf(t, { kind: 'archer', sw: 'windup' }, 0.81), ['archerSide0 0', 'archerBow2 0']);
    assert.deepEqual(framesOf(t, { kind: 'archer', sw: 'recovery' }), ['archerSide0 0', 'archerBow0 0']);
    assert.deepEqual(framesOf(t, { kind: 'hunter', sw: 'windup' }), ['hunterSide0 0', 'hunterBow1 0']);
    assert.deepEqual(framesOf(t, { kind: 'hunter', sw: 'windup' }, 0.81), ['hunterSide0 0', 'hunterBow2 0']);
    assert.deepEqual(framesOf(t, { kind: 'hunter', sw: 'recovery' }), ['hunterSide0 0', 'hunterBow0 0']);
    assert.equal(framesOf(t, { kind: 'brute', sw: 'windup' })[0], 'bruteLowSide0 0');
    assert.equal(framesOf(t, { kind: 'brute', sw: 'strike', dx: 450 })[0], 'bruteLowSide0 0');
    assert.equal(framesOf(t, { kind: 'brute', sw: 'recovery' })[0], 'bruteSide0 0');
});

// AC1.1 of the Warden: a player can tell from the wind-up which attack comes
test('the two attacks of the Warden look different from the first moment of the wind-up on, to every side', (t) => {
    for (const [side, dir] of Object.entries(SIDES)) for (const progress of [0, 0.5, 1]) {
        const [sweep, charge] = ['sweep', 'charge'].map(atk => framesOf(t, { kind: 'warden', atk, dir, sw: 'windup' }, progress));
        const what = `${side} at ${progress}: ${sweep} and ${charge}`;
        assert.ok(sweep.some(frame => /^warden(Down|Up|Side)0 /.test(frame)) && charge.some(frame => /^wardenLow/.test(frame)), what);
        const glaive = (frames) => frames.find(frame => /^glaive/.test(frame));
        assert.ok(glaive(sweep) && glaive(charge) && glaive(sweep) !== glaive(charge), what);
    }
    assert.deepEqual(framesOf(t, { kind: 'warden', atk: 'charge', sw: 'strike', dx: 450 }), ['wardenLowSide0 0', 'glaive 0']);
    assert.deepEqual(framesOf(t, { kind: 'warden', atk: 'charge', sw: 'recovery' }), framesOf(t, { kind: 'warden', atk: '' }), 'at rest after it');
});

const warden = (state) => enemy('boss', { kind: 'warden', name: 'The Warden', atk: '', eng: true, h: 640, mh: 1000, rad: 26, ...state });

test('the name and the health of a boss that fights are at the lower edge, also when it is off the screen', () => {
    for (const at of [{ x: 1000, y: 700 }, { x: 30, y: 1400 }]) {
        const manager = questWith(hero('ann', { x: 1000, y: 750 }), warden(at));
        const drawn = drawnBy(manager);
        assert.ok(textsOf(manager).includes('The Warden') && textsOf(manager).includes('640 / 1000'), JSON.stringify(at));
        // The bar, on the ground of a full one, in the lower middle beside what is shown of the hero
        const wide = (color) => drawn.filter(({ name, args: [, , width], fillStyle }) => name === 'fillRect' && fillStyle === color && width > 100).at(-1).args;
        const [full, left] = [wide(Constants.HEALTH_BAR_BG_COLOR), wide(Constants.ENEMY_HEALTH_COLOR)];
        assert.ok(Math.abs(left[2] / full[2] - 0.64) < 1e-9 && left[0] === full[0] && left[1] === full[1], `${left} on ${full}`);
        assert.ok(full[0] >= Constants.HUD_BAR_WIDTH_PX + 3 * Constants.OVERLAY_MARGIN_PX && full[1] > 500 && full[0] + full[2] < 800, `${full}`);
        // The active skills of the hero are below it
        const slots = drawn.filter(({ name, args: [, , width, height] }) => name === 'fillRect' && width === Constants.HUD_SKILL_WIDTH_PX && height === Constants.HUD_SKILL_HEIGHT_PX);
        const bottom = full[1] + full[3] + Constants.OVERLAY_MARGIN_PX;
        assert.ok(slots.length === 4 && slots.every(({ args: [, top] }) => top >= bottom), `${bottom} and ${slots.map(({ args }) => args)}`);
    }
    for (const state of [{ eng: false }, { dead: true, h: 0 }]) {
        assert.ok(!textsOf(questWith(hero('ann'), warden(state))).includes('The Warden'), JSON.stringify(state));
    }
    assert.ok(!textsOf(questWith(hero('ann'), enemy('bull', { kind: 'brute', name: 'Brute', eng: true }))).includes('Brute'), 'no other enemy has one');
});

test('an attack sounds as its wind-up ends', () => {
    const { gameObjects } = questWith(enemy('bones', { kind: 'skeleton' }), enemy('bow', { kind: 'archer' }), enemy('bull', { kind: 'brute' }), enemy('hawk', { kind: 'hunter' }), hero('ann'));
    const sounds = (id, prev, next) => gameObjects[id].changeSounds({ sw: prev }, { sw: next });
    assert.deepEqual(['bones', 'bow', 'bull', 'hawk', 'ann'].map(id => sounds(id, 'windup', id === 'bull' ? 'strike' : 'recovery')),
        [['swing'], ['shot'], ['swing'], ['shot'], ['swing']]);
    assert.deepEqual(sounds('bull', 'strike', 'recovery'), []);
    assert.deepEqual(sounds('bow', 'windup', ''), [], 'not when it dies');
});

test('a bolt is drawn pointing where it flies, as long as that looks on the screen, and moves on between updates', (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    const bolt = { id: 'bolt-1', objectType: 'bolt', x: 1000, y: 700, dx: 0, dy: 320, dir: Math.PI / 2, rad: 5 };
    const manager = questWith(hero('ann'), bolt);
    now += 100;
    const plain = drawnBy(manager, now).filter(({ name }) => name === 'arc');
    const middles = [[1000, 700], [1000, 732]].map(place => shownAt(manager, ...place, { inBody: true }));
    plain.forEach(({ x, y }, i) => assert.ok(Math.hypot(x - middles[i].x, y - middles[i].y) < 1e-9, `${i}: ${x}, ${y}`));
    assert.equal(plain.length, 2);

    ['quest', 'tiles'].forEach(sheet => { sprites.images[sheet] = { sheet }; });
    const { ctx } = new FakeCanvas();
    manager.gameObjects['bolt-1'].render(ctx, now);
    const [{ args, x, y }] = ctx.drawn;
    assert.deepEqual(args.slice(1, 3), [FRAMES.bolt.x, FRAMES.bolt.y]);
    // South is down to the left on the screen. Its tail is behind it, and half of its height to the side
    const [right, down] = [-0.7, 0.35].map(way => way / Math.hypot(0.7, 0.35));
    const middle = project({ x: 1000, y: 732 });
    const [along, aside] = [(5 - FRAMES.bolt.w) * Math.hypot(0.7, 0.35), -FRAMES.bolt.h / 2];
    const corner = [middle.x + along * right - aside * down, middle.y - Constants.BODY_HEIGHT_PX + along * down + aside * right];
    assertNear(x, corner[0], 'its corner');
    assertNear(y, corner[1], 'its corner');

    manager.handleGameStateUpdate({ seq: 2, objectStates: { 'bolt-1': null }, events: [{ type: 'object_destroyed', data: { objectID: 'bolt-1' } }] });
    assert.ok(!('bolt-1' in manager.gameObjects));
});

// The ovals that a frame draws in a colour: where the middle and the ends of each are on the canvas
const ovalsOf = (manager, color, now = performance.now()) => {
    const { ctx } = new FakeCanvas(800, 600);
    const ovals = [];
    // The outline of an oval, such as the ring of a taunt, is none
    let last = null;
    ctx.beginPath = () => { last = null; };
    ctx.fill = () => { if (last && ctx.fillStyle === color) ovals.push(last); };
    ctx.ellipse = (x, y, halfWidth, halfHeight) => {
        const [middle, back, front] = [[x, y], [x - halfWidth, y], [x + halfWidth, y]].map(at => ctx.at(...at)).map(([right, down]) => ({ x: right, y: down }));
        last = { middle, back, front, size: [2 * halfWidth, 2 * halfHeight] };
    };
    manager.render(ctx, now);
    return ovals;
};
const assertAt = (actual, expected, what) => assert.ok(
    Math.hypot(actual.x - expected.x, actual.y - expected.y) < 1e-6, `${what}: ${JSON.stringify(actual)} is not ${JSON.stringify(expected)}`);

test('AC2.2: the shadow of a bolt is on the ground 18 px below it, as long as the bolt, in 8 directions', () => {
    sprites.images = { quest: { sheet: 'quest' }, tiles: { sheet: 'tiles' } };
    for (const [rad, { w }] of [[5, FRAMES.bolt], [8, FRAMES.heavyBolt]]) for (let i = 0; i < 8; i++) {
        const dir = i * Math.PI / 4;
        const [boltX, boltY] = [1040, 720];
        const manager = questWith(hero('ann'), { id: 'bolt-1', objectType: 'bolt', x: boltX, y: boltY, dx: 0, dy: 0, dir, rad });
        const shadows = ovalsOf(manager, Constants.BOLT_SHADOW_COLOR);
        assert.equal(shadows.length, 1);
        // Over the ground from the front of the circle that hits back along its way
        const placeAt = (px) => shownAt(manager, boltX + px * Math.cos(dir), boltY + px * Math.sin(dir));
        const back = rad - w;
        assertAt(shadows[0].front, placeAt(rad), `the tip at ${dir}`);
        assertAt(shadows[0].back, placeAt(back), `the end at ${dir}`);

        const { ctx } = new FakeCanvas();
        const ends = [];
        ctx.drawImage = (image, x, y, w, h, left, top, width, height) => {
            for (const along of [left, left + width]) ends.push(ctx.at(along, top + height / 2));
        };
        manager.gameObjects['bolt-1'].render(ctx, performance.now());
        // The bolt is drawn without the camera here
        const shown = ends.map(([x, y]) => ({ x: x - manager.camera.x, y: y - manager.camera.y }));
        [shadows[0].back, shadows[0].front].forEach(({ x, y }, end) => assertAt(shown[end], { x, y: y - 18 }, `the bolt at ${dir}`));
    }
});

test('AC2.3: the shadow of a living actor is as large as its footprint, also in a roll, and below all that stands', () => {
    for (const [state, width] of [
        [hero('bob'), 28], [hero('bob', { act: 'roll' }), 28], [hero('bob', { sw: 'windup', atk: 'challenge' }), 28], [enemy('bones', { kind: 'skeleton' }), 28],
        [enemy('bull', { kind: 'brute', rad: 22 }), 44], [enemy('boss', { kind: 'warden', rad: 26 }), 52],
    ]) {
        const manager = questWith({ ...state, x: 1040, y: 720 });
        const shadows = ovalsOf(manager, Constants.ACTOR_SHADOW_COLOR);
        assert.equal(shadows.length, 1, state.id);
        assertAt(shadows[0].middle, shownAt(manager, 1040, 720), state.id);
        // The projection shows a circle 1% smaller to the side
        const [shownWidth, shownHeight] = shadows[0].size;
        assert.ok(Math.abs(shownWidth - width) < 0.6 && Math.abs(shownHeight - width / 2) < 0.3, `${state.id}: ${shownWidth} by ${shownHeight}`);

        manager.handleGameStateUpdate({ seq: 2, objectStates: { [state.id]: { ...state, h: 0, dead: true } } });
        assert.deepEqual(ovalsOf(manager, Constants.ACTOR_SHADOW_COLOR), [], `${state.id} is dead`);
    }
    // That of who is further south-east is below the other one too
    const drawn = drawnBy(questWith(hero('ann'), enemy('bones', { x: 1010, y: 710 }), { id: 'bolt-1', objectType: 'bolt', x: 1020, y: 720, dx: 0, dy: 0, dir: 0, rad: 5 }));
    const firstBody = drawn.findIndex(({ name }) => name === 'arc');
    const isShadow = ({ name, fillStyle }) => name === 'ellipse' && [Constants.ACTOR_SHADOW_COLOR, Constants.BOLT_SHADOW_COLOR].includes(fillStyle);
    assert.equal(drawn.filter(isShadow).length, 3);
    assert.ok(drawn.findLastIndex(isShadow) < firstBody);
});

test('AC2.5 of the lock: a ring is around the place where the locked target is drawn, larger than its footprint and below all that stands', (t) => {
    const clock = fakeClock(t);
    for (const [kind, rad] of [['skeleton', 14], ['brute', 22]]) {
        clock.now = 10_000;
        const bones = enemy('bones', { kind, rad, x: 1040, y: 720, dx: 50, dy: -20 });
        const manager = questWith(hero('ann'), bones, enemy('other', { x: 960, y: 700 }));
        // The outlines of ovals in a frame, where they are on the canvas
        const ringsOf = () => {
            const { ctx } = new FakeCanvas(800, 600);
            manager.render(ctx, clock.now);
            return ctx.strokes.filter(({ strokeStyle }) => strokeStyle === Constants.LOCK_RING_COLOR)
                .map(({ order }) => ({ ring: ctx.drawn[order - 1], order, drawn: ctx.drawn })).filter(({ ring }) => ring?.name === 'ellipse');
        };
        assert.deepEqual(ringsOf(), [], 'without a lock');

        manager.setLock('bones');
        clock.now += 200;
        const rings = ringsOf();
        assert.equal(rings.length, 1, kind);
        const [{ ring, order, drawn }] = rings;
        assertAt(ring, shownAt(manager, 1050, 716), 'around where it is drawn');
        const [, , halfWidth, halfHeight] = ring.args;
        const [footWidth, footHeight] = groundOval(rad);
        assert.ok(halfWidth > footWidth + 2 && halfHeight > footHeight + 1, `${halfWidth} by ${halfHeight}`);
        assertNear(halfWidth / halfHeight, footWidth / footHeight, 'it lies on the ground');
        // Every body is a circle until the sprites load
        const firstBody = drawn.findIndex(({ name }) => name === 'arc');
        assert.ok(firstBody >= order, 'below all that stands');

        // It goes in the same frame, also in a hit-pause
        manager.impact.start(clock.now, true);
        const paused = () => {
            const { ctx } = new FakeCanvas(800, 600);
            manager.render(ctx, clock.now);
            return manager.heldCanvas.ctx;
        };
        const hasRing = ({ strokes }) => strokes.some(({ strokeStyle }) => strokeStyle === Constants.LOCK_RING_COLOR);
        const held = paused();
        assert.ok(hasRing(held));
        held.strokes = [];
        held.drawn = [];
        manager.setLock(null);
        clock.now += 10;
        assert.ok(!hasRing(paused()));
        assert.ok(held.drawn.length > 0, 'the picture is a new one');
        clock.now += 1000;
        assert.deepEqual(ringsOf(), [], 'after the lock');
    }
});

test('while it strikes or rolls, a hero is drawn as the server says and not as its player points', () => {
    const { gameObjects: { ann } } = questWith(hero('ann', { dir: 1 }));
    ann.setClientState(2, 'dir');
    assert.equal(ann.direction(), 2);
    ann.setServerState({ ...ann.serverState, sw: 'windup' });
    assert.equal(ann.direction(), 1);
    ann.setServerState({ ...ann.serverState, sw: '', act: 'recover' });
    assert.equal(ann.direction(), 1);
    ann.setServerState({ ...ann.serverState, act: 'stagger' });
    assert.equal(ann.direction(), 1);
    ann.setServerState({ ...ann.serverState, act: 'guard' });
    assert.equal(ann.direction(), 2, 'it can turn under its guard');
});

test('a hero under its guard holds its weapon across, and stars circle over whoever is staggered', (t) => {
    const at = { dir: SIDES.right };
    // To the right on the screen is the last of the eight directions
    for (const wpn of WEAPONS.keys()) {
        const guarded = framesOfActor(t, hero('ann', { ...at, act: 'guard', wpn }));
        assert.deepEqual(guarded.filter(name => !name.includes(' behind ')), ['hero body guard 7 0', `${wpn} front guard 7 0`, 'guard 0']);
    }
    // Across: at least 60 degrees from where it looks, in the model
    const { right, left, hold: [turn] } = poses.POSES.guard[0];
    assert.ok(Math.abs(turn) > Math.PI / 3 && right[0] > 5 && left[0] > 5, 'in front of the body');
    for (const [actorState, body] of [[hero('ann', { ...at, act: 'stagger' }), /^hero body stagger 7 /], [enemy('bones', { ...at, kind: 'brute', act: 'stagger' }), /^bruteSide0 0/]]) {
        // The first frame shows from 900 to 1050 ms
        for (const [star, atMs] of [[0, 1000], [1, 1100]]) {
            const drawn = framesOfActor(t, actorState, '', 0, 0, atMs);
            assert.ok(drawn.some(name => body.test(name)), String(drawn));
            assert.equal(drawn.at(-1), `stars${star} 0`);
        }
    }
});

test('a guard that meets a blow throws sparks and sounds, a parry in a way of its own', (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    const seen = {};
    for (const how of ['block', 'break', 'parry']) {
        const manager = questWith(hero('ann'), hero('bob'), enemy('bones'));
        const played = t.mock.method(manager.sounds, 'play', () => {});
        const defend = (objectID, attackerID, by = how) => manager.handleGameStateUpdate({
            objectStates: {}, events: [{ type: 'actor_defended', data: { objectID, attackerID, how: by, x: 1000, y: 700 } }],
        });
        const effects = () => {
            const { ctx } = new FakeCanvas(800, 600);
            manager.animationManager.render(ctx, now);
            return ctx.drawn;
        };
        defend('ann', 'bones');
        defend('bob', 'bones');
        assert.deepEqual(played.mock.calls.map(({ arguments: args }) => args), [[how, true], [how, false]]);
        now += 100;
        seen[how] = effects();
        assert.ok(seen[how].some(({ name }) => name === 'fillRect'), `${how} throws sparks`);
        now += 1000 * Math.max(Constants.DEFENCE_SPARK_TIME_SEC, Constants.PARRY_FLASH_TIME_SEC);
        assert.deepEqual(effects(), [], `${how} is over`);
        defend('ann', 'bones', 'unknown');
        assert.deepEqual(effects(), []);
    }
    const flashes = Object.entries(seen).filter(([, drawn]) => drawn.some(({ name }) => name === 'arc')).map(([how]) => how);
    assert.deepEqual(flashes, ['parry']);
    const colours = Object.values(seen).map(drawn => drawn[0].fillStyle);
    assert.equal(new Set(colours).size, 3, String(colours));
});

test('the sparks of a guard fly from the body to where its holder looks on the screen', (t) => {
    t.mock.method(performance, 'now', () => 1000);
    // In the middle of its range
    t.mock.method(Math, 'random', () => 0.5);
    for (const dir of [0, Math.PI / 2, -3 * Math.PI / 4]) {
        const manager = questWith(hero('ann', { dir }), enemy('bones'));
        manager.handleGameStateUpdate({
            objectStates: {}, events: [{ type: 'actor_defended', data: { objectID: 'ann', attackerID: 'bones', how: 'block', x: 1000, y: 700 } }],
        });
        const { ctx } = new FakeCanvas(800, 600);
        manager.animationManager.render(ctx, 1000);
        const sparks = ctx.drawn.filter(({ name }) => name === 'fillRect');
        const feet = project({ x: 1000, y: 700 });
        const half = Constants.DEFENCE_SPARK_SIZE_PX / 2;
        const ways = sparks.map(({ x, y }) => [x + half - feet.x, y + half - (feet.y - Constants.BODY_HEIGHT_PX)]);
        // All start at the guard, 20 px from the middle of the body
        ways.forEach(([x, y]) => assert.ok(Math.abs(Math.hypot(x, y) - 20) < 1e-6, `${x}, ${y}`));
        const angleOf = (way) => project({ x: Math.cos(way), y: Math.sin(way) });
        const spread = Constants.DEFENCE_SPARK_SPREAD_RAD;
        const expected = ways.map((_, i) => angleOf(dir + spread * (2 * (i + 0.5) / ways.length - 1)));
        ways.forEach(([x, y], i) => {
            const cos = (x * expected[i].x + y * expected[i].y) / Math.hypot(x, y) / Math.hypot(expected[i].x, expected[i].y);
            assert.ok(cos > 1 - 1e-9, `spark ${i} of ${dir}`);
        });
    }
});

test('an item has an oval shadow, twice as wide as high, where it lies', () => {
    sprites.images = { quest: {} };
    const item = { id: 'item', objectType: 'item', kind: 'bow', own: '', x: 1000, y: 700 };
    const shadow = drawnBy(questWith(hero('ann', { x: 900 }), item)).find(({ name, fillStyle }) => name === 'ellipse' && fillStyle === Constants.ITEM_SHADOW_COLOR);
    const [x, y, halfWidth, halfHeight] = shadow.args;
    assert.deepEqual({ x, y }, project(item));
    assert.ok(Math.abs(halfWidth - 2 * halfHeight) < 1e-9 && halfHeight > 0, `${halfWidth} x ${halfHeight}`);
});

test('the ground repeats at its own size over a large world', () => {
    sprites.images = { [backdropSheet('vale')]: {} };
    const { ctx } = new FakeCanvas();
    drawBackdrop(ctx, 'vale', 2000, 1500);
    const ground = ctx.drawn.map(({ args }) => args.slice(1));
    // Diamonds of 400 px of the ground along each side
    assert.equal(ground.length, 5 * 4);
    assert.ok(ground.every(([, , w, h]) => w === 560 && h === 280));
    const corners = new Set(ground.map(([x, y, w]) => [x + w / 2, y].map(Math.round).join()));
    for (const x of [0, 400, 800, 1200, 1600]) for (const y of [0, 400, 800, 1200]) {
        const corner = project({ x, y });
        assert.ok(corners.has([corner.x, corner.y].map(Math.round).join()), `one begins at ${x}, ${y}`);
    }
});

test('the client knows every weapon of the server, with its numbers', () => {
    const file = new URL('../../backend/pkg/quest/items.json', import.meta.url);
    const { attackSets, defaultWeapon, weapons } = JSON.parse(readFileSync(file, 'utf8'));
    assert.equal(DEFAULT_WEAPON, defaultWeapon);
    const known = [...WEAPONS].map(([weapon, { name, damage, attackSet, rangePx }]) => ({ weapon, name, damage, attackSet, rangePx }));
    assert.deepEqual(known, weapons.map(({ weapon, name, damage, attackSet, primary }) => (
        { weapon, name, damage, attackSet, rangePx: { ...attackSets[attackSet].primary, ...primary }.boltRangePx }
    )));
});

// What an item on the ground draws from the quest sheet
const groundFrame = (kind) => {
    sprites.images = { quest: { sheet: 'quest' } };
    const { ctx } = new FakeCanvas();
    new (RENDERERS.get('item'))(item('item-1-1', { kind })).render(ctx, 0);
    return ctx.drawn.filter(({ name }) => name === 'drawImage').map(({ args }) => String(args.slice(1, 5)));
};

test('AC3.3: each weapon has a sprite of its own, in the hand and on the ground', (t) => {
    const errors = t.mock.method(console, 'error');
    const inHand = {};
    for (const kind of WEAPONS.keys()) {
        const frames = ['', 'windup', 'recovery'].flatMap(sw => [0, 0.2].flatMap(progress => framesOfActor(t, hero('ann', { wpn: kind }), sw, progress)));
        inHand[kind] = new Set(frames.map(frame => frame.split(' ')[0]).filter(frame => frame !== 'hero'));
        assert.ok(inHand[kind].size > 0, kind);
    }
    const all = Object.values(inHand).flatMap(frames => [...frames]);
    assert.equal(new Set(all).size, all.length, `a frame is of two weapons: ${all}`);

    const onGround = [...WEAPONS.keys()].map(groundFrame);
    assert.ok(onGround.every(frames => frames.length === 1));
    assert.equal(new Set(onGround.flat()).size, WEAPONS.size, 'two weapons look the same on the ground');
    assert.equal(errors.mock.callCount(), 0);
});

test('AC3.3: a weapon that the client does not know is drawn as a sword', (t) => {
    const errors = t.mock.method(console, 'error');
    for (const wpn of ['halberd', 'constructor', undefined]) {
        for (const sw of ['', 'windup', 'recovery']) {
            assert.deepEqual(framesOfActor(t, hero('ann', { wpn }), sw), framesOfActor(t, hero('ann', { wpn: 'sword' }), sw));
        }
        assert.deepEqual(groundFrame(wpn), groundFrame('sword'));
    }
    sprites.images = {};
    const shown = textsOf(questWith(hero('ann', { wpn: 'halberd' }), item('item-1-1', { kind: 'halberd' })));
    assert.ok(shown.includes('Weapon: halberd') && shown.includes('E: halberd'), String(shown));
    assert.equal(errors.mock.callCount(), 0);
});

test('a hero draws a bow where it shoots, and the shot sounds as one', (t) => {
    const weapon = (sw, progress) => framesOfActor(t, hero('ann', { wpn: 'bow', dir: SIDES.right }), sw, progress).filter(name => name.startsWith('bow'));
    // To the right on the screen is the one before the last but one of 16 directions
    for (const [sw, progress, frame] of [['windup', 0, 0], ['windup', 0.5, 2], ['windup', 0.81, 4], ['recovery', 0, 5]]) {
        const drawn = weapon(sw, progress);
        assert.ok(drawn.length > 0 && drawn.every(name => name.endsWith(` shot 14 ${frame}`)), String(drawn));
    }
    // Drawn further in each frame of the wind-up, and let go in the next
    assert.deepEqual(poses.POSES.shot.map(({ pull }) => Math.sign(pull)), [1, 1, 1, 1, 1, 0, 0, 0]);
    const pulls = poses.POSES.shot.slice(0, 5).map(({ pull }) => pull);
    assert.ok(pulls.every((pull, i) => i === 0 || pull > pulls[i - 1]) && pulls.at(-1) === 1);
    const { ann } = questWith(hero('ann', { wpn: 'bow' })).gameObjects;
    assert.deepEqual(ann.changeSounds({ sw: 'windup' }, { sw: 'recovery' }), ['shot']);
});

test('a player sees its weapon, and the name and the key of the nearest item in reach', () => {
    const near = item('near', { x: 1030, kind: 'longsword' });
    const nearer = item('nearer', { x: 1000, y: 710 });
    const prompts = (...states) => textsOf(questWith(...states)).filter(text => /^[EY]: /.test(text));
    assert.ok(textsOf(questWith(hero('ann', { wpn: 'longsword' }))).includes('Weapon: Longsword'));
    assert.deepEqual(prompts(hero('ann'), near), ['E: Longsword']);
    assert.deepEqual(prompts(hero('ann'), near, nearer), ['E: Bow']);
    const [a, b] = [item('a'), item('b', { kind: 'longsword' })];
    for (const order of [[a, b], [b, a]]) assert.deepEqual(prompts(hero('ann'), ...order), ['E: Bow'], 'of two at one place the smaller ID');
    assert.deepEqual(prompts(hero('ann'), item('far', { x: 1041 })), []);
    assert.deepEqual(prompts(hero('ann'), item('held', { own: 'bob' })), []);
    assert.deepEqual(prompts(hero('ann', { dead: true }), near), []);
    assert.deepEqual(prompts(hero('bob'), near), [], 'a spectator picks nothing up');
    const manager = questWith(hero('ann'), near);
    manager.handlePadAim(0);
    assert.ok(textsOf(manager).includes('Y: Longsword'));
});

const npc = (id, state) => ({ id, objectType: 'npc', name: id, look: 'maren', x: 1000, y: 750, ...state });

test('a player sees the name of the nearest NPC in reach, and which key talks to it if that does nothing else', () => {
    const shown = (...states) => textsOf(questWith(...states)).filter(text => ['Maren', 'Tobb'].includes(text) || / to talk$/.test(text));
    const [maren, tobb] = [npc('Maren'), npc('Tobb', { y: 745 })];
    assert.deepEqual(shown(hero('ann'), maren), ['Maren', 'E to talk']);
    assert.deepEqual(shown(hero('ann'), maren, tobb), ['Tobb', 'E to talk']);
    assert.deepEqual(shown(hero('ann'), maren, item('bow')), ['Maren'], 'E picks up');
    assert.deepEqual(shown(hero('ann'), npc('Maren', { y: 760 })), ['Maren', 'E to talk']);
    assert.deepEqual(shown(hero('ann'), npc('Maren', { y: 761 })), []);
    assert.deepEqual(shown(hero('ann', { dead: true }), maren), []);
    assert.deepEqual(shown(hero('bob'), maren), [], 'a spectator');
    const manager = questWith(hero('ann'), maren);
    manager.handlePadAim(0);
    assert.ok(textsOf(manager).includes('Y to talk'));
    manager.isTalking = true;
    assert.ok(!textsOf(manager).some(text => / to talk$/.test(text)), 'in a conversation');
});

test('a player sees "T to travel" beside a fire once its hero has touched another one', () => {
    const isShown = (...states) => textsOf(questWith(...states)).includes('T to travel');
    const both = { fires: 'camp,hall', cp: 'camp' };
    assert.ok(isShown(hero('ann', both), fire('camp', 1000, 700)));
    assert.ok(isShown(hero('ann', both), fire('camp', 1000, 736)));
    assert.ok(!isShown(hero('ann', both), fire('camp', 1000, 737)), '37 px away');
    for (let i = 0; i < 8; i++) {
        const [x, y] = [170 + 36 * Math.cos(i * Math.PI / 4), 170 + 36 * Math.sin(i * Math.PI / 4)];
        assert.ok(isShown(hero('ann', { ...both, x, y }), fire('camp', 170, 170)), `in the first ring of arrivals, at ${i}/4 pi`);
    }
    assert.ok(!isShown(hero('ann', { fires: 'camp', cp: 'camp' }), fire('camp', 1000, 700)), 'the only one');
    assert.ok(!isShown(hero('ann', { fires: '' }), fire('camp', 1000, 700)), 'none yet');
    assert.ok(!isShown(hero('ann', { ...both, dead: true }), fire('camp', 1000, 700)), 'a dead hero');
    assert.ok(!isShown(hero('bob', both), fire('camp', 1000, 700)), 'a spectator');
});

test('an NPC stands on its shadow, as a plain shape until its picture is there or for a look that the page does not know', () => {
    const drawn = (look) => {
        const calls = drawnBy(questWith(hero('bob', { x: 200, y: 200 }), npc('n', { look })));
        return { pictures: calls.filter(({ name }) => name === 'drawImage').length, circles: calls.filter(({ name }) => name === 'arc').length };
    };
    const plain = drawn('maren');
    assert.deepEqual(plain.circles, drawn('nobody').circles);
    assert.ok(plain.circles > 0);
    sprites.images = { quest: {} };
    assert.equal(drawn('maren').pictures, drawn('nobody').pictures + 1);
});

test('the page has a picture for each NPC of the server', () => {
    const files = ['vale', 'moor'].map(map => JSON.parse(readFileSync(new URL(`../../backend/pkg/quest/npcs/${map}.json`, import.meta.url))));
    for (const { look } of files.flat()) assert.ok(Object.hasOwn(FRAMES, look), look);
});

test('an item that a hero holds is not drawn on the ground', () => {
    const { ctx } = new FakeCanvas();
    new (RENDERERS.get('item'))(item('held', { own: 'ann' })).render(ctx, 0);
    assert.deepEqual(ctx.drawn, []);
});

// The game client in a room of the quest, with its hero in the middle of the world
const questGame = async (t) => {
    const input = await loadGameWithInput(t);
    const { game } = input;
    const messageOf = (type, payload) => game.handleMessage({ data: JSON.stringify({ type, payload }) });
    const rejoin = (extra) => messageOf('RejoinGameResponse', { success: true, playerId: PLAYER_ID, mapTheme: 'vale', ...extra });
    rejoin({ mapSizeX: 2000, mapSizeY: 1500 });
    messageOf('GameState', { seq: 1, fullUpdate: true, objectStates: byId(hero(PLAYER_ID)) });
    game.gameStateManager.updateCamera(performance.now());
    return { ...input, rejoin };
};

test('a click goes to the place in the world that the canvas shows there', async (t) => {
    const { game } = await questGame(t);
    for (const [x, y] of [[1000, 700], [1100, 700], [900, 650]]) {
        const place = game.toGameCoordinates(overPlace(x, y, game.gameStateManager.camera));
        assert.ok(Math.hypot(place.x - x, place.y - y) < 1e-9, `${x}, ${y}: ${JSON.stringify(place)}`);
    }
});

test('after a dropped connection the walk keys go out again for those that are held', async (t) => {
    const { game, press, rejoin } = await questGame(t);
    ['w', 'd', ' '].forEach(key => press(key));
    const before = game.socket.sent.length;
    rejoin({});
    const again = () => game.socket.sent.slice(before).filter(({ type }) => type === 'Key').map(({ payload }) => payload.key);
    assert.deepEqual(again(), ['W']);
});

test('the trigger of a controller strikes along the aim', async (t) => {
    const { game, padFrame } = await questGame(t);
    padFrame({});
    padFrame({ axes: aimStick(0), buttons: { 7: 1 } });
    const click = game.socket.sent.find(({ type, payload }) => type === 'Click' && payload.isDown);
    const { x, y } = click.payload;
    assert.ok(Math.hypot(x - 1000 - Constants.PAD_RETICLE_DISTANCE_PX, y - 700) < 1e-9, `${x}, ${y}`);
});

// The game with these items, and what it sends for them
const gameWithItems = async (t, ...states) => {
    const input = await questGame(t);
    let seq = 1;
    const update = (...objects) => input.game.handleMessage({ data: JSON.stringify({ type: 'GameState', payload: { seq: ++seq, objectStates: byId(...objects) } }) });
    const actions = () => input.sent().filter(({ type }) => type === 'Action').map(({ payload }) => payload);
    update(...states);
    actions();
    return { ...input, update, actions };
};
const equip = (target) => ({ type: 'equip', target });
const mine = (id, state) => item(id, { own: PLAYER_ID, ...state });

test('AC3.2: the key for the next weapon goes through them in a fixed order, also with two of a kind', async (t) => {
    const { press, actions, update } = await gameWithItems(t, mine('item-9-9'), mine('item-2-2'), mine('item-5-5', { kind: 'longsword' }), item('item-1-1'));
    const order = ['item-5-5', 'item-2-2', 'item-9-9', ''];
    for (const id of [...order, ...order]) {
        press('q');
        assert.deepEqual(actions(), [equip(id)]);
        update(hero(PLAYER_ID, { eq: id, wpn: 'any' }));
    }
});

test('AC3.2: pressed twice in one attack it goes two further, and later on from the weapon of the hero', async (t) => {
    let now = 1000;
    t.mock.method(performance, 'now', () => now);
    const { press, actions, update } = await gameWithItems(t, mine('a', { kind: 'longsword' }), mine('b'));
    const attacking = hero(PLAYER_ID, { sw: 'windup', eq: '' });
    update(attacking);
    press('q');
    now += 100;
    update(attacking);
    press('q');
    assert.deepEqual(actions(), [equip('a'), equip('b')]);
    now += Constants.WEAPON_WANTED_MS;
    press('q');
    assert.deepEqual(actions(), [equip('a')], 'as if the server had refused the others');
    // Whatever else the player does replaces what waits
    press('e');
    press('q');
    assert.deepEqual(actions(), [{ type: 'pickup' }, equip('a')]);
    update(mine('a', { kind: 'longsword', own: 'bob' }));
    press('q');
    assert.deepEqual(actions(), [equip('b')], 'one that the hero does not hold any more');
});

test('AC3.2: the keys for items do nothing in a text field, with a modifier, when dead or without a hero', async (t) => {
    const { game, press, actions, update } = await gameWithItems(t, mine('a'));
    const field = { closest: (selector) => selector.includes('input') };
    for (const key of ['e', 'q', 'i', 'k']) {
        press(key, { target: field });
        press(key, { ctrlKey: true });
        press(key, { repeat: true });
    }
    assert.deepEqual(actions(), []);
    assert.equal(game.openWindow, null);
    update(hero(PLAYER_ID, { dead: true }));
    ['e', 'q'].forEach(key => press(key));
    assert.deepEqual(actions(), []);

    update(hero(PLAYER_ID));
    ['E', 'Q', 'I'].forEach(key => press(key));
    assert.deepEqual(actions(), [{ type: 'pickup' }, equip('a')]);
    assert.equal(game.openWindow, 'inventory');

    // Without a hero in the update the window closes
    game.handleMessage({ data: JSON.stringify({ type: 'GameState', payload: { seq: 99, fullUpdate: true, objectStates: byId(item('a')) } }) });
    assert.deepEqual([game.inventory, game.heroSheet, game.openWindow], [null, null, null]);
    ['e', 'q', 'i', 'k'].forEach(key => press(key));
    assert.deepEqual(actions(), []);
    assert.equal(game.openWindow, null);
});

test('the window of a hero shows its points and what they give, also of an attribute that the page does not know', () => {
    const sheet = (state) => {
        const { level, free, attributes } = heroSheet(hero('ann', state));
        return [level, free, ...attributes.map(({ name, value, points, gives }) => [name, value, points, gives])];
    };
    const none = [['Strength', 10, 0, '+0% melee damage'], ['Dexterity', 10, 0, '+0% ranged damage'], ['Constitution', 10, 0, '+0 health, +0 stamina'], ['Intelligence', 10, 0, '+0 mana']];
    assert.deepEqual(sheet({ attrs: '' }), [1, 0, ...none]);
    assert.deepEqual(sheet({ lvl: 2 }), [2, 3, ...none], 'a server without attributes');
    assert.deepEqual(sheet({ lvl: 20, attrs: 'str:3,con:12,luck:2' }), [20, 40,
        ['Strength', 13, 3, '+3% melee damage'], none[1], ['Constitution', 22, 12, '+24 health, +12 stamina'], none[3], ['luck', 12, 2, null]]);
    assert.deepEqual(sheet({ lvl: 2, attrs: 'int:3' }).at(-1), ['Intelligence', 13, 3, '+6 mana']);
});

test('the window of a hero shows its skills, what they give and what is missing, also of a skill that the page does not know', () => {
    const sheet = (state) => heroSheet(hero('ann', state));
    const row = ({ trees }, id) => trees.flatMap(({ skills }) => skills).find(skill => skill.id === id);
    const buttons = (state) => sheet(state).trees.flatMap(({ skills }) => skills).map(({ canLearn, canUnlearn }) => [canLearn, canUnlearn]);

    const first = sheet({ skills: '' });
    assert.equal(first.freeSkills, 0);
    assert.deepEqual(first.trees.map(({ name, skills }) => [name, ...skills.map(({ id }) => id)]), [['Blade', 'edge', 'bash', 'whirl'], ['Bow', 'flight', 'heavy', 'volley'], ['Endurance', 'vigor', 'breath', 'bulwark', 'challenge'], ['Fire', 'warmth', 'firebolt', 'fireball'],
        ['Frost', 'chill', 'icebolt', 'nova'], ['Lightning', 'storm', 'lightning', 'chain']]);
    assert.deepEqual(first.trees.flatMap(({ skills }) => skills).map(({ name, rank, lastRank, now, next }) => [name, rank, lastRank, now, next]), [
        ['Sharp Edge', 0, 5, '+0% melee damage', '+8%'], ['Bash', 0, 5, '0 damage', '33\u201342'], ['Whirl', 0, 5, '0 damage', '24\u201331'],
        ['True Flight', 0, 5, '+0% ranged damage', '+8%'], ['Heavy Shot', 0, 5, null, null], ['Volley', 0, 5, null, null], ['Vigor', 0, 5, '+0% health', '+8%'],
        ['Deep Breath', 0, 5, '+0% stamina', '+6%'], ['Bulwark', 0, 5, '\u22120% stamina for a blocked blow', '\u22126%'],
        ['Challenge', 0, 5, 'Heals 0', 20],
        ['Warmth', 0, 5, '+0% mana back per second', '+15%'], ['Firebolt', 0, 5, '0 damage', 30], ['Fireball', 0, 5, '0 damage', 35],
        ['Deep Chill', 0, 5, '+0 s for each slow', '+0.4 s'], ['Ice Bolt', 0, 5, '0 damage', 20], ['Frost Nova', 0, 5, '0 damage', 15],
        ['Storm Mastery', 0, 5, '+0% damage of Lightning spells', '+8%'], ['Lightning', 0, 5, '0 damage', 22], ['Chain Lightning', 0, 5, '0 damage', 28],
    ]);
    assert.deepEqual(buttons({}), Array(19).fill([false, false]), 'level 1');
    assert.deepEqual(row(first, 'whirl').missing, ['Needs 20 Strength', 'Needs Bash']);
    assert.deepEqual(row(first, 'volley').missing, ['Needs 20 Dexterity', 'Needs Heavy Shot']);
    assert.deepEqual(row(first, 'bulwark').missing, ['Needs 20 Constitution', 'Needs Vigor']);
    assert.deepEqual(row(first, 'fireball').missing, ['Needs 20 Intelligence', 'Needs Firebolt']);
    assert.deepEqual(row(first, 'nova').missing, ['Needs 20 Intelligence', 'Needs Ice Bolt']);
    assert.deepEqual(row(first, 'chain').missing, ['Needs 20 Intelligence', 'Needs Lightning']);

    const [can, cannot] = [[true, false], [false, false]];
    assert.deepEqual(buttons({ lvl: 2 }), [can, can, cannot, can, can, cannot, can, can, cannot, can, can, can, cannot, can, can, cannot, can, can, cannot], 'a point, and a server without skills');
    assert.deepEqual(buttons({ lvl: 2, skills: 'vigor:1' }), [...Array(6).fill(cannot), [false, true], ...Array(12).fill(cannot)], 'the point is spent');
    assert.deepEqual(row(sheet({ lvl: 20, attrs: 'con:9', skills: 'vigor:1' }), 'bulwark').missing, ['Needs 20 Constitution']);
    assert.deepEqual(row(sheet({ lvl: 20, attrs: 'con:10' }), 'bulwark').missing, ['Needs Vigor']);
    assert.equal(row(sheet({ lvl: 20, attrs: 'con:10', skills: 'vigor:1' }), 'bulwark').canLearn, true);

    const last = sheet({ lvl: 20, skills: 'edge:5,vigor:2,luck:3' });
    const { rank, now, next, canLearn, canUnlearn } = row(last, 'edge');
    assert.deepEqual([last.freeSkills, rank, now, next, canLearn, canUnlearn], [9, 5, '+40% melee damage', null, false, true]);
    assert.deepEqual(last.trees.at(-1), { name: 'Other', skills: [
        { id: 'luck', name: 'luck', rank: 3, lastRank: null, now: null, next: null, details: null, needsWeapon: null, canLearn: true, missing: [], canUnlearn: true, heldBy: null, slots: null },
    ] });

    // Only a learned active skill has slots to choose from
    const slots = (id, state) => row(sheet({ lvl: 20, ...state }), id).slots;
    assert.deepEqual(slots('bash', { skills: 'bash:1,edge:1', bar: ',,bash,' }), [false, false, true, false]);
    assert.deepEqual(slots('bash', { skills: 'bash:1' }), Array(4).fill(false));
    assert.deepEqual([slots('edge', { skills: 'edge:1' }), slots('bash', {})], [null, null]);
});

// A state of a hero with the `times` that the server sends for its learned active skills
const withTimes = (state) => {
    const points = new Map((state.attrs ?? '').split(',').map(part => part.split(':')));
    const learned = (state.skills ?? '').split(',').filter(part => part && !part.endsWith(':0')).map(part => part.split(':')[0]);
    const times = SKILL_TREES.flatMap(({ attribute, skills }) => skills.map(skill => ({ attribute, ...skill })))
        .filter(({ skill, active }) => active && learned.includes(skill))
        .map(({ skill, attribute, active }) => `sword+${skill}:300:400:${Math.round(active.cooldownMs * (1 - 0.005 * (points.get(attribute) ?? 0)))}`);
    return { ...state, times: times.join() };
};

// The table of damages of the active skills, and what they cost: TestActiveSkills_Numbers has the same numbers for the server
test('the window shows the damage, the cost and the cooldown of an active skill, and the weapon that it needs', () => {
    const row = (state, id) => heroSheet(hero('ann', { lvl: 20, ...withTimes(state) })).trees.flatMap(({ skills }) => skills).find(skill => skill.id === id);
    const shown = (state, id) => {
        const { now, next, details, needsWeapon } = row(state, id);
        return [now, next, details, needsWeapon];
    };
    assert.deepEqual(shown({ attrs: 'str:3', skills: 'bash:1' }, 'bash'), ['34\u201343 damage', '40\u201350', '25 stamina, 3.94 s cooldown', null]);
    assert.deepEqual(shown({ attrs: 'str:3', skills: 'bash:1', wpn: 'bow' }, 'bash'), [null, null, '25 stamina, 3.94 s cooldown', 'Needs a melee weapon']);
    assert.deepEqual(shown({ attrs: 'str:3', skills: 'bash:1' }, 'heavy'), [null, null, '25 stamina, 4 s cooldown', 'Needs a ranged weapon']);
    assert.deepEqual(shown({ wpn: 'halberd' }, 'bash').at(-1), 'Needs a melee weapon');
    // That of a learned one is what the server says, and nothing when it says none, as without a bow
    const learned = (skills, times, id) => heroSheet(hero('ann', { lvl: 20, attrs: 'str:3', skills, times })).trees.flatMap(tree => tree.skills).find(skill => skill.id === id).details;
    assert.equal(learned('bash:1', 'sword:140:260,sword+bash:300:400:1230,bow:250:350', 'bash'), '25 stamina, 1.23 s cooldown');
    assert.equal(learned('heavy:1', 'sword:140:260', 'heavy'), '25 stamina');
    // The table of Challenge: TestChallenge_Heal has the same numbers for the server
    for (const [attrs, now, next, details] of [
        ['', 'Heals 20', 25, 'Taunts enemies within 260 px for 6 s. 30 stamina, 30 s cooldown'],
        ['con:1', 'Heals 20', 25, 'Taunts enemies within 262 px for 6 s. 30 stamina, 29.85 s cooldown'],
        ['con:10', 'Heals 25', 30, 'Taunts enemies within 280 px for 6 s. 30 stamina, 28.5 s cooldown'],
        ['con:57', 'Heals 48', 53, 'Taunts enemies within 374 px for 6 s. 26 stamina, 21.45 s cooldown'],
    ]) assert.deepEqual(shown({ attrs, skills: 'challenge:1', wpn: 'bow' }, 'challenge'), [now, next, details, null]);
    assert.deepEqual(shown({ attrs: 'con:57', skills: 'challenge:5' }, 'challenge').slice(0, 2), ['Heals 68', null]);
    for (const [id, attribute, first, passive, wpn, want, [cost, cooldown], bonus] of [
        ['bash', 'str', null, 'edge', 'sword', ['33\u201342', '36\u201346', '55\u201370', '108\u2013138'], [22, '2.86']],
        ['whirl', 'str', 'bash', 'edge', 'sword', ['25\u201332', '28\u201335', '39\u201349', '85\u2013108'], [31, '4.29'], '+25% from Bash, 5% for each rank. '],
        ['heavy', 'dex', null, 'flight', 'bow', ['24\u201336', '26\u201340', '38\u201358', '76\u2013113'], [22, '2.86']],
        ['volley', 'dex', 'heavy', 'flight', 'bow', ['3 \u00d7 9\u201313', '3 \u00d7 10\u201314', '3 \u00d7 14\u201320', '3 \u00d7 30\u201344'], [25, '4.29'], '+15% from Heavy Shot, 3% for each rank. '],
    ]) {
        [[0, 1, 1, 0], [10, 1, 1, 0], [0, 5, 1, 0], [57, 5, 5, 5]].forEach(([points, rank, firstRank, passiveRank], i) => {
            const ranks = { [id]: rank, [passive]: passiveRank, ...(first ? { [first]: firstRank } : {}) };
            const skills = Object.entries(ranks).map(([skill, n]) => `${skill}:${n}`).join(',');
            const { now, next, details } = row({ wpn, attrs: `${attribute}:${points}`, skills }, id);
            assert.equal(now, `${want[i]} damage`, `${id}, column ${i + 1}`);
            assert.equal(next === null, rank === 5);
            if (i === 3) assert.equal(details, `${bonus ?? ''}${cost} stamina, ${cooldown} s cooldown`);
        });
    }
});

// TestFire_Numbers has the same numbers for the server
test('the window shows the damage, the mana and the cooldown of a spell, whatever the weapon', () => {
    const shown = (state, id) => {
        const skills = heroSheet(hero('ann', { lvl: 20, ...withTimes(state) })).trees.flatMap(tree => tree.skills);
        const { now, next, details, needsWeapon } = skills.find(skill => skill.id === id);
        return [now, next, details, needsWeapon];
    };
    for (const wpn of ['sword', 'bow', 'halberd']) for (const [points, ranks, firebolt, fireball] of [
        [0, [1, 1], ['30 damage', 38, '12 mana, 1.5 s cooldown'], ['38 damage', 47, '+3 from Firebolt, 3 for each rank. Explodes within 60 px. 25 mana, 4 s cooldown']],
        [3, [1, 0], ['31 damage', 39, '11.9 mana, 1.48 s cooldown'], ['0 damage', 39, '+3 from Firebolt, 3 for each rank. Explodes within 60 px. 24.8 mana, 3.94 s cooldown']],
        [10, [1, 1], ['33 damage', 42, '11.7 mana, 1.43 s cooldown'], ['42 damage', 52, '+3 from Firebolt, 3 for each rank. Explodes within 60 px. 24.4 mana, 3.8 s cooldown']],
        [57, [5, 5], ['97 damage', null, '10.3 mana, 1.07 s cooldown'], ['135 damage', null, '+15 from Firebolt, 3 for each rank. Explodes within 60 px. 21.4 mana, 2.86 s cooldown']],
    ]) {
        const state = { wpn, attrs: `int:${points},str:5`, skills: `edge:5,firebolt:${ranks[0]},fireball:${ranks[1]}` };
        assert.deepEqual(shown(state, 'firebolt'), [...firebolt, null], `${points} points with a ${wpn}`);
        assert.deepEqual(shown(state, 'fireball'), [...fireball, null], `${points} points with a ${wpn}`);
    }
});

// AC2.5 of the active skills
// TestFrostAndLightning_Numbers has the same numbers for the server
test('AC3.1: the window shows what the spells of Frost and Lightning do, how long they slow, and what the passive skills add', () => {
    const shown = (attrs, skills, id) => {
        const { now, next, details } = heroSheet(hero('ann', { lvl: 20, ...withTimes({ attrs, skills }) })).trees.flatMap(tree => tree.skills).find(skill => skill.id === id);
        return [now, next, details];
    };
    const all = (rank) => ['chill', 'icebolt', 'nova', 'storm', 'lightning', 'chain'].map(id => `${id}:${rank}`).join();
    const strikes = 'Strikes up to 3 enemies: one within 240 px, and then each within 120 px of the last';
    for (const [id, atFirst, atLast] of [
        ['icebolt', ['20 damage', 26, 'Slows for 2 s. 12 mana, 2 s cooldown'], ['69 damage', null, 'Slows for 4 s. 10.3 mana, 1.43 s cooldown']],
        ['nova', ['17 damage', 22, '+2 from Ice Bolt, 2 for each rank. Hits all enemies within 100 px. Slows for 2 s. 25 mana, 6 s cooldown'],
            ['71 damage', null, '+10 from Ice Bolt, 2 for each rank. Hits all enemies within 100 px. Slows for 4 s. 21.4 mana, 4.29 s cooldown']],
        ['lightning', ['22 damage', 28, 'Flies through enemies. 14 mana, 2.5 s cooldown'], ['91 damage', null, 'Flies through enemies. 12 mana, 1.79 s cooldown']],
        ['chain', ['31 damage', 38, `+3 from Lightning, 3 for each rank. ${strikes}. 28 mana, 6 s cooldown`],
            ['140 damage', null, `+15 from Lightning, 3 for each rank. ${strikes}. 24 mana, 4.29 s cooldown`]],
    ]) {
        assert.deepEqual(shown('', 'icebolt:1,nova:1,lightning:1,chain:1', id), atFirst);
        assert.deepEqual(shown('int:57', all(5), id), atLast);
    }
    assert.deepEqual(shown('', all(2), 'chill').slice(0, 2), ['+0.8 s for each slow', '+1.2 s']);
    assert.deepEqual(shown('', all(2), 'storm').slice(0, 2), ['+16% damage of Lightning spells', '+24%']);
    // Storm Mastery does nothing for the other trees
    assert.deepEqual(shown('', 'storm:5,firebolt:1', 'firebolt').slice(0, 2), ['30 damage', 38]);
});

test('each active skill has a clip and a sound of its own, for the own hero and for others', (t) => {
    const skills = { bash: 'sword', whirl: 'sword', heavy: 'bow', volley: 'bow', challenge: 'sword', firebolt: 'sword', fireball: 'bow',
        icebolt: 'sword', nova: 'sword', lightning: 'bow', chain: 'sword' };
    // What the own hero shows is what its prediction says, and what others do is what the server says
    for (const isOwn of [true, false]) {
        const clipOf = (wpn, atk) => {
            sprites.images = { tiles: { sheet: 'tiles' } };
            loadHeroSheets(t);
            const manager = questWith(hero('ann'), hero('bob', { x: 1050 }));
            const shown = manager.gameObjects[isOwn ? 'ann' : 'bob'];
            Object.assign(shown.serverState, { wpn, atk: isOwn ? '' : atk });
            const clips = ['windup', 'recovery'].flatMap((sw) => {
                shown.serverState.sw = isOwn ? '' : sw;
                if (isOwn) shown.prediction = { at: () => ({ x: 1000, y: 700, dx: 0, dy: 0, sw, atk, act: '', startedBy: null }) };
                shown.animation.show(sw, {}, performance.now());
                const drawn = heroDrawn(shown, performance.now());
                assert.ok(drawn.some(({ layer }) => layer === wpn), `${wpn} shows in ${atk}`);
                return drawn.map(({ clip }) => clip);
            });
            assert.equal(new Set(clips).size, 1, `${atk} with a ${wpn}: ${clips}`);
            return clips[0];
        };
        // A newer skill looks as a strike, and so does one that the weapon has no pictures for
        const expected = {
            sword: { '': 'strike', bash: 'bash', whirl: 'whirl', challenge: 'raise', nova: 'raise', chain: 'raise', firebolt: 'cast', fireball: 'cast', icebolt: 'cast', lightning: 'cast', leap: 'strike' },
            bow: { '': 'shot', heavy: 'shot', volley: 'shot', challenge: 'raise', nova: 'raise', chain: 'raise', firebolt: 'cast', fireball: 'cast', icebolt: 'cast', lightning: 'cast', bash: 'shot' },
            greatsword: { '': 'strikeTwo', bash: 'bash', whirl: 'whirl', nova: 'raise', firebolt: 'cast' },
            longsword: { '': 'strike', bash: 'bash', whirl: 'whirl', nova: 'raise', firebolt: 'cast' },
        };
        for (const [wpn, clips] of Object.entries(expected)) for (const [atk, clip] of Object.entries(clips)) {
            assert.equal(clipOf(wpn, atk), clip, `${atk} with a ${wpn}, the own hero: ${isOwn}`);
        }
    }

    for (const id of ['ann', 'bob']) {
        const manager = questWith(hero('ann'), hero('bob'));
        const played = t.mock.method(manager.sounds, 'play', () => {});
        let seq = 1;
        const names = Object.entries({ ...skills, '': 'sword' }).map(([atk, wpn]) => {
            for (const sw of ['windup', 'recovery', '']) {
                manager.handleGameStateUpdate({ seq: ++seq, objectStates: byId(hero(id, { wpn, sw, atk: sw && atk })) });
            }
            return played.mock.calls.at(-1).arguments;
        });
        assert.equal(played.mock.callCount(), 12);
        assert.deepEqual(names.map(([name]) => name), ['bash', 'whirl', 'heavy', 'volley', 'challenge', 'firebolt', 'fireball', 'icebolt', 'nova', 'lightning', 'chain', 'swing']);
        assert.ok(names.every(([name, isOwn]) => SOUNDS[name] && isOwn === (id === 'ann')));
    }
    const names = ['swing', 'shot', ...Object.keys(skills), 'explosion'];
    assert.equal(new Set(names.map(name => JSON.stringify(SOUNDS[name]))).size, names.length);
});

test('a flame, a shard or a spark grows in front of a hero that casts a spell, and is gone as the bolt flies', (t) => {
    sprites.images.tiles = { sheet: 'tiles' };
    loadHeroSheets(t);
    const flame = (atk, sw, progress, cast = atk) => {
        const { bob } = questWith(hero('bob', { atk, dir: unprojectAngle(0), ...partAt(sw, progress) })).gameObjects;
        bob.animate(1000, 0);
        const { ctx } = new FakeCanvas();
        bob.render(ctx, 1000);
        const { x, y, w, h } = FRAMES[cast] ?? {};
        const drawn = ctx.drawn.find(({ name, args }) => name === 'drawImage' && args[0].sheet === 'quest' && args[1] === x && args[2] === y && args[3] === w && args[4] === h);
        return drawn && { scale: drawn.scale, isAhead: drawn.x > project({ x: 1000, y: 700 }).x };
    };
    for (const [atk, cast] of [['firebolt'], ['fireball'], ['icebolt'], ['lightning'], ['chain', 'lightning']]) {
        const [early, late] = [flame(atk, 'windup', 1 / 3, cast), flame(atk, 'windup', 1, cast)];
        // As long as the projection shows the way to the right
        assertNear(early.scale, projectedLength(unprojectAngle(0)) / 3, `${atk} early`);
        assertNear(late.scale, projectedLength(unprojectAngle(0)), `${atk} late`);
        assert.ok(late.isAhead, `the flame of ${atk} is in front of the hero`);
        assert.equal(flame(atk, 'recovery', 0.03, cast), undefined);
    }
    assert.equal(flame('bash', 'windup', 0.3), undefined);
});

test('an explosion covers the ground as far as it harms, then fades, and is heard, louder by who caused it', (t) => {
    for (const [attackerID, isOwn] of [['ann', true], ['bob', false]]) {
        const manager = questWith(hero('ann'), hero('bob'));
        const played = t.mock.method(manager.sounds, 'play', () => {});
        let now = 5000;
        t.mock.method(performance, 'now', () => now);
        manager.handleGameStateUpdate({ seq: 2, objectStates: {}, events: [{ type: 'exploded', data: { x: 1030, y: 710, radius: 60, attackerID } }] });
        assert.deepEqual(played.mock.calls.map(call => call.arguments), [['explosion', isOwn]]);
        const ovals = (timestamp) => {
            const { ctx } = new FakeCanvas();
            manager.animationManager.render(ctx, timestamp);
            return ctx.drawn.filter(({ name }) => name === 'ellipse');
        };
        const { x, y } = project({ x: 1030, y: 710 });
        const widest = (timestamp) => Math.max(...ovals(timestamp).map(({ args }) => args[2]));
        assert.ok(widest(5040) < groundOval(60)[0]);
        const grown = ovals(5000 + Constants.EXPLOSION_GROW_SEC * 1000 + 1)[0];
        assert.deepEqual(grown.args.slice(0, 4), [x, y, ...groundOval(60)]);
        assert.ok(ovals(5300)[0].alpha < grown.alpha);
        assert.equal(ovals(5000 + Constants.EXPLOSION_TIME_SEC * 1000 + 1).length, 0);
        t.mock.reset();
    }
});

test('AC3.2: Frost Nova draws a ring of ice as far as it harms, faint in the wind-up, which then grows and fades, by the own hero and by others', () => {
    for (const isOwn of [true, false]) {
        const manager = questWith(hero('ann'), hero('bob'));
        const caster = manager.gameObjects[isOwn ? 'ann' : 'bob'];
        // What the own hero shows is what its prediction says
        const ring = (atk, sw, ms, dead = false) => {
            const part = { atk, sw, act: '', endMs: sw && 1400, partMs: sw && 400 };
            Object.assign(caster.serverState, isOwn ? { atk: '', sw: '' } : part, { dead });
            if (isOwn) caster.interpPosition = () => ({ predictedX: 1000, predictedY: 700 });
            if (isOwn) caster.predicted = { dx: 0, dy: 0, startedBy: null, ...part };
            caster.animation = new Animation();
            caster.animate(1000 + ms, 1000 + ms);
            const { ctx } = new FakeCanvas();
            caster.renderGround(ctx, 1000 + ms);
            const [, oval] = ctx.drawn.filter(({ name }) => name === 'ellipse'); // The first is its shadow
            return oval && { at: oval.args.slice(0, 4), alpha: ctx.strokes[0].alpha, shards: ctx.polygons.length };
        };
        const { x, y } = project({ x: 1000, y: 700 });
        const whole = [x, y, ...groundOval(14 + 100)];
        const [windup, early, grown, late] = [ring('nova', 'windup', 100), ring('nova', 'recovery', 50), ring('nova', 'recovery', 160), ring('nova', 'recovery', 300)];
        assert.deepEqual(windup.at, whole);
        assert.equal(windup.shards, 0);
        assert.ok(early.at[2] < whole[2]);
        assert.deepEqual([grown.at, late.at], [whole, whole]);
        assert.ok(grown.alpha > windup.alpha && late.alpha < grown.alpha);
        assert.equal(grown.shards, Constants.NOVA_SHARD_COUNT);
        for (const none of [ring('nova', 'recovery', 400), ring('nova', '', 50), ring('nova', 'recovery', 50, true), ring('whirl', 'recovery', 50), ring('icebolt', 'windup', 50)]) {
            assert.equal(none, undefined);
        }
    }
});

test('AC3.2: the path of Chain Lightning goes from body to body, and sparks at its caster if it strikes nobody', (t) => {
    for (const attackerID of ['ann', 'bob']) {
        const manager = questWith(hero('ann'), hero('bob'));
        const played = t.mock.method(manager.sounds, 'play', () => {});
        t.mock.method(performance, 'now', () => 5000);
        const places = [[1000, 700], [1100, 700], [1150, 760]];
        const pathsOf = (points, atMs) => {
            manager.animationManager.reset();
            manager.handleGameStateUpdate({ seq: 2, objectStates: byId(hero(attackerID)), events: [{ type: 'chained', data: { attackerID, x: 1000, y: 700, points } }] });
            const { ctx } = new FakeCanvas();
            manager.animationManager.render(ctx, atMs);
            assert.equal(new Set(ctx.strokes.map(({ strokeStyle }) => strokeStyle)).size, atMs < 5400 ? 3 : 0);
            return ctx.strokes[0]?.paths;
        };
        const bodies = places.map(([x, y]) => {
            const at = project({ x, y });
            return [at.x, at.y - Constants.BODY_HEIGHT_PX];
        });
        const paths = pathsOf(places, 5100);
        for (const i of [0, 1]) {
            const way = paths[i];
            assert.deepEqual([way[0], way.at(-1)], [bodies[i], bodies[i + 1]]);
            assert.ok(way.length > 3, 'it has corners');
        }
        // And sparks around the two
        assert.deepEqual(paths.slice(2).map(([from]) => from), [...Array(6).fill(bodies[1]), ...Array(6).fill(bodies[2])]);
        assert.deepEqual(pathsOf(places.slice(0, 1), 5100).map(([from]) => from), Array(6).fill(bodies[0]));
        assert.equal(pathsOf(places, 5000 + Constants.CHAIN_TIME_SEC * 1000), undefined);
        // Its sound is that of the cast
        assert.equal(played.mock.callCount(), 0);
        t.mock.reset();
    }
});

test('AC1.1: a slow enemy is drawn bluish, and is as before when the slow is over', (t) => {
    const tinted = t.mock.method(sprites, 'filledFrame', (name, fill) => ({ name, fill }));
    const drawnAlone = (state) => {
        const { ctx } = new FakeCanvas();
        questWith(enemy('bones', state)).gameObjects.bones.render(ctx, performance.now());
        return ctx.drawn;
    };
    for (const kind of ENEMY_LOOKS.keys()) {
        const coatsOf = (slow) => {
            sprites.images = { quest: { sheet: 'quest' }, tiles: { sheet: 'tiles' } };
            return drawnAlone({ kind, slow }).filter(({ name, args }) => name === 'drawImage' && args[0].fill);
        };
        const [coat, ...others] = coatsOf(4200);
        assert.equal(others.length, 0);
        assert.deepEqual([coat.args[0].fill, coat.alpha], [Constants.ACTOR_SLOW_COLOR, Constants.ACTOR_SLOW_ALPHA]);
        assert.ok(coat.args[0].name.startsWith(ENEMY_LOOKS.get(kind).sprite), coat.args[0].name);
        for (const slow of [0, undefined]) assert.equal(coatsOf(slow).length, 0);
        // And before the pictures load
        sprites.images = {};
        const colorOf = (slow) => drawnAlone({ kind, slow }).find(({ name }) => name === 'arc').fillStyle;
        assert.deepEqual([colorOf(4200), colorOf(0)], [Constants.ACTOR_SLOW_COLOR, ENEMY_LOOKS.get(kind).color]);
    }
    assert.ok(tinted.mock.callCount() > 0);
});

// AC2.5 of the active skills: the bolt of Heavy Shot is wider
test('a bolt is drawn at its radius, with its tip at the front of the circle that hits', () => {
    const boxOf = (rad, atk = '') => {
        sprites.images = { quest: { sheet: 'quest' } };
        const bolt = new (RENDERERS.get('bolt'))({ id: 'bolt-1', objectType: 'bolt', x: 1000, y: 700, dx: 0, dy: 0, dir: unprojectAngle(0), rad, atk });
        const { ctx } = new FakeCanvas();
        bolt.render(ctx, performance.now());
        const { args, scale, x: left, y: top } = ctx.drawn.find(({ name }) => name === 'drawImage');
        // Turned to the right, it is as thick as on the ground, and 99% as long
        const [width, height] = [args[7] * scale, args[8] * bolt.scale];
        const { left: from, right: to } = bolt.bodyBox(performance.now());
        const middle = project({ x: 1000, y: 700 });
        return { tip: left + width - middle.x, height, aside: top + height / 2 - (middle.y - Constants.BODY_HEIGHT_PX), box: to - from };
    };
    // Each has a picture of its own, in which a pixel is a game pixel. A radius without one scales that of the next smaller
    for (const [rad, { w, h }, scale, atk] of [
        [5, FRAMES.bolt, 1], [8, FRAMES.heavyBolt, 1, 'heavy'], [4, FRAMES.bolt, 0.8], [10, FRAMES.heavyBolt, 1.25],
        [6, FRAMES.firebolt, 1, 'firebolt'], [9, FRAMES.fireball, 1, 'fireball'],
        [6, FRAMES.icebolt, 1, 'icebolt'], [5, FRAMES.lightning, 1, 'lightning'],
    ]) {
        const want = { tip: rad * project({ x: 1, y: -1 }).x / Math.SQRT2, height: h * scale, aside: 0, box: w * scale };
        const drawn = boxOf(rad, atk);
        Object.keys(want).forEach(key => assertNear(drawn[key], want[key], `${key} at ${rad} px`));
    }
});

test('a point that a learned skill needs cannot be taken back, and the window says which skill', () => {
    const held = (con, skills) => {
        const { attributes, trees } = heroSheet(hero('ann', { lvl: 20, attrs: `str:1,con:${con}`, skills }));
        const vigor = trees.find(({ name }) => name === 'Endurance').skills[0];
        return [...attributes.map(({ canLower, heldBy }) => [canLower, heldBy]), [vigor.canUnlearn, vigor.heldBy]];
    };
    const free = [true, null];
    const none = [false, null];
    assert.deepEqual(held(10, 'vigor:1'), [free, none, free, none, free]);
    assert.deepEqual(held(10, 'vigor:1,bulwark:2'), [free, none, [false, 'Bulwark needs 20'], none, [false, 'Bulwark needs rank 1']]);
    assert.deepEqual(held(11, 'vigor:2,bulwark:2'), [free, none, free, none, free]);
});

// AC3.2
test('the inventory says what each weapon does with the points of the hero, and how fast and how far', () => {
    const times = 'sword:140:260,longsword:240:460,bow:250:350,greatsword:350:650,halberd:1:2';
    const items = ['bow', 'greatsword', 'halberd', 'longsword'].map(kind => ({ objectType: 'item', id: kind, kind, own: 'ann' }));
    const shown = (state) => {
        const { gameObjects } = questWith(...items);
        return weaponsOf(gameObjects, hero('ann', state)).map(({ name, details }) => [name, details]);
    };
    assert.deepEqual(shown({ times }), [
        ['Sword', '22\u201328 damage, melee, 0.4 s, reach 34'], ['Longsword', '34\u201356 damage, melee, 0.7 s, reach 46'],
        ['Bow', '12\u201318 damage, ranged, 0.6 s, range 360'], ['Greatsword', '50\u201390 damage, melee, 1 s, reach 60'], ['halberd', null],
    ]);
    assert.equal(shown({ times, attrs: 'str:3' })[0][1], '23\u201329 damage, melee, 0.4 s, reach 34');
    // The time is that of the server
    assert.equal(shown({ times: 'sword:150:300' })[0][1], '22\u201328 damage, melee, 0.45 s, reach 34');
    assert.equal(shown({})[0][1], '22\u201328 damage, melee, reach 34');
    assert.equal(rangeText({ min: 5, max: 5 }), '5');
});

test('the damage of a weapon is that of the server for every table value, and the other attribute changes nothing', () => {
    const ends = (state, [min, max], set) => Object.values(damageOf(state, { min, max }, set));
    for (const [damage, id, attackSet, other, want] of [
        [[22, 28], 'str', 'melee', 'ranged', [[22, 28], [23, 29], [24, 31], [26, 34], [29, 36], [35, 44]]],
        [[34, 56], 'str', 'melee', 'ranged', [[34, 56], [36, 59], [37, 62], [41, 67], [44, 73], [53, 88]]],
        [[12, 18], 'dex', 'ranged', 'melee', [[12, 18], [13, 19], [13, 20], [14, 22], [16, 23], [19, 28]]],
    ]) {
        const damages = (set) => [0, 5, 10, 20, 30, 57].map(points => ends({ attrs: points ? `${id}:${points}` : '' }, damage, set));
        assert.deepEqual(damages(attackSet), want);
        assert.deepEqual(damages(other), want.map(() => damage));
    }
    // At each rank of a skill, and at rank 5 with 20 and 67 of the attribute
    for (const [damage, skill, id, attackSet, other, want, more] of [
        [[22, 28], 'edge', 'str', 'melee', 'ranged', [[22, 28], [24, 30], [26, 32], [27, 35], [29, 37], [31, 39]], [[33, 42], [43, 55]]],
        [[34, 56], 'edge', 'str', 'melee', 'ranged', [[34, 56], [37, 60], [39, 65], [42, 69], [45, 74], [48, 78]], [[51, 84], [67, 110]]],
        [[12, 18], 'flight', 'dex', 'ranged', 'melee', [[12, 18], [13, 19], [14, 21], [15, 22], [16, 24], [17, 25]], [[18, 27], [24, 35]]],
    ]) {
        const damages = (set) => want.map((_, rank) => ends({ attrs: '', skills: rank ? `${skill}:${rank}` : '' }, damage, set));
        assert.deepEqual(damages(attackSet), want);
        assert.deepEqual(damages(other), want.map(() => damage));
        assert.deepEqual([10, 57].map(points => ends({ attrs: `${id}:${points}`, skills: `${skill}:5` }, damage, attackSet)), more);
    }
});

test('raising sends as many actions as there are points and no more than asked for, also of a dead hero, and a skill one', async (t) => {
    const { game, actions, update } = await gameWithItems(t);
    const raise = { type: 'raise', target: 'str' };
    game.raiseAttribute('str', 5);
    assert.deepEqual(actions(), [], 'without a point');
    update(hero(PLAYER_ID, { lvl: 2, dead: true }));
    game.raiseAttribute('str', 5);
    assert.deepEqual(actions(), [raise, raise, raise]);
    update(hero(PLAYER_ID, { lvl: 4, attrs: 'con:1' }));
    game.raiseAttribute('str', 5);
    assert.deepEqual(actions(), Array(5).fill(raise));
    game.raiseAttribute('str', 1);
    game.lowerAttribute('con');
    game.resetAttributes();
    assert.deepEqual(actions(), [raise, { type: 'lower', target: 'con' }, { type: 'resetAttributes' }]);
    game.learnSkill('vigor');
    game.unlearnSkill('vigor');
    game.resetSkills();
    assert.deepEqual(actions(), [{ type: 'learn', target: 'vigor' }, { type: 'unlearn', target: 'vigor' }, { type: 'resetSkills' }]);
});

test('one window of the hero is open at a time, and its key closes it again', async (t) => {
    const { game, press, actions } = await gameWithItems(t);
    const heard = [];
    game.options.onOpenWindowChange = (name) => heard.push(name);
    ['k', 'i', 'k', 'K'].forEach(key => press(key));
    assert.deepEqual(heard, ['hero', 'inventory', 'hero', null]);
    assert.deepEqual(actions(), []);
});

test('AC3.2: Y of a controller picks up and RB takes the next weapon, once for each press', async (t) => {
    const { padFrame, actions } = await gameWithItems(t, mine('a'));
    padFrame({});
    for (const [button, action] of [[3, { type: 'pickup' }], [5, equip('a')]]) {
        padFrame({ buttons: { [button]: 1 } });
        padFrame({ buttons: { [button]: 1 } });
        padFrame({});
        assert.deepEqual(actions(), [action]);
    }
});

test('AC3.1: the page hears what the hero has, only when that changes', async (t) => {
    const { game, update } = await gameWithItems(t);
    const times = 'sword:140:260,bow:250:350';
    update(hero(PLAYER_ID, { times }));
    const heard = [];
    game.options.onInventoryChange = (inventory) => heard.push(inventory);
    const sword = { id: '', name: 'Sword', attackSet: 'melee', details: '22\u201328 damage, melee, 0.4 s, reach 34' };
    const bow = { id: 'a', name: 'Bow', attackSet: 'ranged', details: '12\u201318 damage, ranged, 0.6 s, range 360' };
    update(mine('a'));
    update(hero(PLAYER_ID, { x: 1010, times }));
    update(hero(PLAYER_ID, { x: 1020, wpn: 'bow', eq: 'a', times }));
    update(hero(PLAYER_ID, { dead: true, wpn: 'bow', eq: 'a', times }));
    assert.deepEqual(heard, [
        { weapons: [{ ...sword, isEquipped: true }, { ...bow, isEquipped: false }], canAct: true },
        { weapons: [{ ...sword, isEquipped: false }, { ...bow, isEquipped: true }], canAct: true },
        { weapons: [{ ...sword, isEquipped: false }, { ...bow, isEquipped: true }], canAct: false },
    ]);
});
