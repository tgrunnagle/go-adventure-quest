import {
  clickCreateNewWorld, createGame, exitGame, expect, expectPlayerMoves, expectPlayers, heldObjects, heroOf, joinGame, menuOf, openCreateForm,
  startGame, startTwoPlayerGame, test,
} from './game.js';
import { BOW, walkToPlace } from './quest.js';

// Lists the connections the page opens from now on, each with its URL, the types of the
// messages sent on it and whether it is closed
const recordConnections = (page) => {
  const connections = [];
  page.on('websocket', (webSocket) => {
    const connection = { url: new URL(webSocket.url()), sent: [], closed: false };
    connections.push(connection);
    webSocket.on('framesent', ({ payload }) => connection.sent.push(JSON.parse(payload).type));
    webSocket.on('close', () => { connection.closed = true; });
  });
  return connections;
};

const roomIdOf = (page) => new URL(page.url()).searchParams.get('roomId');

test('the lobby opens no connection, and a game opens one that names its room', async ({ page }) => {
  const connections = recordConnections(page);
  await openCreateForm(page);
  // The page has loaded all of its code, and shows the lobby
  await page.waitForLoadState('networkidle');
  expect(connections).toHaveLength(0);

  await startGame(page, 'Alice');
  await expectPlayers(page, ['Alice']);
  expect(connections).toHaveLength(1);
  expect(connections[0].url.pathname).toBe('/ws');
  expect(connections[0].url.searchParams.get('roomId')).toBe(roomIdOf(page));
});

test('exiting a game closes its connection, and a second game can be played', async ({ page }) => {
  const connections = recordConnections(page);
  await createGame(page, 'Alice');
  await exitGame(page);
  await expect.poll(() => connections[0].closed).toBe(true);
  expect(connections[0].sent.at(-1)).toBe('ExitGame');

  await clickCreateNewWorld(page);
  await startGame(page, 'Alice again');
  await expectPlayers(page, ['Alice again']);
  await expectPlayerMoves(page, 'Alice again');
  expect(connections).toHaveLength(2);
  expect(connections[1].url.searchParams.get('roomId')).toBe(roomIdOf(page));
});

test("a new game after the browser's Back button can be played, and takes the player out of the old room", async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await alice.goBack();
  await expect(alice).toHaveURL('/');

  await clickCreateNewWorld(alice);
  await startGame(alice, 'Alice again');
  await expectPlayers(alice, ['Alice again']);
  await expectPlayerMoves(alice, 'Alice again');
  await expectPlayers(bob, ['Bob']);
});

test('AC1.6: a guard goes down with the connection, and up again after it if the button is still held', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connections = [];
  await alice.routeWebSocket(/\/ws\?/, (client) => {
    connections.push({ client, server: client.connectToServer() });
  });
  const room = await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(bob, ['Alice', 'Bob']);
  const act = async () => (await heroOf(bob, 'Alice')).act;
  const cut = async () => {
    const { client, server } = connections.at(-1);
    await Promise.all([client.close({ code: 4000 }), server.close()]);
  };

  await alice.locator('canvas').hover();
  await alice.mouse.down({ button: 'right' });
  await expect.poll(act).toBe('guard');
  await cut();
  await expect.poll(act, { intervals: [20] }).toBe('');
  await expect.poll(act, { timeout: 10_000 }).toBe('guard');
  expect(connections).toHaveLength(2);

  // Let go while there is no connection
  await cut();
  await expect.poll(act, { intervals: [20] }).toBe('');
  await alice.mouse.up({ button: 'right' });
  await expect.poll(() => connections.length, { timeout: 10_000 }).toBe(3);
  await expect(alice.getByText('Connecting to server...')).toBeHidden();
  // Long enough for a guard that should not come up
  await alice.waitForTimeout(500);
  expect(await act()).toBe('');
});

