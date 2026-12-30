import {
  clickCreateNewWorld, closeRoomSettings, createGame, expect, expectInGame, expectPlayerMoves, expectPlayers, fillJoinForm,
  heldObjects, heroOf, joinAsSpectator, joinGame, openCreateForm, openRoomSettings, roomSettings, startGame, startTwoPlayerGame,
  submitJoinForm, test,
} from './game.js';
import { BOW, walkToPlace } from './quest.js';

const STORAGE_KEY = 'adventure-quest.worlds';
const LOST_AT_CLOSE = 4000;

const worldsList = (page) => page.getByRole('region', { name: 'Your Worlds' });
const entries = (page) => worldsList(page).getByRole('listitem');
const entryNames = (page) => entries(page).locator('strong');
const entry = (page, text) => entries(page).filter({ hasText: text });
const playButton = (page, world = 'Browser test') => worldsList(page).getByRole('button', { name: `Play ${world}`, exact: true });
const removeButton = (page, world) => worldsList(page).getByRole('button', { name: `Remove ${world}`, exact: true });
const lobbyButton = (page) => page.getByRole('button', { name: 'Back to the lobby' });

async function exitGame(page) {
  await page.getByRole('button', { name: 'Exit Game' }).click();
  await expect(page).toHaveURL('/');
}

async function playFromList(page, name, world) {
  await playButton(page, world).click();
  await expectInGame(page, name);
}

async function pickUpBow(page, name) {
  await walkToPlace(page, name, BOW);
  await page.keyboard.press('e');
  await expectBow(page, name);
}

// The hero of a player holds the bow
const expectBow = (page, name) => expect.poll(async () => {
  const [hero, bow] = [await heroOf(page, name), (await heldObjects(page, 'item')).find(({ kind }) => kind === 'bow')];
  return Boolean(hero) && bow?.own === hero.id;
}).toBe(true);

const storedWorlds = (page) => page.evaluate((key) => JSON.parse(window.localStorage.getItem(key)), STORAGE_KEY);

// Puts a text in the storage of the page, and opens the lobby with it
async function openLobbyWith(page, text) {
  await page.goto('/');
  await page.evaluate(([key, text]) => window.localStorage.setItem(key, text), [STORAGE_KEY, text]);
  await page.reload();
}

const storedWorld = (i) => ({
  code: `OLD${i}`, name: `World ${i}.`, password: 'PASSWORD', playerName: 'Alice', players: [], playedAt: 1000 + i,
});

// Lets the test cut the connections of a page, which has to open its game after this
async function controlConnection(page) {
  const connections = [];
  const control = {
    isOffline: false,
    count: () => connections.length,
    async cut() {
      const { client, server } = connections.at(-1);
      await Promise.all([client.close({ code: LOST_AT_CLOSE }), server.close()]);
    },
    // The server takes the player out of the world, and then the page loses its connection
    async losePlayer(watcher, namesLeft) {
      connections.at(-1).server.send(JSON.stringify({ type: 'ExitGame', payload: {} }));
      await expectPlayers(watcher, namesLeft);
      await control.cut();
    },
  };
  await page.routeWebSocket(/\/ws\?/, (client) => {
    if (control.isOffline) {
      client.close({ code: LOST_AT_CLOSE });
      return;
    }
    connections.push({ client, server: client.connectToServer() });
  });
  return control;
}

// Counts the joins that a page sends from now on
function countJoins(page) {
  let count = 0;
  page.on('request', (request) => {
    if (request.url().endsWith('/api/joinGame') && request.method() === 'POST') count += 1;
  });
  return () => count;
}

// Answers the next joins of the page with these, as { status, error, headers }, and then lets the server answer
async function stageJoins(page, answers) {
  await page.route('**/api/joinGame', (route) => {
    const answer = route.request().method() === 'POST' ? answers.shift() : undefined;
    if (!answer) return route.continue();
    return route.fulfill({
      status: answer.status,
      headers: { 'Access-Control-Allow-Origin': '*', ...answer.headers },
      json: { success: false, saved: false, isSpectator: false, error: answer.error },
    });
  });
}

