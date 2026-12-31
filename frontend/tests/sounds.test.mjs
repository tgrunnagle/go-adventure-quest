import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { beforeEach, test } from 'node:test';

import { GameStateManager } from '../public/GameStateManager.js';
import { OWN_ONLY_SOUNDS, SoundPlayer, SOUNDS } from '../public/Sounds.js';
import { sprites } from '../public/Sprites.js';
import {
    actorDied, boltState, FakeAudioContext, FakeCanvas, fakeClock, heroState, installFakeBrowser, statesById,
} from './fake-browser.mjs';

const browser = installFakeBrowser();
const { default: game } = await import('../public/GameModule.js');

let stored;

beforeEach(() => {
    stored = {};
    window.AudioContext = FakeAudioContext;
    window.localStorage = {
        getItem: (key) => stored[key] ?? null,
        setItem: (key, value) => { stored[key] = value; },
    };
    FakeAudioContext.created = [];
    sprites.images = {};
});

// A manager that has seen the states, with the sounds it plays listed as
// [name, whether the current player caused it]
const managerWith = (...states) => {
    const manager = new GameStateManager();
    manager.setCanvasSize(800, 800);
    const played = [];
    manager.sounds.play = (name, isOwn) => played.push([name, isOwn]);
    manager.setCurrentPlayerObjectId('p1');
    manager.handleGameStateUpdate({ fullUpdate: true, objectStates: statesById(...states) });
    return { manager, played };
};

const changes = [
    { name: 'blow with the sword', sound: 'swing', from: { sw: 'windup' }, to: { sw: 'recovery' } },
    { name: 'shot with a bow', sound: 'shot', from: { sw: 'windup', wpn: 'bow' }, to: { sw: 'recovery', wpn: 'bow' } },
    { name: 'wind-up that starts', sound: null, from: {}, to: { sw: 'windup' } },
    { name: 'death in a wind-up', sound: null, from: { sw: 'windup' }, to: { sw: '', dead: true } },
    { name: 'roll', sound: 'roll', from: {}, to: { act: 'roll' } },
    { name: 'roll after a roll', sound: 'roll', from: { act: 'recover' }, to: { act: 'roll' } },
    { name: 'end of a roll', sound: null, from: { act: 'roll' }, to: { act: 'recover' } },
    { name: 'stagger', sound: 'stagger', from: { act: 'guard' }, to: { act: 'stagger' } },
    { name: 'end of a stagger', sound: null, from: { act: 'stagger' }, to: { act: '' } },
    { name: 'guard', sound: null, from: {}, to: { act: 'guard' } },
    { name: 'new checkpoint', sound: 'checkpoint', from: { cp: 'a' }, to: { cp: 'b' } },
    { name: 'new level', sound: 'level', from: { lvl: 1 }, to: { lvl: 2 } },
    { name: 'reset of the level', sound: null, from: { lvl: 2 }, to: { lvl: 1 } },
    { name: 'respawn', sound: null, from: { dead: true }, to: {} },
    { name: 'movement', sound: null, from: { x: 100 }, to: { x: 120, dx: 170 } },
];

test('each change plays its sound once', () => {
    for (const id of ['p1', 'p2']) {
        for (const { name, sound, from, to } of changes) {
            const { manager, played } = managerWith(heroState(id, from));
            const next = { objectStates: statesById(heroState(id, to)) };
            manager.handleGameStateUpdate(next);
            manager.handleGameStateUpdate(next);
            // Some are heard only by the player who causes them
            const heard = sound && (id === 'p1' || !OWN_ONLY_SOUNDS.has(sound));
            assert.deepEqual(played, heard ? [[sound, id === 'p1']] : [], `${name} of ${id}`);
        }
    }

    for (const killerID of ['p1', 'p2']) {
        const { manager, played } = managerWith(heroState('p1'), heroState('p2'), heroState('p3'));
        manager.handleGameStateUpdate({
            objectStates: statesById(heroState('p3', { dead: true })),
            events: [
                { type: 'actor_hit', data: { objectID: 'p3', attackerID: killerID } },
                actorDied('p3', [killerID]),
            ],
        });
        assert.deepEqual(played, [['hit', killerID === 'p1'], ['kill', killerID === 'p1']]);
    }
});

test('joining and resets are silent', () => {
    const { manager, played } = managerWith(
        heroState('p1', { sw: 'windup' }), heroState('p2', { cp: 'a' }), heroState('p3', { dead: true }), boltState('a1'));
    manager.render(new FakeCanvas().ctx, performance.now() + 2500);
    assert.deepEqual(played, [], 'joining, with an attack that began before');

    for (const fullUpdate of [true, false]) {
        for (const before of [{}, { sw: 'windup' }, { cp: 'a', dead: true }]) {
            const reset = managerWith(heroState('p1', before), heroState('p2', before));
            reset.manager.handleGameStateUpdate({ fullUpdate, objectStates: statesById(heroState('p1'), heroState('p2')) });
            assert.deepEqual(reset.played, [], `reset by a ${fullUpdate ? 'full' : 'partial'} update`);
        }
    }
});