test('AC1.7: after a lost connection the numbers of the inputs begin anew, and the hero is drawn where the server has it', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connections = [];
  await alice.routeWebSocket(/\/ws\?/, (client) => {
    const connection = { client, server: client.connectToServer(), sent: [], received: [] };
    connection.client.onMessage((message) => {
      connection.sent.push(JSON.parse(message));
      connection.server.send(message);
    });
    connection.server.onMessage((message) => {
      connection.received.push(JSON.parse(message));
      connection.client.send(message);
    });
    connections.push(connection);
  });
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  await expectPlayerMoves(alice, 'Alice');
  const { id } = await heroOf(alice, 'Alice');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).ack).toBeGreaterThan(1);

  await alice.keyboard.down('s');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dy).toBeGreaterThan(0);
  const { client, server } = connections[0];
  await Promise.all([client.close({ code: 4000 }), server.close()]);
  await expect.poll(() => connections.length, { timeout: 10_000 }).toBe(2);
  const numbers = () => connections[1].sent.map(({ payload }) => payload.n).filter(n => n !== undefined);
  // The key is still held, so the page presses it again: for the server these are two
  await expect.poll(numbers).toEqual([1, 2]);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).ack).toBe(2);
  await alice.keyboard.up('s');
  await expect.poll(numbers).toEqual([1, 2, 3, 4]);

  const { received } = connections[1];
  const answer = received.findIndex(({ type }) => type === 'RejoinGameResponse');
  const first = received.slice(answer).find(({ type, payload }) => type === 'GameState' && payload.objectStates?.[id]).payload.objectStates[id];
  expect([first.ack, first.wait]).toEqual([0, 0]);

  await expect.poll(async () => (await heroOf(alice, 'Alice')).ack).toBe(4);
  await expect.poll(() => alice.evaluate((id) => {
    const hero = window.gameInstance.gameStateManager.gameObjects[id];
    const { predictedX, predictedY } = hero.interpPosition(performance.now());
    return Math.hypot(predictedX - hero.serverState.x, predictedY - hero.serverState.y);
  }, id)).toBeLessThan(0.5);
});

test('AC2.2: a connection that is cut comes back to the same hero with its items, and a held key is not stuck', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connections = [];
  await alice.routeWebSocket(/\/ws\?/, (client) => {
    connections.push({ client, server: client.connectToServer() });
  });
  const room = await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(bob, ['Alice', 'Bob']);
  const connecting = alice.getByText('Connecting to server...');
  await expect(connecting).toBeHidden();
  expect(connections).toHaveLength(1);

  await walkToPlace(alice, 'Alice', BOW);
  const { id } = await heroOf(alice, 'Alice');
  const ownerOfBow = async (page) => (await heldObjects(page, 'item')).find(({ kind }) => kind === 'bow').own;
  await alice.keyboard.press('e');
  await expect.poll(() => ownerOfBow(alice)).toBe(id);
  await alice.keyboard.press('q');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).wpn).toBe('bow');

  // The connection is cut while she walks, and she lets go of the key without one. The wall is far off
  const speedSeenByBob = async () => (await heroOf(bob, 'Alice')).dy;
  await alice.keyboard.down('w');
  await expect.poll(speedSeenByBob, { intervals: [20] }).toBeLessThan(0);
  const [{ client, server }] = connections;
  await Promise.all([client.close({ code: 4000 }), server.close()]);
  // AC3.4 of #87: also with the menu closed
  await expect(menuOf(alice)).toBeHidden();
  await expect(connecting).toBeVisible();
  await expect.poll(speedSeenByBob, { intervals: [20] }).toBe(0);
  const stopped = await heroOf(bob, 'Alice');
  expect(stopped.y).toBeGreaterThan(120);
  await alice.keyboard.up('w');

  await expect(connecting).toBeHidden({ timeout: 5_000 });
  await expect(alice.locator('.error-message')).toBeHidden();
  expect(connections).toHaveLength(2);
  await expectPlayers(alice, ['Alice', 'Bob']);
  // Long enough for a key that is still down to move her
  await alice.waitForTimeout(500);
  for (const page of [alice, bob]) {
    expect(await heroOf(page, 'Alice')).toMatchObject({ id, wpn: 'bow', dx: 0, dy: 0, x: stopped.x, y: stopped.y });
    expect(await ownerOfBow(page)).toBe(id);
  }
  await expectPlayerMoves(alice, 'Alice', bob);
});