test('AC1.1: a world that a player made is in its lobby, opens with the bow it picked up, and is in no other browser', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  await pickUpBow(alice, 'Alice');
  await exitGame(alice);
  await expect(entry(alice, 'Browser test')).toContainText('As Alice');
  await expect(worldsList(alice)).toContainText('Remove only takes a world off this list');

  await playFromList(alice, 'Alice');
  await expectBow(alice, 'Alice');
  await alice.keyboard.press('i');
  await expect(alice.getByRole('dialog', { name: 'Inventory' }).getByRole('listitem').locator('strong')).toHaveText(['Sword', 'Bow']);
  await exitGame(alice);
  await expect(entry(alice, 'Browser test')).toContainText('As Alice');
  const shown = await entries(alice).allInnerTexts();
  await alice.reload();
  await expect(entries(alice)).toHaveText(shown.map(text => text.replace(/\n+/g, '')));
  await expect(entries(alice)).toHaveCount(1);

  const other = await newPlayerPage();
  await openCreateForm(other);
  await expect(other.getByLabel('World Name')).toBeVisible();
  await expect(worldsList(other)).toHaveCount(0);
});

test('AC1.9 of #64: a world on the Arena that the page before kept is listed without its map, and opens', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', 'arena');
  await exitGame(alice);
  // The page before kept the map of a world too
  const [world] = await storedWorlds(alice);
  await openLobbyWith(alice, JSON.stringify([{ ...world, mapType: 'arena' }]));
  await expect(entry(alice, 'Browser test')).toContainText('As Alice');
  await expect(entry(alice, 'Browser test')).not.toContainText(/arena/i);

  await playFromList(alice, 'Alice');
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ kind }) => kind).sort()).toEqual(['archer', 'brute', 'skeleton']);
  await expectPlayers(alice, ['Alice']);
});

test('AC1.2: a friend opens the world from its own list while the player who made it is away', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await exitGame(bob);
  await exitGame(alice);
  await expect(entry(bob, 'Browser test')).toContainText('As Bob');
  await playFromList(bob, 'Bob');
  await expectPlayers(bob, ['Bob']);
  await expectPlayerMoves(bob, 'Bob');
});

test('AC1.3: a world that cannot be opened stays in the list with the reason of the server, until the player removes it', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  const second = await alice.context().newPage();
  await second.goto('/');
  await playButton(second).click();
  await expect(entry(second, 'Browser test')).toContainText('Alice is playing in this game');
  await expect(second).toHaveURL('/');
  await expectPlayerMoves(alice, 'Alice');

  await second.evaluate(([key, world]) => {
    const worlds = JSON.parse(window.localStorage.getItem(key));
    window.localStorage.setItem(key, JSON.stringify([...worlds, world]));
  }, [STORAGE_KEY, { ...storedWorld(1), code: 'NOSUCHWORLD', name: 'Forgotten' }]);
  await second.reload();
  await expect(entryNames(second)).toHaveText(['Browser test', 'Forgotten']);
  await playButton(second, 'Forgotten').click();
  await expect(entry(second, 'Forgotten')).toContainText('Room not found');
  await expect(entry(second, 'Browser test')).not.toContainText('Room not found');

  await stageJoins(second, [{ status: 409, error: 'Room is full' }]);
  await playButton(second).click();
  await expect(entry(second, 'Browser test')).toContainText('Room is full');
  await expect(entryNames(second)).toHaveText(['Browser test', 'Forgotten']);

  await removeButton(second, 'Forgotten').click();
  await expect(entryNames(second)).toHaveText(['Browser test']);
  await second.reload();
  await expect(entryNames(second)).toHaveText(['Browser test']);
});

