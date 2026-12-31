import assert from 'node:assert/strict';
import { test } from 'node:test';

import { heroState } from './fake-browser.mjs';
import { PLAYER_ID, keyMessage, loadGameWithInput, playerUpdate } from './fake-game.mjs';

// A connection whose events the test decides. A connection of the browser does not
// deliver its close event before close() returns, and neither does this one.
class FakeSocket {
    static OPEN = 1;
    static opened = [];
    readyState = 0;
    sent = [];
    closeCode = null;

    constructor(url) {
        this.url = url;
        FakeSocket.opened.push(this);
    }

    send(message) { this.sent.push(JSON.parse(message)); }
    close(code) {
        this.closeCode = code;
        this.readyState = 2;
    }

    open() {
        this.readyState = 1;
        this.onopen({});
    }
    receive(type, payload) { this.onmessage({ data: JSON.stringify({ type, payload }) }); }
    end(code) {
        this.readyState = 3;
        this.onclose({ code, reason: '' });
    }
}

const ROOM_ID = 'room&1';
const rejoinMessage = (roomId, playerId = PLAYER_ID) => ({ type: 'RejoinGame', payload: { roomId, playerId, playerToken: 'token' } });
const rejoined = { success: true, playerId: PLAYER_ID, roomName: 'Room' };

// The game in a room, with the connections it opens and what it reports to the page
const loadGameInRoom = async (t) => {
    const { game, canvas, press, release } = await loadGameWithInput(t);
    game.cleanupGame();
    t.mock.method(console, 'error', () => {});
    globalThis.WebSocket = FakeSocket;
    FakeSocket.opened = [];

    const shown = { connected: null, error: null, roomName: null };
    const infos = [];
    const errors = [];
    const enter = (roomId, playerId = PLAYER_ID) => game.initGame(canvas, roomId, playerId, 'token', 800, 600, {
        onConnectionChange: (isConnected) => { shown.connected = isConnected; },
        onGameInfoChange: (info) => {
            shown.roomName = info.roomName;
            infos.push(info);
        },
        onError: (message) => {
            shown.error = message;
            errors.push(message);
        },
    });
    enter(ROOM_ID);
    return { game, enter, press, release, shown, errors, infos, sockets: FakeSocket.opened };
};

test('a game opens one connection, which names its room, also when it is initialized twice', async (t) => {
    const { enter, shown, sockets } = await loadGameInRoom(t);
    enter(ROOM_ID);
    assert.equal(sockets.length, 1);
    assert.equal(new URL(sockets[0].url).search, '?roomId=room%261');
    assert.equal(shown.connected, false);

    sockets[0].open();
    assert.equal(shown.connected, true);
    shown.connected = null;
    enter(ROOM_ID);
    assert.equal(shown.connected, true, 'a page that comes back learns that the game is connected');
    assert.equal(sockets.length, 1);
    assert.deepEqual(sockets[0].sent, [rejoinMessage(ROOM_ID)]);
});

const exitMessage = { type: 'ExitGame', payload: {} };

// Whether a promise has settled by now
const isSettled = async (promise) => {
    let settled = false;
    promise.then(() => { settled = true; });
    await new Promise(resolve => setImmediate(resolve));
    return settled;
};

test('exiting a game says so, and closes its connection normally once the server has answered', async (t) => {
    const { game, sockets: [socket] } = await loadGameInRoom(t);
    socket.open();
    const left = game.exitGame();
    assert.deepEqual(socket.sent.at(-1), exitMessage);
    socket.receive('GameState', playerUpdate());
    assert.equal(await isSettled(left), false);
    assert.equal(socket.closeCode, null);
    assert.deepEqual(game.gameStateManager.gameObjects, {}, 'the game is over at once');

    socket.receive('ExitGameResponse', { success: true });
    assert.equal(socket.closeCode, 1000);
    await left;
});

