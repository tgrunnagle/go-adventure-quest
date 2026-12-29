import {
  botsSection, closeRoomSettings, createGame, expect, expectInGame, fillJoinForm, heldSettings, joinAsSpectator, MAP_TYPE,
  openRoomSettings, roomSettings, startTwoPlayerGame, submitJoinForm, test,
} from './game.js';
import { QUEST_MAP } from './quest.js';

// Records the changes of settings that page sends from now on
const recordSettingsRequests = (page) => {
  const requests = [];
  page.on('request', (request) => {
    if (request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/settings')) requests.push(request.postDataJSON());
  });
  return requests;
};

// The heading of the game page, with the room's name
const roomHeading = (page, name) => page.getByRole('heading', { name: `Game Room: ${name}` });

// Changes the room's name in the window of its settings
async function renameRoom(page, name) {
  await openRoomSettings(page);
  await roomSettings(page).getByLabel('Room Name').fill(name);
  await closeRoomSettings(page, 'OK');
}

// The server passes the role on 30 s after the game master lost its connection, and looks once a
// second
const LOST_CONNECTION_MS = 40_000;

test('both players see that the creator is the game master, and the other player is once it exits', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expect(alice.getByText('Game master: you')).toBeVisible();
  await expect(bob.getByText('Game master: Alice')).toBeVisible();

  await alice.getByRole('button', { name: 'Exit Game' }).click();
  await expect(bob.getByText('Game master: you')).toBeVisible({ timeout: 2_000 });
});

test('the other player is the game master once the creator has closed its page for 30 s', async ({ newPlayerPage }) => {
  test.setTimeout(LOST_CONNECTION_MS + 30_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expect(bob.getByText('Game master: Alice')).toBeVisible();

  // A closed page sends no exit, so Alice stays in the room without a connection
  await alice.context().close();
  await expect(bob.getByText('Game master: you')).toBeVisible({ timeout: LOST_CONNECTION_MS });
});

test('Cancel sends nothing, and OK sends one change that the other player sees, read only with Close', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expect(alice.getByText('Game master: you')).toBeVisible();
  const requests = recordSettingsRequests(alice);
  const name = roomSettings(alice).getByLabel('Room Name');

  // Cancel, by the button and by Escape, drops the change
  await openRoomSettings(alice);
  await name.fill('Dusk wars');
  await closeRoomSettings(alice, 'Cancel');
  await openRoomSettings(alice);
  await expect(name).toHaveValue('Browser test');
  await name.fill('Dusk wars');
  await alice.keyboard.press('Escape');
  await expect(roomSettings(alice)).toHaveCount(0);
  // OK with nothing changed closes the window too
  await openRoomSettings(alice);
  await expect(name).toHaveValue('Browser test');
  await closeRoomSettings(alice, 'OK');
  // Long enough for a request that should not come
  await alice.waitForTimeout(500);
  expect(requests).toEqual([]);
  expect(await heldSettings(bob)).toEqual({ roomName: 'Browser test' });

  await openRoomSettings(alice);
  await name.fill('Dusk wars');
  await closeRoomSettings(alice, 'OK');
  await expect.poll(() => heldSettings(bob)).toEqual({ roomName: 'Dusk wars' });
  expect(requests).toEqual([{ roomName: 'Dusk wars' }]);

  await openRoomSettings(bob);
  // The window sits in the room's info, whose shadow for the wall would smear its text
  await expect(roomSettings(bob).getByText('Only the game master can change the settings')).toHaveCSS('text-shadow', 'none');
  await expect(roomSettings(bob).getByLabel('Room Name')).toHaveValue('Dusk wars');
  await expect(roomSettings(bob).getByLabel('Room Name')).toBeDisabled();
  await expect(roomSettings(bob).getByRole('button')).toHaveText(['Close']);
  await closeRoomSettings(bob, 'Close');
});

test('an OK the server refuses keeps the window open with its error and the draft', async ({ page }) => {
  await createGame(page, 'Alice');
  // The role may pass on while the window is open
  await page.route('**/api/rooms/*/settings', (route) => route.fulfill({
    status: 403, contentType: 'application/json', body: JSON.stringify({ success: false, error: 'Only the game master can do that' }),
  }));
  await openRoomSettings(page);
  const name = roomSettings(page).getByLabel('Room Name');
  await name.fill('Refused name');
  await roomSettings(page).getByRole('button', { name: 'OK', exact: true }).click();
  await expect(roomSettings(page).getByText('Only the game master can do that')).toBeVisible();
  await expect(roomSettings(page)).toBeVisible();
  await expect(name).toHaveValue('Refused name');
  expect(await heldSettings(page)).toEqual({ roomName: 'Browser test' });
});

