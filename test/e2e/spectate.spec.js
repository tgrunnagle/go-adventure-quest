import {
  closeRoomSettings, createGame, expect, expectInGame, expectPlayerMoves, expectPlayers, expectShown, expectRolls,
  heldObjects, heroOf, joinAsSpectator, MAP_TYPE, openRoomSettings, roomSettings, shownTexts, startTwoPlayerGame, test,
} from './game.js';
import { itemById, takeWeapons, walkToPlace, weaponOf } from './quest.js';

const spectateButton = (page) => page.getByRole('button', { name: 'Spectate', exact: true });
const playButton = (page) => page.getByRole('button', { name: 'Play', exact: true });
const controlsList = (page) => page.locator('details.instructions');

// The page is that of a spectator, or of a player
async function expectSpectating(page) {
  await expect(page.getByText('You are spectating')).toBeVisible();
  await expect(playButton(page)).toBeVisible();
  await expect(spectateButton(page)).toHaveCount(0);
  await expect(controlsList(page)).toHaveCount(0);
}

async function expectPlayerPage(page) {
  await expect(controlsList(page)).toBeVisible();
  await expect(spectateButton(page)).toBeVisible();
  await expect(playButton(page)).toHaveCount(0);
  await expect(page.getByText('You are spectating')).toHaveCount(0);
}

async function spectate(page) {
  await spectateButton(page).click();
  await expectSpectating(page);
}

async function play(page) {
  await playButton(page).click();
  await expectPlayerPage(page);
}

test('a player clicks Spectate: both pages lose the player and name the spectator, and the other plays on', async ({ newPlayerPage }) => {
  // AC1.1 and AC2.2 of #498
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await spectate(alice);
  for (const page of [alice, bob]) await expectPlayers(page, ['Bob']);
  await expectShown([alice, bob], 'Spectators:', 'Alice');
  await expect(bob.getByText('Game master: Alice')).toBeVisible();
  await expect(alice.getByText('Game master: you')).toBeVisible();
  for (const watcher of [bob, alice]) await expectPlayerMoves(bob, 'Bob', watcher);
});

test('a reload keeps the role of a player who switched to spectator', async ({ newPlayerPage }) => {
  // AC1.4 of #498
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const roomCode = alice.locator('p', { hasText: 'World Code:' }).locator('strong');
  const code = await roomCode.innerText();
  await spectate(alice);
  await expectPlayers(bob, ['Bob']);

  await alice.reload();
  await expectInGame(alice, 'Alice');
  await expect(roomCode).toHaveText(code);
  await expectPlayers(alice, ['Bob']);
  await expectSpectating(alice);
  await expectShown([alice, bob], 'Spectators:', 'Alice');
  await expectPlayers(bob, ['Bob']);
});

test('the game master watches another play, stays the game master, and renames the room', async ({ newPlayerPage }) => {
  // AC2.1 of #498
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await spectate(alice);
  await expectPlayers(alice, ['Bob']);
  await expect(alice.getByText('Game master: you')).toBeVisible();
  await expectPlayerMoves(bob, 'Bob', alice);

  await openRoomSettings(alice);
  await roomSettings(alice).getByLabel('World Name').fill('Watched');
  await closeRoomSettings(alice, 'OK');
  for (const page of [alice, bob]) await expect(page.getByRole('heading', { name: 'World: Watched' })).toBeVisible();
  await expect(alice.getByText('Game master: you')).toBeVisible();
  await expect(bob.getByText('Game master: Alice')).toBeVisible();
  await expectSpectating(alice);
});

test('a player who switched to spectator clicks Play, comes to life after 3 s and moves on both pages', async ({ newPlayerPage }) => {
  // AC3.1 of #498
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await spectate(alice);
  await expectPlayers(bob, ['Bob']);
  await expectShown([alice, bob], 'Spectators:', 'Alice');

  const clickedAt = Date.now();
  await play(alice);
  for (const page of [alice, bob]) {
    await expectPlayers(page, ['Alice', 'Bob']);
    expect(await heroOf(page, 'Alice')).toMatchObject({ dead: true });
    await expect.poll(() => shownTexts(page)).not.toContain('Spectators:');
  }
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dead, { intervals: [100] }).toBe(false);
  // The server brings it to life 3 s after the switch by its own clock, which in Docker's VM can run some
  // percent faster than this one. TestSetSpectator_BackToPlayer checks the exact time
  expect(Date.now() - clickedAt).toBeGreaterThan(2_400);
  for (const watcher of [alice, bob]) await expectPlayerMoves(alice, 'Alice', watcher);
});