test('an exit waits 2 s for the answer, and no longer than the connection or the player is there', async (t) => {
    const { game, enter, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    for (const [what, end] of [
        ['no answer', () => {
            t.mock.timers.tick(1999);
            assert.equal(sockets.at(-1).closeCode, null);
            t.mock.timers.tick(1);
        }],
        ['a lost connection', () => sockets.at(-1).end(1006)],
        ['a player that is not there', () => sockets.at(-1).receive('ErrorMessage', { message: 'Player not found' })],
    ]) {
        if (!game.socket) enter(ROOM_ID);
        sockets.at(-1).open();
        const left = game.exitGame();
        end();
        assert.equal(await isSettled(left), true, what);
        assert.equal(sockets.at(-1).closeCode, 1000);
    }
    assert.equal(await isSettled(game.exitGame()), true, 'without a game');
});

test('a game that is exited while it connects, and a player whose game never opened, rejoin to exit', async (t) => {
    const { game, sockets } = await loadGameInRoom(t);
    const left = game.exitGame();
    assert.equal(sockets[0].closeCode, null);
    sockets[0].open();
    assert.deepEqual(sockets[0].sent, [rejoinMessage(ROOM_ID), exitMessage]);
    sockets[0].receive('RejoinGameResponse', rejoined);
    assert.equal(await isSettled(left), false);
    sockets[0].receive('ExitGameResponse', { success: true });
    await left;

    const leftToo = game.leavePlayer({ roomId: 'room-2', playerId: 'player-2', playerToken: 'token' });
    sockets[1].open();
    assert.deepEqual(sockets[1].sent, [rejoinMessage('room-2', 'player-2'), exitMessage]);
    sockets[1].receive('RejoinGameResponse', { success: false, error: 'Room not found' });
    assert.equal(sockets[1].closeCode, 1000);
    await leftToo;
});

test('a page that asks for it is told that its room or player is gone, and of other refusals as an error', async (t) => {
    const { game, shown, sockets, enter } = await loadGameInRoom(t);
    const gone = [];
    for (const [error, isGone] of [['Room not found', true], ['Player not found in room', true], ['Invalid player token', false]]) {
        game.options.onGone = (reason) => gone.push(reason);
        shown.error = null;
        sockets.at(-1).open();
        sockets.at(-1).receive('RejoinGameResponse', { success: false, error });
        assert.deepEqual([gone.splice(0), shown.error], isGone ? [[error], null] : [[], error]);
        assert.equal(sockets.at(-1).closeCode, 1000);
        enter(ROOM_ID);
    }
});

test('a game as another player in another room exits the open one, whose late events change nothing', async (t) => {
    const cancelled = [];
    const { game, enter, shown, sockets } = await loadGameInRoom(t);
    globalThis.cancelAnimationFrame = (id) => cancelled.push(id);
    game.animationFrame = 7;
    const [first] = sockets;
    first.open();
    first.receive('RejoinGameResponse', rejoined);

    enter('room-2', 'player-2');
    assert.deepEqual(cancelled, [7], 'one render loop is left');
    assert.deepEqual(first.sent.at(-1), exitMessage);
    const [, second] = sockets;
    second.open();
    assert.deepEqual(second.sent, [rejoinMessage('room-2', 'player-2')]);

    Object.assign(shown, { connected: true, error: null, roomName: null });
    first.receive('RejoinGameResponse', rejoined);
    first.receive('GameState', playerUpdate());
    first.receive('ErrorMessage', { message: 'late' });
    assert.equal(first.closeCode, 1000);
    assert.deepEqual([first.onmessage, first.onerror, first.onclose], [null, null, null], 'nobody hears what comes later');
    assert.deepEqual(shown, { connected: true, error: null, roomName: null });
    assert.deepEqual(game.gameStateManager.gameObjects, {});
    assert.equal(game.socket, second);
    assert.equal(game.reconnectTimeout, null);
});

test('a server error message is shown on the page', async (t) => {
    const { errors, sockets: [socket] } = await loadGameInRoom(t);
    socket.open();
    socket.receive('RejoinGameResponse', rejoined);
    errors.length = 0;

    socket.receive('ErrorMessage', { message: 'Room not found' });
    assert.deepEqual(errors, ['Room not found']);
});

test('repeated server errors show one error', async (t) => {
    const { errors, shown, sockets: [socket] } = await loadGameInRoom(t);
    socket.open();
    socket.receive('RejoinGameResponse', rejoined);
    errors.length = 0;

    for (let i = 0; i < 3; i++) {
        socket.receive('ErrorMessage', { message: 'Room not found' });
        assert.equal(shown.error, 'Room not found');
    }
    assert.deepEqual(errors, Array(3).fill('Room not found'), 'the same text each time');
});

test('a game as another player in the same room exits the open one', async (t) => {
    const { enter, sockets } = await loadGameInRoom(t);
    const [first] = sockets;
    first.open();

    enter(ROOM_ID, 'player-2');
    assert.deepEqual(first.sent.at(-1), exitMessage);
    first.receive('ExitGameResponse', { success: true });
    assert.equal(first.closeCode, 1000);
    assert.equal(sockets.length, 2);
    sockets[1].open();
    assert.deepEqual(sockets[1].sent, [rejoinMessage(ROOM_ID, 'player-2')]);
});

test('a dropped connection is tried again every 2 s, one attempt at a time, until the player exits', async (t) => {
    const { game, shown, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    sockets[0].open();
    const dropNewest = () => {
        sockets.at(-1).onerror({});
        sockets.at(-1).end(1006);
    };
    dropNewest();
    assert.deepEqual([shown.connected, shown.error], [false, 'Connection error']);

    for (const attempts of [1, 2, 3]) {
        t.mock.timers.tick(1999);
        assert.equal(sockets.length, attempts);
        t.mock.timers.tick(1);
        assert.equal(sockets.length, attempts + 1);
        t.mock.timers.tick(10_000);
        assert.equal(sockets.length, attempts + 1, 'none while one is under way');
        assert.equal(sockets.at(-1).url, sockets[0].url);
        dropNewest();
    }

    game.exitGame();
    t.mock.timers.tick(10_000);
    assert.equal(sockets.length, 4);
});

for (const code of [1000, 1001]) {
    test(`a close with code ${code} is not tried again`, async (t) => {
        const { shown, sockets } = await loadGameInRoom(t);
        t.mock.timers.enable({ apis: ['setTimeout'] });
        sockets[0].open();
        sockets[0].end(code);
        t.mock.timers.tick(10_000);
        assert.equal(shown.connected, false);
        assert.equal(sockets.length, 1);
    });
}

test('after a drop the client rejoins, clears the error and walks on with the held keys', async (t) => {
    const { press, release, shown, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const [first] = sockets;
    first.open();
    first.receive('RejoinGameResponse', rejoined);
    assert.equal(shown.error, null);
    ['d', 'w', 'a'].forEach(key => press(key));

    first.onerror({});
    first.end(1006);
    release('a');
    t.mock.timers.tick(2000);
    const [, second] = sockets;
    second.open();
    assert.equal(shown.connected, true);
    assert.deepEqual(second.sent, [rejoinMessage(ROOM_ID)], 'keys wait for the rejoin');

    second.receive('RejoinGameResponse', rejoined);
    assert.equal(shown.error, null);
    assert.deepEqual(second.sent.slice(1), [keyMessage('D', true), keyMessage('W', true)], 'not A, let go since');
});

// AC1.6 of #70. The hero stays in the room meanwhile, and on the page too
test('a level that the hero got while the connection was down makes no sound, and the next one does', async (t) => {
    const { game, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const played = t.mock.method(game.gameStateManager.sounds, 'play', () => {});
    const update = (socket, seq, fullUpdate, lvl) => socket.receive('GameState', {
        seq, fullUpdate, objectStates: { [PLAYER_ID]: { ...heroState(PLAYER_ID), lvl } },
    });
    const [first] = sockets;
    first.open();
    first.receive('RejoinGameResponse', rejoined);
    update(first, 5, true, 1);
    const hero = game.gameStateManager.gameObjects[PLAYER_ID];

    first.end(1006);
    t.mock.timers.tick(2000);
    const [, second] = sockets;
    second.open();
    second.receive('RejoinGameResponse', rejoined);
    update(second, 1, true, 2);
    assert.equal(game.gameStateManager.gameObjects[PLAYER_ID], hero);
    assert.equal(hero.serverState.lvl, 2);
    assert.equal(played.mock.callCount(), 0);
    update(second, 2, false, 3);
    assert.deepEqual(played.mock.calls.map(({ arguments: args }) => args), [['level', true]]);
});

// AC1.6 of the guard
test('a guard that is still held goes up again after a drop, as a repeat, unless a blow has broken it', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const { game, sockets } = await loadGameInRoom(t);
    const enter = () => {
        const socket = sockets.at(-1);
        socket.open();
        socket.receive('RejoinGameResponse', rejoined);
        return socket;
    };
    const drop = () => {
        sockets.at(-1).end(1006);
        t.mock.timers.tick(2000);
    };
    const guardsOf = (socket) => socket.sent.filter(({ type }) => type === 'Action').map(({ payload }) => payload);
    const repeat = { type: 'guard', isDown: true, isRepeat: true };

    let socket = enter();
    socket.receive('GameState', playerUpdate());
    game.pressGuard('mouse');
    assert.deepEqual(guardsOf(socket), [{ type: 'guard', isDown: true }]);
    drop();
    socket = enter();
    assert.deepEqual(guardsOf(socket), [repeat]);
    drop();
    socket = enter();
    assert.deepEqual(guardsOf(socket), [repeat], 'after each drop');

    const broken = (objectID) => ({
        ...playerUpdate(), events: [{ type: 'actor_defended', data: { objectID, attackerID: 'bones', how: 'break', x: 1, y: 1 } }],
    });
    socket.receive('GameState', broken('somebody'));
    drop();
    socket = enter();
    assert.deepEqual(guardsOf(socket), [repeat], 'the guard of somebody else broke');
    socket.receive('GameState', broken(PLAYER_ID));
    drop();
    socket = enter();
    assert.deepEqual(guardsOf(socket), [], 'broken');
    game.releaseGuard('mouse');
    assert.deepEqual(guardsOf(socket), [{ type: 'guard', isDown: false }]);
    drop();
    assert.deepEqual(guardsOf(enter()), [], 'let go');

    game.pressGuard('mouse');
    sockets.at(-1).end(1006);
    game.releaseGuard('mouse');
    t.mock.timers.tick(2000);
    assert.deepEqual(guardsOf(enter()), [], 'let go while there is no connection');

    // Pressed while there is no connection, also if another device has held it since before
    for (const heldBefore of [[], ['pad']]) {
        heldBefore.forEach(device => game.pressGuard(device));
        sockets.at(-1).end(1006);
        game.pressGuard('mouse');
        t.mock.timers.tick(2000);
        assert.deepEqual(guardsOf(enter()), [{ type: 'guard', isDown: false }, repeat], `a new press, held before: ${heldBefore}`);
        drop();
        assert.deepEqual(guardsOf(enter()), [repeat], 'the server knows of it by now');
        ['mouse', ...heldBefore].forEach(device => game.releaseGuard(device));
    }
});

test('a refused rejoin shows its error and is not tried again', async (t) => {
    const { enter, shown, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const [first] = sockets;
    first.open();
    first.end(1006);
    t.mock.timers.tick(2000);
    const [, second] = sockets;
    second.open();
    second.receive('RejoinGameResponse', { success: false, error: 'Room not found' });
    assert.equal(second.closeCode, 1000);
    second.end(1006);
    t.mock.timers.tick(10_000);
    assert.equal(sockets.length, 2);
    // Still connected for the page, which would otherwise say that it is connecting
    assert.deepEqual([shown.connected, shown.error], [true, 'Room not found']);

    enter(ROOM_ID);
    assert.equal(sockets.length, 3, 'coming back to the page tries once more');
});

// What the server sends unasked when the hero has gone into another zone
const moved = { ...rejoined, roomId: 'moor', zone: 'moor', zoneName: 'The Moor', mapTheme: 'vale', mapSizeX: 2400, mapSizeY: 1800 };

test('a hero in another zone: the page drops the zone before, sends the held keys again, and knows the new room', async (t) => {
    const { game, press, infos, sockets: [socket] } = await loadGameInRoom(t);
    const { gameStateManager } = game;
    const held = () => Object.keys(gameStateManager.gameObjects).sort();
    socket.open();
    socket.receive('RejoinGameResponse', { ...rejoined, roomId: ROOM_ID, zoneName: 'The Vale', mapSizeX: 2000, mapSizeY: 1500 });
    const hero = playerUpdate().objectStates;
    socket.receive('GameState', { seq: 900, fullUpdate: true, settings: { roomName: 'Room' }, objectStates: { ...hero, 'passage-moor': { id: 'passage-moor', objectType: 'passage', x: 50, y: 370, name: 'The Moor' } } });
    assert.deepEqual(held(), ['passage-moor', PLAYER_ID]);
    game.toggleHero();
    const { inventory, heroSheet, settings } = game;
    press('D');
    socket.sent.length = 0;

    socket.receive('RejoinGameResponse', moved);
    assert.deepEqual(held(), [], 'nothing of the zone before is left');
    assert.deepEqual([gameStateManager.worldSizeX, gameStateManager.worldSizeY], [2400, 1800]);
    assert.deepEqual(socket.sent, [keyMessage('D', true)]);
    assert.deepEqual([infos.at(-1).roomId, infos.at(-1).zoneName], ['moor', 'The Moor']);

    // The updates of the new room count from its first. Until the full one the windows of the page stay as they are
    socket.receive('GameState', { seq: 2, fullUpdate: false, objectStates: {} });
    assert.deepEqual([game.inventory, game.heroSheet, game.openWindow, game.settings], [inventory, heroSheet, 'hero', settings]);
    socket.receive('GameState', { seq: 3, fullUpdate: true, settings: { roomName: 'New' }, objectStates: hero });
    assert.deepEqual(held(), [PLAYER_ID]);
    assert.deepEqual([game.openWindow, game.settings], ['hero', { roomName: 'New' }]);
});

test('the page of a hero that went into another zone finds its game by either room, and reconnects to the new one', async (t) => {
    const { enter, game, infos, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    sockets[0].open();
    sockets[0].receive('RejoinGameResponse', moved);
    for (const roomId of ['moor', ROOM_ID]) {
        infos.length = 0;
        enter(roomId);
        assert.equal(sockets.length, 1, 'the game stays open');
        assert.deepEqual([game.gameStateManager.worldSizeX, game.gameStateManager.worldSizeY], [2400, 1800], 'the map keeps its size');
        assert.deepEqual(infos.map(info => info.roomId), ['moor'], 'the page learns which room it is');
    }

    sockets[0].end(1006);
    t.mock.timers.tick(2000);
    assert.equal(new URL(sockets[1].url).search, '?roomId=moor');
    sockets[1].open();
    assert.deepEqual(sockets[1].sent, [rejoinMessage('moor')]);
});

// A login whose answers the test decides: each call takes the next one, a token or an error
const withLogin = (t, { fresh = [], renewed = [] }) => {
    const answer = (answers) => async () => {
        const next = answers.shift();
        if (next instanceof Error) throw next;
        return next;
    };
    window.gameLogin = {
        freshToken: answer(fresh),
        renew: answer(renewed),
        endLogin: async () => new Error('ended'),
    };
    t.after(() => { delete window.gameLogin; });
};
const settle = () => new Promise(resolve => setImmediate(resolve));
const loginMessage = (accessToken) => {
    const { type, payload } = rejoinMessage(ROOM_ID);
    return { type, payload: { ...payload, accessToken } };
};
const unavailable = Object.assign(new Error('unreachable'), { isTemporary: true });

test('with login a rejoin has an access token, which is renewed once when the server refuses it', async (t) => {
    const { game, shown, sockets: [socket] } = await loadGameInRoom(t);
    const ended = [];
    game.options.onLoginEnded = (reason) => ended.push(reason);
    withLogin(t, { fresh: ['old'], renewed: ['new'] });
    socket.open();
    await settle();
    assert.deepEqual(socket.sent, [loginMessage('old')]);

    const refused = { success: false, error: 'Sign in to play', reason: 'login_required' };
    socket.receive('RejoinGameResponse', refused);
    await settle();
    assert.deepEqual(socket.sent.slice(1), [loginMessage('new')]);
    assert.equal(socket.closeCode, null);

    socket.receive('RejoinGameResponse', refused);
    await settle();
    assert.equal(socket.sent.length, 2, 'it does not ask again and again');
    assert.equal(socket.closeCode, 1000);
    assert.deepEqual(ended, ['ended']);
    assert.equal(shown.error, null);
});

test('a login that cannot be checked or renewed yet is tried again on a new connection, ever later', async (t) => {
    const { shown, sockets } = await loadGameInRoom(t);
    t.mock.timers.enable({ apis: ['setTimeout'] });
    withLogin(t, { fresh: ['a', unavailable, 'b', 'c'] });
    const expectRetryAfter = (ms) => {
        const { length } = sockets;
        assert.equal(sockets.at(-1).closeCode, 1000);
        assert.equal(shown.connected, false);
        t.mock.timers.tick(ms - 1);
        assert.equal(sockets.length, length);
        t.mock.timers.tick(1);
        assert.equal(sockets.length, length + 1);
    };
    sockets.at(-1).open();
    await settle();
    sockets.at(-1).receive('RejoinGameResponse', { success: false, error: 'try later', reason: 'login_unavailable' });
    assert.equal(shown.error, 'try later');
    expectRetryAfter(2000);

    sockets.at(-1).open();
    await settle();
    assert.equal(shown.error, 'unreachable');
    expectRetryAfter(4000);

    sockets.at(-1).open();
    await settle();
    sockets.at(-1).receive('RejoinGameResponse', rejoined);
    assert.equal(shown.error, null);
    // The waits start over
    sockets.at(-1).end(1006);
    t.mock.timers.tick(2000);
    sockets.at(-1).open();
    await settle();
    sockets.at(-1).receive('RejoinGameResponse', { success: false, error: 'try later', reason: 'login_unavailable' });
    expectRetryAfter(2000);
});

test('without a login the game ends its connection and says so, and one that was left meanwhile sends nothing', async (t) => {
    const { game, enter, sockets } = await loadGameInRoom(t);
    const ended = [];
    game.options.onLoginEnded = (reason) => ended.push(reason);
    withLogin(t, { fresh: [new Error('Sign in to play'), 'late'] });
    sockets[0].open();
    await settle();
    assert.deepEqual(ended, ['Sign in to play']);
    assert.equal(sockets[0].closeCode, 1000);

    enter('room-2');
    sockets[1].open();
    game.exitGame();
    await settle();
    assert.deepEqual(sockets[1].sent, [exitMessage]);
});

test('with login a player whose game never opened leaves with an access token', async (t) => {
    const { game, sockets } = await loadGameInRoom(t);
    withLogin(t, { fresh: ['token-2', new Error('Sign in to play')] });
    const left = game.leavePlayer({ roomId: ROOM_ID, playerId: PLAYER_ID, playerToken: 'token' });
    sockets[1].open();
    await settle();
    assert.deepEqual(sockets[1].sent, [loginMessage('token-2'), exitMessage]);
    sockets[1].receive('ExitGameResponse', { success: true });
    await left;

    const leftToo = game.leavePlayer({ roomId: ROOM_ID, playerId: PLAYER_ID, playerToken: 'token' });
    sockets[2].open();
    await leftToo;
    assert.deepEqual(sockets[2].sent, []);
});
