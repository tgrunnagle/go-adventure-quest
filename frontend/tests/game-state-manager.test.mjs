import assert from 'node:assert/strict';
import { test } from 'node:test';

import { GameStateManager } from '../public/GameStateManager.js';
import { GameObject } from '../public/game_objects/GameObject.js';
import { ROOM_THEMES } from '../public/RoomThemes.js';
import { FakeCanvas } from './fake-browser.mjs';

const player = (id, state) => ({ id, objectType: 'player', x: 100, y: 100, dx: 0, dy: 0, dead: false, dir: 0, ...state });
const arrow = (id, state) => ({ id, objectType: 'arrow', x: 50, y: 50, dx: 0, dy: 0, dir: 0, ...state });

const managerWith = (...states) => {
    const manager = new GameStateManager();
    manager.handleGameStateUpdate({
        fullUpdate: true,
        objectStates: Object.fromEntries(states.map(state => [state.id, state])),
    });
    return manager;
};

const heldIds = (manager) => Object.keys(manager.gameObjects).sort();

test('a full update removes the objects missing from it', () => {
    const manager = managerWith(player('p1'), player('p2'), arrow('a1'));
    const kept = manager.gameObjects.p1;

    manager.handleGameStateUpdate({
        fullUpdate: true,
        objectStates: { p1: player('p1', { x: 150 }), a2: arrow('a2') },
    });

    assert.deepEqual(heldIds(manager), ['a2', 'p1']);
    assert.equal(manager.gameObjects.p1, kept, 'an object in both is updated, not replaced');
    assert.equal(kept.serverState.x, 150);
});

test('an empty spectator list clears the names shown', () => {
    const manager = new GameStateManager();
    const texts = () => {
        const { ctx } = new FakeCanvas();
        manager.drawSpectators(ctx);
        return ctx.drawn.map(({ args }) => args[0]);
    };
    manager.handleSpectatorsUpdate({ spectators: ['Ann', 'Bob'] });
    assert.deepEqual(texts(), ['Spectators:', 'Ann', 'Bob']);

    manager.handleSpectatorsUpdate({ spectators: [] });
    assert.deepEqual(texts(), []);
});

test('a spectator list older than the one shown changes nothing', () => {
    const manager = new GameStateManager();
    const namesAfter = (payload) => {
        manager.handleSpectatorsUpdate(payload);
        return manager.spectators;
    };
    assert.deepEqual(namesAfter({ spectators: ['Ann'], seq: 2 }), ['Ann']);
    assert.deepEqual(namesAfter({ spectators: ['Bob'], seq: 1 }), ['Ann']);
    assert.deepEqual(namesAfter({ spectators: [], seq: 3 }), []);
    assert.deepEqual(namesAfter({ spectators: ['Ann'], seq: 2 }), []);

    // The order is not that of the updates, and a new connection starts it over
    manager.handleGameStateUpdate({ seq: 50, fullUpdate: true, objectStates: {} });
    assert.deepEqual(namesAfter({ spectators: ['Ann'], seq: 4 }), ['Ann']);
    manager.startUpdateOrder();
    assert.deepEqual(namesAfter({ spectators: ['Bob'], seq: 1 }), ['Bob']);
});

test('a full update with no objects removes them all', () => {
    const manager = managerWith(player('p1'), arrow('a1'));
    manager.handleGameStateUpdate({ fullUpdate: true });
    assert.deepEqual(heldIds(manager), []);
});

test('a partial update keeps the objects missing from it', () => {
    const manager = managerWith(player('p1'), player('p2'), arrow('a1'));

    manager.handleGameStateUpdate({
        fullUpdate: false,
        objectStates: { p1: player('p1', { x: 150 }), a2: arrow('a2') },
    });
    assert.deepEqual(heldIds(manager), ['a1', 'a2', 'p1', 'p2']);
    assert.equal(manager.gameObjects.p1.serverState.x, 150);
    assert.equal(manager.gameObjects.p2.serverState.x, 100);

    manager.handleGameStateUpdate({ fullUpdate: false });
    assert.deepEqual(heldIds(manager), ['a1', 'a2', 'p1', 'p2'], 'no objects in the update');
});

