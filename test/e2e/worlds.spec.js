import {
  clickCreateNewWorld, closeRoomSettings, createGame, expect, expectInGame, expectPlayerMoves, expectPlayers, fillJoinForm,
  heldObjects, heroOf, joinAsSpectator, openCreateForm, openRoomSettings, roomSettings, startGame, startTwoPlayerGame,
  submitJoinForm, test,
} from './game.js';
import { BOW, walkToPlace } from './quest.js';

const STORAGE_KEY = 'adventure-quest.worlds';

const worldsList = (page) => page.getByRole('region', { name: 'Your Worlds' });
const entries = (page) => worldsList(page).getByRole('listitem');
const entryNames = (page) => entries(page).locator('strong');
const entry = (page, text) => entries(page).filter({ hasText: text });
const playButton = (page, world = 'Browser test') => worldsList(page).getByRole('button', { name: `Play ${world}`, exact: true });
const removeButton = (page, world) => worldsList(page).getByRole('button', { name: `Remove ${world}`, exact: true });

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
  code: `OLD${i}`, name: `World ${i}.`, mapType: 'vale', password: 'PASSWORD', playerName: 'Alice', playedAt: 1000 + i,
});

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
  await expect(entry(alice, 'Browser test')).toContainText('as Alice');
  await expect(worldsList(alice)).toContainText('Remove only takes a world off this list');

  await playFromList(alice, 'Alice');
  await expectBow(alice, 'Alice');
  await alice.keyboard.press('i');
  await expect(alice.getByRole('dialog', { name: 'Inventory' }).getByRole('listitem').locator('strong')).toHaveText(['Sword', 'Bow']);
  await exitGame(alice);
  const shown = await entries(alice).allInnerTexts();
  await alice.reload();
  await expect(entries(alice)).toHaveText(shown.map(text => text.replace(/\n+/g, '')));
  await expect(entries(alice)).toHaveCount(1);

  const other = await newPlayerPage();
  await openCreateForm(other);
  // The lobby has loaded and reached the server
  await expect(other.getByLabel('Select Map').locator('option').first()).toBeAttached();
  await expect(worldsList(other)).toHaveCount(0);
});

test('AC1.2: a friend opens the world from its own list while the player who made it is away', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await exitGame(bob);
  await exitGame(alice);
  await expect(entry(bob, 'Browser test')).toContainText('as Bob');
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
  for (const page of [alice, bob]) {
    await expect(page.getByRole('heading', { name: 'World: Dusk' })).toBeVisible();
    await exitGame(page);
    await expect(entryNames(page)).toHaveText(['Dusk']);
  }

  await fillJoinForm(bob, 'Robert', room);
  await submitJoinForm(bob);
  await expectInGame(bob, 'Robert');
  await exitGame(bob);
  await expect(entries(bob)).toHaveCount(1);
  await expect(entry(bob, 'Dusk')).toContainText('as Robert');
  await playFromList(bob, 'Robert', 'Dusk');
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

test('a spectator of a world has it in its list, and plays when it opens it there', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const carol = await joinAsSpectator(newPlayerPage, 'Carol', room);
  await exitGame(carol);
  await playFromList(carol, 'Carol');
  await expectPlayers(alice, ['Alice', 'Carol']);
});