test('AC1.4: a new name of a world is in the lists of all who are in it, and a join under another name changes the entry', async ({ newPlayerPage }) => {
  const { alice, bob, room } = await startTwoPlayerGame(newPlayerPage);
  await openRoomSettings(alice);
  await roomSettings(alice).getByLabel('World Name').fill('Dusk');
  await closeRoomSettings(alice, 'OK');
  for (const page of [alice, bob]) await expect(page.getByRole('heading', { name: 'World: Dusk' })).toBeVisible();

  // The game stays open behind the lobby after the Back button, and the page still hears of a new name
  await bob.goBack();
  await expect(entryNames(bob)).toHaveText(['Dusk']);
  await openRoomSettings(alice);
  await roomSettings(alice).getByLabel('World Name').fill('Dawn');
  await closeRoomSettings(alice, 'OK');
  await expect(entryNames(bob)).toHaveText(['Dawn']);
  await exitGame(alice);
  await expect(entryNames(alice)).toHaveText(['Dawn']);

  await fillJoinForm(bob, 'Robert', room);
  await submitJoinForm(bob);
  await expectInGame(bob, 'Robert');
  await exitGame(bob);
  await expect(entries(bob)).toHaveCount(1);
  await expect(entry(bob, 'Dawn')).toContainText('As Robert');
  await playFromList(bob, 'Robert', 'Dawn');
});

test('AC1.5: a 21st world drops the one that was played longest ago', async ({ page }) => {
  await openLobbyWith(page, JSON.stringify(Array.from({ length: 20 }, (_, i) => storedWorld(i + 1))));
  await expect(entries(page)).toHaveCount(20);
  await expect(entryNames(page).first()).toHaveText('World 20.');
  await expect(entryNames(page).last()).toHaveText('World 1.');

  await clickCreateNewWorld(page);
  await startGame(page, 'Alice');
  await exitGame(page);
  await expect(entries(page)).toHaveCount(20);
  await expect(entryNames(page).first()).toHaveText('Browser test');
  await expect(entryNames(page).last()).toHaveText('World 2.');
  expect(await storedWorlds(page)).toHaveLength(20);
});

for (const [what, text] of [
  ['no valid JSON', '[{"code": "ABC'],
  ['no list', '{"code": "ABC"}'],
  ['a list without a world', '[null, 7, {"code": "ABC"}]'],
]) {
  test(`AC1.5: a storage with ${what} gives an empty list and no error, and the next world is kept`, async ({ page }) => {
    const errors = [];
    page.on('pageerror', error => errors.push(error));
    await openLobbyWith(page, text);
    await clickCreateNewWorld(page);
    await expect(worldsList(page)).toHaveCount(0);
    await startGame(page, 'Alice');
    await exitGame(page);
    await expect(entryNames(page)).toHaveText(['Browser test']);
    expect(errors).toEqual([]);
  });
}

test('AC1.5: without a storage there is no list and no error, and both forms work', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error));
  await page.addInitScript(() => Object.defineProperty(window, 'localStorage', {
    get() { throw new DOMException('The storage is blocked', 'SecurityError'); },
  }));
  const room = await createGame(page, 'Alice');
  await exitGame(page);
  await expect(page.getByRole('button', { name: 'Create New World' })).toBeVisible();
  await expect(worldsList(page)).toHaveCount(0);
  await fillJoinForm(page, 'Alice', room);
  await submitJoinForm(page);
  await expectInGame(page, 'Alice');
  await expectPlayerMoves(page, 'Alice');
  expect(errors).toEqual([]);
});

for (const [how, leave] of [
  ['the Back button', async (page) => {
    await page.goBack();
    await expect(page).toHaveURL('/');
  }],
  ['Exit Game', exitGame],
]) {
  test(`AC1.7: after ${how} and at once Play the player is in the world again, 5 times`, async ({ newPlayerPage }) => {
    test.setTimeout(60_000);
    const alice = await newPlayerPage();
    await createGame(alice, 'Alice');
    for (let i = 0; i < 5; i++) {
      await leave(alice);
      await playFromList(alice, 'Alice');
      await expectPlayers(alice, ['Alice']);
    }
    await expectPlayerMoves(alice, 'Alice');
  });
}