test('AC1.4: a player that spectates and plays again has its items and its weapon, which nobody else could take', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const items = await takeWeapons(alice, 'Alice');
  const { id, x, y } = await heroOf(alice, 'Alice');
  for (const item of items) await expect.poll(async () => (await itemById(bob, item))?.own).toBe(id);

  await spectate(alice);
  for (const page of [alice, bob]) {
    for (const item of items) await expect.poll(() => itemById(page, item)).toBeUndefined();
  }
  // Where the hero was, Bob finds nothing to pick up
  await walkToPlace(bob, 'Bob', { x, y });
  await bob.keyboard.press('e');
  await bob.waitForTimeout(500);
  const bobId = (await heroOf(bob, 'Bob')).id;
  expect((await heldObjects(alice, 'item')).filter(({ own }) => own === bobId)).toEqual([]);

  await play(alice);
  for (const page of [alice, bob]) {
    await expect.poll(() => weaponOf(page, 'Alice')).toBe('bow');
    for (const item of items) await expect.poll(async () => (await itemById(page, item))?.own).toBe(id);
  }
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dead).toBe(false);
  expect(await weaponOf(alice, 'Alice')).toBe('bow');
});

test('who joined as a spectator clicks Play, comes to life after a wait and moves on both pages', async ({ newPlayerPage }) => {
  // AC3.2 of #498
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const carol = await joinAsSpectator(newPlayerPage, 'Carol', room);

  await play(carol);
  for (const page of [alice, carol]) {
    await expectPlayers(page, ['Alice', 'Carol']);
    expect(await heroOf(page, 'Carol')).toMatchObject({ dead: true });
  }
  await expect.poll(async () => (await heroOf(carol, 'Carol')).dead).toBe(false);
  for (const watcher of [carol, alice]) await expectPlayerMoves(carol, 'Carol', watcher);
});

test('the page of each role, and after a click on Play, Space rolls and does not switch back', async ({ newPlayerPage }) => {
  // AC4.1 of #498
  const alice = await newPlayerPage();
  let switches = 0;
  alice.on('websocket', socket => socket.on('framesent', ({ payload }) => {
    if (String(payload).includes('"SetSpectator"')) switches++;
  }));
  await createGame(alice, 'Alice');
  await expectPlayerPage(alice);
  await spectate(alice);
  await play(alice);
  expect(switches).toBe(2);

  await expect.poll(async () => (await heroOf(alice, 'Alice'))?.dead).toBe(false);
  await expectRolls(alice, 'Alice', () => alice.keyboard.press('Space'));
  // The roll came from the server after the key was released, so a pressed button would have sent by now
  expect(switches).toBe(2);
  await expectPlayerPage(alice);
  await expectPlayers(alice, ['Alice']);
});

test('a training room offers a spectator neither button, and is in no list of worlds', async ({ newPlayerPage }) => {
  // AC4.4 of #498, and AC1.6 of #39
  const page = await newPlayerPage();
  await page.goto('/');
  const api = await page.evaluate(() => window.APP_CONFIG.BACKEND_API_URL);
  const response = await page.request.post(`${api}/api/createGame`, {
    data: { playerName: 'Trainee', roomName: 'Training', mapType: MAP_TYPE, trainingMode: true },
  });
  const { roomCode, roomPassword } = await response.json();
  const carol = await joinAsSpectator(newPlayerPage, 'Carol', { code: roomCode, password: roomPassword });
  // The full update that names the players says too that Carol spectates
  await expectPlayers(carol, ['Trainee']);
  await expect(carol.getByRole('button', { name: 'Exit Game' })).toBeVisible();
  await expect(spectateButton(carol)).toHaveCount(0);
  await expect(playButton(carol)).toHaveCount(0);
  await expect(carol.getByText('You are spectating')).toBeVisible();
  await expect(carol.getByText('Training Mode')).toBeVisible();

  await carol.getByRole('button', { name: 'Exit Game' }).click();
  await expect(carol.getByRole('button', { name: 'Join Existing World' })).toBeVisible();
  await expect(carol.getByRole('region', { name: 'Your Worlds' })).toHaveCount(0);
});
