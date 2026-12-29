import {
  clickCreateNewGame, createGame, expect, expectPlayerMoves, expectPlayers, heldObjects, heroOf, joinGame, openCreateForm,
  startGame, startTwoPlayerGame, test,
} from './game.js';
import { walkTo } from './quest.js';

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
  // The map list comes from the server, so the lobby has loaded and reached it
  await expect(page.getByLabel('Select Map').locator('option').first()).toBeAttached();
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
  await page.getByRole('button', { name: 'Exit Game' }).click();
  await expect(page).toHaveURL('/');
  await expect.poll(() => connections[0].closed).toBe(true);
  expect(connections[0].sent.at(-1)).toBe('ExitGame');

  await clickCreateNewGame(page);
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

  await clickCreateNewGame(alice);
  await startGame(alice, 'Alice again');
  await expectPlayers(alice, ['Alice again']);
  await expectPlayerMoves(alice, 'Alice again');
  await expectPlayers(bob, ['Bob']);
});

// A weapon on the ground of the camp where players start
const BOW = { x: 230, y: 270 };

test('AC2.2: a connection that is cut comes back to the same hero with its items, and a held key is not stuck', async ({ newPlayerPage }) => {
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

  await walkTo(alice, 'Alice', 'y', BOW.y);
  await walkTo(alice, 'Alice', 'x', BOW.x);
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