test('AC1.7: a player who goes back before the game has connected, and the form that joins by code', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  await exitGame(alice);
  // Leaves as soon as the address changes, while the connection may still be on its way
  await playButton(alice).click();
  await alice.waitForURL(/\/game\?/);
  await alice.goBack();
  await playFromList(alice, 'Alice');

  // Not with fillJoinForm(), which would load the lobby anew and so end the connection
  await alice.goBack();
  await alice.getByRole('button', { name: 'Join Existing World' }).click();
  await alice.getByLabel('World Code').fill(room.code);
  await alice.getByLabel('World Password').fill(room.password);
  await alice.getByLabel('Your Name').fill('Alice');
  await submitJoinForm(alice);
  await expectInGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
});

test('AC2.1: a page whose player is gone from the world is back in it by itself, with its items', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(alice, ['Alice', 'Bob']);
  await pickUpBow(alice, 'Alice');
  const { id } = await heroOf(alice, 'Alice');
  const address = alice.url();

  await connection.losePlayer(bob, ['Bob']);
  for (const page of [bob, alice]) {
    await expectPlayers(page, ['Alice', 'Bob']);
    await expectBow(page, 'Alice');
    expect((await heroOf(page, 'Alice')).id).not.toBe(id);
  }
  await expect(alice.locator('.error-message, .connection-status')).toHaveCount(0);
  await expectPlayerMoves(alice, 'Alice', bob);

  // The new address has replaced the old one
  expect(alice.url()).not.toBe(address);
  await alice.goBack();
  await expect(alice).toHaveURL('/');
});

test('a page comes back with the role it had, also after a reload', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await alice.getByRole('button', { name: 'Spectate', exact: true }).click();
  await expect(alice.getByText('You are spectating')).toBeVisible();
  await expect(alice).toHaveURL(/isSpectator=true/);
  await expectPlayers(bob, ['Bob']);

  const address = alice.url();
  connection.isOffline = true;
  await connection.losePlayer(bob, ['Bob']);
  await alice.reload();
  connection.isOffline = false;
  await expect(alice).not.toHaveURL(address);
  await expectInGame(alice, 'Alice');
  await expect(alice.getByText('You are spectating')).toBeVisible();
  await expect(alice.getByRole('button', { name: 'Play', exact: true })).toBeVisible();
  await expectPlayers(alice, ['Bob']);
});

test('a page whose world is not in the list shows the reason and leads to the lobby', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await alice.evaluate((key) => window.localStorage.removeItem(key), STORAGE_KEY);
  await connection.losePlayer(bob, ['Bob']);
  await expect(alice.getByRole('status')).toContainText('Player not found in room');
  await lobbyButton(alice).click();
  await expect(alice).toHaveURL('/');
  await expectPlayers(bob, ['Bob']);
});

test('a link with the code of a world in the list and another player does not lead into the world', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  await exitGame(alice);
  const joins = countJoins(alice);
  const link = new URLSearchParams({
    roomId: 'none', playerId: 'other', playerToken: 'other', roomCode: room.code, playerName: 'Mallory', canvasSizeX: 800, canvasSizeY: 800,
  });
  await alice.goto(`/game?${link}`);
  await expect(alice.getByRole('status')).toContainText('Room not found');
  await lobbyButton(alice).click();
  await expect(entry(alice, 'Browser test')).toContainText('As Alice');
  expect(joins()).toBe(0);
});

test('the Back button does not lead back into a world that the player left with Exit Game', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await exitGame(alice);
  const joins = countJoins(alice);
  await alice.goBack();
  await expect(playButton(alice)).toBeVisible();
  await expect(alice).toHaveURL('/');
  expect(joins()).toBe(0);
});

