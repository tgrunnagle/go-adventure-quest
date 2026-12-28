import {
  closeRoomSettings, createGame, expect, expectInGame, fillJoinForm, heldSettings, openRoomSettings, roomSettings,
  startTwoPlayerGame, submitJoinForm, test,
} from './game.js';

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