test('the game master renames the room, both headings change at once, and a player that joins later gets the new name', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  for (const page of [alice, bob]) await expect(roomHeading(page, 'Browser test')).toBeVisible();

  await openRoomSettings(alice);
  const name = roomSettings(alice).getByLabel('Room Name');
  await expect(name).toHaveValue('Browser test');
  // Typed into the field, the keys of the game move nobody, and a space is typed
  await name.fill('');
  await expect(roomSettings(alice).getByText('The room needs a name')).toBeVisible();
  await expect(roomSettings(alice).getByRole('button', { name: 'OK', exact: true })).toBeDisabled();
  await alice.evaluate(() => {
    const game = window.gameInstance;
    const send = game.sendMessage.bind(game);
    window.sentKeys = [];
    game.sendMessage = (type, payload) => {
      if (type === 'Key') window.sentKeys.push(payload.key);
      return send(type, payload);
    };
  });
  await name.pressSequentially('Dawn wars');
  await expect(name).toHaveValue('Dawn wars');
  expect(await alice.evaluate(() => window.sentKeys)).toEqual([]);
  const requests = recordSettingsRequests(alice);
  await closeRoomSettings(alice, 'OK');
  expect(requests).toEqual([{ roomName: 'Dawn wars' }]);
  for (const page of [alice, bob]) await expect(roomHeading(page, 'Dawn wars')).toBeVisible();

  const carol = await newPlayerPage();
  const code = await alice.locator('p', { hasText: 'Room Code:' }).locator('strong').innerText();
  const password = await alice.locator('p', { hasText: 'Password:' }).locator('strong').innerText();
  await fillJoinForm(carol, 'Carol', { code, password });
  await submitJoinForm(carol);
  await expectInGame(carol, 'Carol');
  await expect(roomHeading(carol, 'Dawn wars')).toBeVisible();
});

for (const [game, mapType] of [['archery', MAP_TYPE], ['quest', QUEST_MAP]]) {
  test(`the page of the ${game} shows no bots, and its game master renames the room`, async ({ newPlayerPage }) => {
    // AC1.1 of #27
    const alice = await newPlayerPage();
    const listed = alice.waitForResponse(response =>
      response.request().method() === 'GET' && /\/api\/rooms\/[^/]+\/bots$/.test(new URL(response.url()).pathname));
    await createGame(alice, 'Alice', mapType);
    // The page has asked, and the server has said that there are none to have
    const answer = await listed;
    expect(answer.status()).toBe(409);
    expect(await answer.json()).toMatchObject({ error: 'This game has no bot players' });

    await expect(alice.getByText('Game master: you')).toBeVisible();
    await expect(roomHeading(alice, 'Browser test')).toBeVisible();
    await renameRoom(alice, 'No bots here');
    await expect(roomHeading(alice, 'No bots here')).toBeVisible();
    await expect(botsSection(alice)).toHaveCount(0);
    await expect(alice.getByRole('button', { name: 'Add bot' })).toHaveCount(0);
  });
}

test('a spectator takes over a game once its creator exits, and renames the room while it watches', async ({ newPlayerPage }) => {
  // AC2.1 of #497
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const carol = await joinAsSpectator(newPlayerPage, 'Carol', room);
  await expect(carol.getByText('Game master: Alice')).toBeVisible();

  await alice.getByRole('button', { name: 'Exit Game' }).click();
  await expect(carol.getByText('Game master: you')).toBeVisible();
  await expect(carol.getByText('You are spectating')).toBeVisible();

  await renameRoom(carol, 'Carol watches');
  await expect(roomHeading(carol, 'Carol watches')).toBeVisible();
  await expect(carol.getByText('Game master: you')).toBeVisible();
  await expect(carol.getByText('You are spectating')).toBeVisible();
});

test('of two spectators one is the game master once the creator exits, and the other sees its name', async ({ newPlayerPage }) => {
  // AC3.1 of #497
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const watchers = [];
  for (const name of ['Carol', 'Dave']) {
    const page = await joinAsSpectator(newPlayerPage, name, room);
    await expect(page.getByText('Game master: Alice')).toBeVisible();
    watchers.push({ name, page });
  }

  await alice.getByRole('button', { name: 'Exit Game' }).click();
  // The role passes at random
  const you = ({ page }) => page.getByText('Game master: you');
  await expect(you(watchers[0]).or(watchers[0].page.getByText('Game master: Dave'))).toBeVisible();
  const [master, other] = await you(watchers[0]).isVisible() ? watchers : [...watchers].reverse();
  await expect(you(master)).toBeVisible();
  await expect(other.page.getByText(`Game master: ${master.name}`)).toBeVisible();

  // Only the game master can change the settings
  await renameRoom(master.page, 'Watched');
  for (const { page } of watchers) await expect(roomHeading(page, 'Watched')).toBeVisible();
  await openRoomSettings(other.page);
  await expect(roomSettings(other.page).getByLabel('Room Name')).toBeDisabled();
  await closeRoomSettings(other.page, 'Close');
});