test('a page left with the Back button stays in the lobby when its player is gone', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await alice.goBack();
  await expect(playButton(alice)).toBeVisible();
  const joins = countJoins(alice);
  await connection.losePlayer(bob, ['Bob']);
  // It rejoins once more, and is refused
  await expect.poll(connection.count).toBe(2);
  await alice.waitForTimeout(1_000);
  expect(joins()).toBe(0);
  await expect(alice).toHaveURL('/');
  await expectPlayers(bob, ['Bob']);
  await playFromList(alice, 'Alice');
  await expectPlayers(bob, ['Alice', 'Bob']);
});

test('a player who exits while the join of the way back is under way leaves again, and can play at once', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  let letJoin;
  const mayJoin = new Promise((resolve) => { letJoin = resolve; });
  const joins = countJoins(alice);
  await alice.route('**/api/joinGame', async (route) => {
    if (route.request().method() === 'POST') await mayJoin;
    await route.continue();
  });
  await connection.losePlayer(bob, ['Bob']);
  await expect(alice.getByRole('status')).toContainText('Going back into the world');
  await expect.poll(joins).toBe(1);
  await exitGame(alice);
  const answer = alice.waitForResponse(response => response.url().endsWith('/api/joinGame') && response.request().method() === 'POST');
  letJoin();
  expect((await answer).status()).toBe(200);
  // The name would be playing for 10 s if the player had not left
  await expect(alice).toHaveURL('/');
  await playFromList(alice, 'Alice');
  await expectPlayers(bob, ['Alice', 'Bob']);
  expect(joins()).toBe(2);
});

test('AC2.6: a page that was offline while its name joined from another page says so, and the other plays on', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const first = await newPlayerPage();
  const connection = await controlConnection(first);
  const room = await createGame(first, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(first, ['Alice', 'Bob']);
  connection.isOffline = true;
  await connection.cut();

  const second = await first.context().newPage();
  await second.goto('/');
  await playFromList(second, 'Alice');
  await expectPlayers(second, ['Alice', 'Bob']);
  const { id } = await heroOf(second, 'Alice');

  connection.isOffline = false;
  await expect(first.getByRole('status')).toContainText('Alice is playing in this game');
  const connections = connection.count();
  // Longer than the first waits of a page that tries again
  await first.waitForTimeout(7_000);
  expect(connection.count()).toBe(connections);
  await expect(first.getByRole('status')).toContainText('Alice is playing in this game');
  expect((await heroOf(bob, 'Alice')).id).toBe(id);
  await expectPlayerMoves(second, 'Alice', bob);
  await lobbyButton(first).click();
  await expect(first).toHaveURL('/');
});

test('AC2.7: while the server answers 503 the page says that it tries again, and is then in the world', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  const unavailable = { status: 503, error: 'This world cannot be opened now, try again later' };
  await stageJoins(alice, [unavailable, unavailable]);
  await connection.losePlayer(bob, ['Bob']);
  await expect(alice.getByRole('status')).toContainText(`${unavailable.error}. Trying again in 2 s`);
  await expect(alice.getByRole('status')).toContainText('Trying again in 4 s');
  await expect(lobbyButton(alice)).toHaveCount(0);
  for (const page of [alice, bob]) await expectPlayers(page, ['Alice', 'Bob']);
  await expect(alice.getByRole('status')).toHaveCount(0);
  await expectPlayerMoves(alice, 'Alice', bob);
});

test('AC2.7: a server that stays unavailable ends the way back after tries at 2, 4, 8, 16 and 30 s', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await alice.clock.install();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  const unavailable = { status: 503, error: 'This world cannot be opened now, try again later' };
  await stageJoins(alice, Array(10).fill(unavailable));
  const joins = countJoins(alice);
  await connection.losePlayer(bob, ['Bob']);
  for (const seconds of [2, 4, 8, 16, 30]) {
    await expect(alice.getByRole('status')).toContainText(`Trying again in ${seconds} s`);
    await alice.clock.fastForward(seconds * 1000);
  }
  await expect(lobbyButton(alice)).toBeVisible();
  await expect(alice.getByRole('status')).toContainText(unavailable.error);
  await expect(alice.getByRole('status')).not.toContainText('Trying again');
  expect(joins()).toBe(6);
});