test('a known object is animated on its events, and removed when destroyed', () => {
    const manager = managerWith(player('p1'), arrow('a1'), arrow('a2'));
    // No object has an animation of its own when it is created
    manager.gameObjects.a2.onCreateAnimation = () => () => true;
    const { animations } = manager.animationManager;
    const animationsAfter = (type, data) => {
        manager.handleGameStateUpdate({ objectStates: {}, events: [{ type, data }] });
        return animations.size;
    };

    assert.equal(animationsAfter('object_created', { objectID: 'a2' }), 1);
    assert.equal(animationsAfter('player_died', { objectID: 'p1' }), 3, 'a kill adds the blink and the particles');
    assert.deepEqual(heldIds(manager), ['a1', 'a2', 'p1']);
    assert.equal(animationsAfter('object_destroyed', { objectID: 'a1', x: 50, y: 50 }), 4);
    assert.deepEqual(heldIds(manager), ['a2', 'p1']);
});

for (const type of ['object_created', 'object_destroyed', 'player_died']) {
    test(`${type} event for an unknown object is ignored, and later events still apply`, () => {
        const manager = managerWith(player('p1'), arrow('a1'));

        manager.handleGameStateUpdate({
            objectStates: {},
            events: [
                { type, data: { objectID: 'unknown', x: 10, y: 10 } },
                { type: 'object_destroyed', data: { objectID: 'a1', x: 50, y: 50 } },
            ],
            trainingInfo: { episode: 2 },
        });

        assert.deepEqual(heldIds(manager), ['p1']);
        assert.equal(manager.animationManager.animations.size, 1, 'only the known object is animated');
        assert.deepEqual(manager.trainingInfo, { episode: 2 }, 'the rest of the update applies');
    });
}

test('a full update animates an arrow it reports as destroyed, and then removes it', () => {
    const manager = managerWith(player('p1'), arrow('a1'), arrow('a2'));
    manager.handleGameStateUpdate({
        seq: 2, fullUpdate: true, objectStates: { p1: player('p1') },
        events: [{ type: 'object_destroyed', data: { objectID: 'a1', x: 50, y: 50 } }],
    });
    assert.equal(manager.animationManager.animations.size, 1);
    assert.deepEqual(heldIds(manager), ['p1']);
});

// Updates in the order they arrive. States tell them apart by x
const apply = (manager, ...updates) => updates.forEach(([seq, objectStates, rest]) =>
    manager.handleGameStateUpdate({ seq, objectStates, events: [], ...rest }));
const full = { fullUpdate: true };

test('an older update does not bring back an arrow', () => {
    const manager = managerWith();
    apply(manager,
        [1, { p1: player('p1', { x: 100 }), a1: arrow('a1') }, full],
        [3, { p1: player('p1', { x: 300 }) }, full],
        [2, { p1: player('p1', { x: 200 }), a1: arrow('a1', { x: 60 }) }],
    );
    assert.deepEqual(heldIds(manager), ['p1']);
    assert.equal(manager.gameObjects.p1.serverState.x, 300, 'nor move a player back');
});

test('an older update does not bring back an arrow a partial one removed', () => {
    const manager = managerWith();
    const destroyed = { events: [{ type: 'object_destroyed', data: { objectID: 'a1', x: 50, y: 50 } }] };
    apply(manager,
        [1, { p1: player('p1'), a1: arrow('a1') }, full],
        [4, { a1: null }, destroyed],
        [2, { a1: arrow('a1') }],
        [3, { p1: player('p1'), a1: arrow('a1') }, full],
    );
    assert.deepEqual(heldIds(manager), ['p1']);

    apply(manager, [5, { p1: player('p1') }, full]);
    assert.equal(manager.objectSeqs.size, 0, 'a full update is the last word on every object');
    apply(manager, [2, { a1: arrow('a1') }]);
    assert.deepEqual(heldIds(manager), ['p1']);
});