// The game names a sound where it plays it, or in the look of an actor or a weapon
test('every sound is used, and every sound that is used exists', () => {
    const folder = new URL('../public/', import.meta.url);
    const files = readdirSync(folder, { recursive: true }).filter(file => file.endsWith('.js') && file !== 'Sounds.js');
    const source = files.map(file => readFileSync(new URL(file.replaceAll('\\', '/'), folder), 'utf8')).join('\n');
    const uses = [
        /playSound(?:Of)?\([^)]*?'(\w+)'/g, /(?:attackSound|sound): '(\w+)'/g, /\? \['(\w+)'\] : \[\]/g,
        /\['(\w+)', Constants\.DEFENCE_/g, // Of a guard, by how it meets a blow
    ].flatMap(pattern => [...source.matchAll(pattern)].map(([, name]) => name));
    assert.deepEqual([...new Set(uses)].sort(), Object.keys(SOUNDS).sort());
    OWN_ONLY_SOUNDS.forEach(name => assert.ok(name in SOUNDS, name));
});

test('no audio leaves the game running', (t) => {
    const clock = fakeClock(t);
    const error = t.mock.method(console, 'error', () => {});
    const playGame = () => {
        game.cleanupGame();
        const canvas = new FakeCanvas();
        game.initGame(canvas, 'room', 'p1', 'token', 800, 800);
        const update = (payload) => game.handleMessage({ data: JSON.stringify({ type: 'GameState', payload }) });
        update({ fullUpdate: true, objectStates: statesById(heroState('p1', { sw: 'windup' }), heroState('p2', { x: 300 })) });
        update({ objectStates: statesById(heroState('p1', { sw: 'recovery' })), events: [actorDied('p2', ['p1'])] });
        game.animate(clock.now + 100);
        assert.ok(canvas.ctx.drawn.some(({ name, x }) => name === 'arc' && x > 50), 'the players are drawn');
        assert.equal(error.mock.callCount(), 0);
    };

    playGame();
    assert.equal(FakeAudioContext.created.length, 0, 'nothing is opened before the first click or key');

    for (const AudioContext of [undefined, class { constructor() { throw new Error('no audio device'); } }]) {
        window.AudioContext = AudioContext;
        browser.dispatch('mousedown', { button: 1 });
        browser.dispatch('keydown', { key: 'x' });
        playGame();
    }

    // A browser that still refuses: the sounds are dropped, not kept for later
    window.AudioContext = class extends FakeAudioContext {
        resume() { return Promise.reject(new Error('not allowed')); }
    };
    browser.dispatch('keydown', { key: 'x' });
    playGame();
    assert.deepEqual(FakeAudioContext.created[0].started, []);

    // With sound, the same game plays
    FakeAudioContext.created[0].resume = FakeAudioContext.prototype.resume;
    browser.dispatch('mousedown', { button: 1 });
    playGame();
    assert.equal(FakeAudioContext.created.length, 1);
    assert.equal(FakeAudioContext.created[0].started.length, SOUNDS.swing.length + SOUNDS.kill.length);
});

const unlockedPlayer = () => {
    const player = new SoundPlayer();
    player.unlock();
    return { player, started: player.audioCtx.started };
};

test('every sound can be played, and is quieter from another player', (t) => {
    const clock = fakeClock(t);
    const { player, started } = unlockedPlayer();
    const { currentTime } = player.audioCtx;
    for (const [name, layers] of Object.entries(SOUNDS)) {
        started.length = 0;
        player.play(name, true);
        clock.now += 1000;
        player.play(name, false);
        clock.now += 1000;

        assert.equal(started.length, 2 * layers.length, name);
        const [own, others] = [started.slice(0, layers.length), started.slice(layers.length)];
        others.forEach(({ peak }, i) => assert.ok(peak > 0 && peak < own[i].peak, name));
        layers.forEach(({ at = 0, sec }, i) => {
            assert.equal(own[i].start, currentTime + at, name);
            assert.equal(own[i].stop, currentTime + at + sec, name);
        });
    }
});

test('the same sound does not start twice within 50 ms', (t) => {
    const clock = fakeClock(t);
    const { player, started } = unlockedPlayer();
    const startsAfter = (name, ms) => {
        clock.now += ms;
        const before = started.length;
        player.play(name, true);
        return started.length > before;
    };

    assert.equal(startsAfter('hit', 0), true);
    assert.equal(startsAfter('hit', 49), false);
    assert.equal(startsAfter('shot', 0), true, 'another sound may');
    assert.equal(startsAfter('hit', 1), true);
});

test('M and the button mute, and the choice is kept', (t) => {
    const clock = fakeClock(t);
    const muted = [];
    game.cleanupGame();
    game.gameStateManager.sounds = new SoundPlayer();
    game.initGame(new FakeCanvas(), 'room', 'p1', 'token', 800, 800, { onMutedChange: (isMuted) => muted.push(isMuted) });
    const playedAfter = (act) => {
        act();
        clock.now += 1000;
        const { audioCtx } = game.gameStateManager.sounds;
        const before = audioCtx.started.length;
        game.gameStateManager.sounds.play('shot', true);
        return audioCtx.started.length > before;
    };

    assert.equal(playedAfter(() => browser.dispatch('keydown', { key: 'm' })), false);
    assert.equal(new SoundPlayer().muted, true, 'after a reload');
    assert.equal(playedAfter(() => game.toggleMuted()), true);
    assert.equal(new SoundPlayer().muted, false, 'after a reload');
    assert.deepEqual(muted, [true, false]);

    // Not a shortcut, a held key, or typing in the lobby
    for (const event of [{ metaKey: true }, { ctrlKey: true }, { altKey: true }, { repeat: true }, { target: { closest: () => ({}) } }]) {
        browser.dispatch('keydown', { key: 'm', ...event });
    }
    assert.equal(game.isMuted(), false);
});

test('a mute that cannot be stored holds until the page closes', () => {
    Object.defineProperty(window, 'localStorage', { configurable: true, get: () => { throw new Error('denied'); } });
    const player = new SoundPlayer();
    assert.equal(player.muted, false);
    player.setMuted(true);
    assert.equal(player.muted, true);
    delete window.localStorage;
});