test('a page whose join reached the server but got no answer is back in the world once its name is free again', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  let isLost = false;
  await alice.route('**/api/joinGame', async (route) => {
    if (isLost || route.request().method() !== 'POST') return route.continue();
    isLost = true;
    expect((await route.fetch()).status()).toBe(200);
    return route.abort();
  });
  await connection.losePlayer(bob, ['Bob']);
  await expect(alice.getByRole('status')).toContainText('Failed to connect to server. Trying again in 2 s');
  await expect(alice.getByRole('status')).toContainText('Alice is playing in this game. Trying again in 4 s');
  await expect(alice.getByRole('status')).toHaveCount(0, { timeout: 20_000 });
  await expectPlayers(alice, ['Alice', 'Bob']);
  await expectPlayerMoves(alice, 'Alice', bob);
});

test('a page waits as long as a 429 asks for, and a player who leaves meanwhile does not come back', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await stageJoins(alice, [{
    status: 429, error: 'Too many requests, try again later',
    headers: { 'Retry-After': '5', 'Access-Control-Expose-Headers': 'Retry-After' },
  }]);
  await connection.losePlayer(bob, ['Bob']);
  await expect(alice.getByRole('status')).toContainText('Trying again in 5 s');
  await exitGame(alice);
  await alice.waitForTimeout(6_000);
  await expect(alice).toHaveURL('/');
  await expectPlayers(bob, ['Bob']);
});

test('the third way back within 5 minutes ends with the reason', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const connection = await controlConnection(alice);
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(alice, ['Alice', 'Bob']);
  for (let i = 0; i < 2; i++) {
    await connection.losePlayer(bob, ['Bob']);
    await expectPlayers(bob, ['Alice', 'Bob']);
    await expect(alice.getByRole('status')).toHaveCount(0);
    await expectPlayers(alice, ['Alice', 'Bob']);
  }
  await connection.losePlayer(bob, ['Bob']);
  await expect(alice.getByRole('status')).toContainText('Player not found in room');
  await expect(lobbyButton(alice)).toBeVisible();
  await expectPlayers(bob, ['Bob']);
});

test('AC2.8: of two tabs with one address whose player is gone one is in the world, and the other shows the reason', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const first = await newPlayerPage();
  const second = await first.context().newPage();
  const connections = [await controlConnection(first), await controlConnection(second)];
  const room = await createGame(first, 'Alice');
  await second.goto(first.url());
  await expectInGame(second, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(bob, ['Alice', 'Bob']);

  for (const connection of connections) connection.isOffline = true;
  await connections[1].cut();
  await connections[0].losePlayer(bob, ['Bob']);
  for (const connection of connections) connection.isOffline = false;

  await expect.poll(async () => (await lobbyButton(first).count()) + (await lobbyButton(second).count())).toBe(1);
  await expectPlayers(bob, ['Alice', 'Bob']);
  const [winner, loser] = await lobbyButton(second).count() ? [first, second] : [second, first];
  await expect(loser.getByRole('status')).toContainText('Alice is playing in this game');
  await expectPlayers(winner, ['Alice', 'Bob']);
  const { id } = await heroOf(winner, 'Alice');
  const address = winner.url();

  // That both stay so has no sign to wait for
  await winner.waitForTimeout(30_000);
  expect(winner.url()).toBe(address);
  await expect(winner.getByRole('status')).toHaveCount(0);
  await expect(loser.getByRole('status')).toContainText('Alice is playing in this game');
  expect((await heroOf(bob, 'Alice')).id).toBe(id);
  await expectPlayerMoves(winner, 'Alice', bob);
});

test('a spectator of a world has it in its list, and plays when it opens it there', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const carol = await joinAsSpectator(newPlayerPage, 'Carol', room);
  await exitGame(carol);
  await playFromList(carol, 'Carol');
  await expectPlayers(alice, ['Alice', 'Carol']);
});