test('an older update still applies to other objects', () => {
    const manager = managerWith();
    apply(manager,
        [1, { p1: player('p1', { x: 100 }), p2: player('p2', { x: 100 }) }, full],
        [3, { p1: player('p1', { x: 300 }) }],
        [2, { p1: player('p1', { x: 200 }), p2: player('p2', { x: 200 }), a1: arrow('a1') }],
    );
    assert.deepEqual(heldIds(manager), ['a1', 'p1', 'p2']);
    assert.equal(manager.gameObjects.p1.serverState.x, 300);
    assert.equal(manager.gameObjects.p2.serverState.x, 200);
});

for (const [name, objectStates] of [['with objects', { p1: player('p1', { x: 200 }) }], ['with none', undefined]]) {
    test(`an older full update ${name} keeps what newer updates added`, () => {
        const manager = managerWith();
        apply(manager,
            [1, { p1: player('p1'), a1: arrow('a1') }, full],
            [3, { p1: player('p1', { x: 300 }), a2: arrow('a2') }],
            [2, objectStates, full],
        );
        assert.deepEqual(heldIds(manager), ['a2', 'p1']);
        assert.equal(manager.gameObjects.p1.serverState.x, 300);
    });
}

for (const [name, updates] of [
    ['one that a newer full update left out', [
        [5, { p1: player('p1') }, full],
        [3, { p1: player('p1'), a1: arrow('a1') }, full],
        [4, { a1: arrow('a1') }],
    ]],
    ['one that a newer partial update removed', [
        [1, { p1: player('p1'), a1: arrow('a1') }, full],
        [4, { a1: null }, { events: [{ type: 'object_destroyed', data: { objectID: 'a1', x: 50, y: 50 } }] }],
        [2, { p1: player('p1'), a1: arrow('a1') }, full],
        [3, { a1: arrow('a1') }],
    ]],
]) {
    test(`a late full update does not let a later one bring back an arrow: ${name}`, () => {
        const manager = managerWith();
        apply(manager, ...updates);
        assert.deepEqual(heldIds(manager), ['p1']);
    });
}

test('an older update still plays its events, and does not set the training info back', () => {
    const manager = managerWith();
    apply(manager,
        [1, { p1: player('p1') }, full],
        [3, { p1: player('p1') }, { trainingInfo: { episode: 2 } }],
        [2, { p1: player('p1', { dead: true }) }, {
            events: [{ type: 'player_died', data: { objectID: 'p1', x: 100, y: 100 } }],
            trainingInfo: { episode: 1 },
        }],
    );
    assert.equal(manager.animationManager.animations.size, 2, 'the blink and the particles');
    assert.equal(manager.gameObjects.p1.serverState.dead, false);
    assert.deepEqual(manager.trainingInfo, { episode: 2 });
});

test('an update without seq applies after any other', () => {
    const manager = managerWith();
    apply(manager,
        [5, { p1: player('p1', { x: 100 }) }, full],
        [undefined, { p1: player('p1', { x: 200 }), a1: arrow('a1') }, { trainingInfo: { episode: 2 } }],
    );
    assert.deepEqual(heldIds(manager), ['a1', 'p1']);
    assert.equal(manager.gameObjects.p1.serverState.x, 200);
    assert.deepEqual(manager.trainingInfo, { episode: 2 });
});

for (const start of ['startUpdateOrder', 'reset']) {
    test(`${start}() makes the updates of another room apply from its first`, () => {
        const manager = managerWith();
        apply(manager, [100, { p1: player('p1'), a1: arrow('a1') }, full]);
        manager[start]();
        apply(manager, [1, { p2: player('p2') }, full], [2, { p2: player('p2', { x: 200 }) }]);
        assert.deepEqual(heldIds(manager), ['p2']);
        assert.equal(manager.gameObjects.p2.serverState.x, 200);
    });
}

const block = (id, state) => ({ id, objectType: 'block', pts: [{ X: 0, Y: 0 }, { X: 20, Y: 0 }, { X: 20, Y: 20 }, { X: 0, Y: 20 }], ...state });

// A second theme, to tell which of two is set
ROOM_THEMES.other = { backdropColor: '#ffffff' };

test('a full update sets the theme, and one that is not full leaves it', () => {
    const manager = new GameStateManager();
    manager.handleGameStateUpdate({ seq: 1, fullUpdate: true, mapTheme: 'meadow', objectStates: { b1: block('b1') } });
    assert.equal(manager.blockLayer.theme, 'meadow');

    manager.handleGameStateUpdate({ seq: 2, fullUpdate: true, mapTheme: 'other', objectStates: { b2: block('b2') } });
    assert.equal(manager.blockLayer.theme, 'other');

    manager.handleGameStateUpdate({ seq: 3, fullUpdate: false, objectStates: {} });
    assert.equal(manager.blockLayer.theme, 'other');
});

test('an old full update keeps the theme', () => {
    const manager = new GameStateManager();
    // The newer of two full updates arrives first
    manager.handleGameStateUpdate({ seq: 5, fullUpdate: true, mapTheme: 'other', objectStates: { b2: block('b2') } });
    manager.handleGameStateUpdate({ seq: 4, fullUpdate: true, mapTheme: 'meadow', objectStates: { b1: block('b1') } });

    assert.equal(manager.blockLayer.theme, 'other');
    assert.deepEqual(heldIds(manager), ['b2'], 'nor do the blocks of the older one come back');
});

test('the settings of the newest full update count, and an older one or another update changes nothing', () => {
    const manager = new GameStateManager();
    const update = (seq, fullUpdate, settings) => manager.handleGameStateUpdate({
        seq, fullUpdate, settings, objectStates: { p1: player('p1') },
    });
    const settings = { roomName: 'Dawn' };
    update(2, true, settings);
    assert.deepEqual(manager.settings, settings);
    update(1, true, undefined);
    assert.deepEqual(manager.settings, settings, 'an older full update');
    update(3, false, undefined);
    assert.deepEqual(manager.settings, settings, 'an update that is not full');
    update(4, true, undefined);
    assert.equal(manager.settings, null, 'a newer full update without settings');
    update(5, true, settings);
    manager.reset();
    assert.equal(manager.settings, null, 'the next room may have other settings');
});

test('objects of another game are held and drawn by the classes registered for them', (t) => {
    const errors = t.mock.method(console, 'error', () => {});
    class Slime extends GameObject {
        render(ctx) { ctx.fillText(`slime at ${this.serverState.x}`, 0, 0); }
        describe() { return { name: 'Slime', color: 'green' }; }
        takeTimedSounds() { return ['kill']; }
    }
    class Wall extends GameObject {
        get isBlock() { return true; }
    }
    const manager = new GameStateManager(new Map([['slime', Slime], ['wall', Wall]]));
    const played = t.mock.method(manager, 'playSound', () => {});
    const layered = t.mock.method(manager.blockLayer, 'render', () => {});
    const update = (x) => manager.handleGameStateUpdate({
        objectStates: { s1: { objectType: 'slime', x }, w1: { objectType: 'wall' }, p1: player('p1') },
    });
    update(3);
    const slime = manager.gameObjects.s1;
    update(4);

    // The archery's player is not registered
    assert.deepEqual(heldIds(manager), ['s1', 'w1']);
    assert.match(errors.mock.calls[0].arguments[0], /Unknown object type: player/);
    assert.equal(manager.gameObjects.s1, slime, 'an update changes the object, it makes no new one');

    const { ctx } = new FakeCanvas();
    manager.drawWorld(ctx, 0);
    assert.ok(ctx.drawn.some(({ args }) => args[0] === 'slime at 4'));
    assert.deepEqual(layered.mock.calls[0].arguments[1], [manager.gameObjects.w1]);
    assert.deepEqual(manager.describePlayer('s1'), { name: 'Slime', color: 'green' });
    assert.equal(manager.describePlayer('w1'), null);
    manager.playTimedSounds(0);
    assert.deepEqual(played.mock.calls.map(({ arguments: [sound] }) => sound), ['kill']);
});
