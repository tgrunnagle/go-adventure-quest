import {
  closeRoomSettings, createGame, exitGame, expect, expectInGame, expectPlayerMoves, expectPlayers, expectShown, expectStrikes,
  fillCreateForm, fillJoinForm, heldSettings, heroOf, inMenu, openCreateForm, openMenu, openRoomSettings, roomSettings, shownTexts,
  startTwoPlayerGame, submitJoinForm, test,
} from './game.js';
import { enemyOf, strikeInReach, walkTo } from './quest.js';

// Outside the gate of the camp, near the enemy that stands there
const OUTSIDE_X = 480;
const ENEMY = 'enemy-30-9';

// Reports, for each player, whether the canvas is opaque at its centre and
// whether the area around it differs from the backdrop and blocks alone. The
// backdrop is opaque everywhere, so the first check alone would pass with no
// player drawn.
const drawnPlayers = (page) => page.evaluate(() => new Promise((resolve) => {
  // The game requested its callback for this frame first, so it has already
  // drawn when this one runs
  requestAnimationFrame((timestamp) => {
    const { canvas, ctx, gameStateManager } = window.gameInstance;
    const objects = Object.values(gameStateManager.gameObjects);

    const background = document.createElement('canvas');
    background.width = canvas.width;
    background.height = canvas.height;
    const backgroundCtx = background.getContext('2d');
    backgroundCtx.setTransform(ctx.getTransform());
    backgroundCtx.translate(-gameStateManager.camera.x, -gameStateManager.camera.y);
    const blocks = objects.filter(object => object.serverState.objectType === 'block');
    gameStateManager.blockLayer.render(backgroundCtx, blocks, gameStateManager.worldSizeX, gameStateManager.worldSizeY);

    const players = objects.filter(object => object.serverState.objectType === 'hero');
    resolve(players.map((player) => {
      const { predictedX, predictedY } = player.interpPosition(timestamp);
      const centre = ctx.getTransform().transformPoint(gameStateManager.camera.toCanvas({ x: predictedX, y: predictedY }));
      const [x, y] = [Math.floor(centre.x), Math.floor(centre.y)];
      const area = [x - 5, y - 5, 11, 11];
      const shown = ctx.getImageData(...area).data;
      const behind = backgroundCtx.getImageData(...area).data;
      return {
        name: player.serverState.name,
        centreIsOpaque: ctx.getImageData(x, y, 1, 1).data[3] > 0,
        differsFromBackground: shown.some((value, i) => value !== behind[i]),
      };
    }).sort((a, b) => a.name.localeCompare(b.name)));
  });
}));

// The page of a player, whose hero lives: with the controls, and without a button for another role
async function expectPlayerPage(page, name) {
  await expect.poll(async () => (await heroOf(page, name))?.dead).toBe(false);
  await inMenu(page, menu => expect(menu.locator('details.instructions')).toBeVisible());
  await expect(page.getByText('You are spectating')).toHaveCount(0);
  for (const role of ['Spectate', 'Play']) {
    await expect(page.getByRole('button', { name: role, exact: true })).toHaveCount(0);
  }
}

test('AC1.1 of #68: the join form offers no role, and who joins has a living hero on both pages', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const bob = await newPlayerPage();
  await fillJoinForm(bob, 'Bob', room);
  await expect(bob.getByRole('checkbox')).toHaveCount(0);
  await expect(bob.getByText(/spectat/i)).toHaveCount(0);
  await expect(bob.locator('form').locator('input, select')).toHaveCount(3);
  const join = bob.waitForRequest(request => request.url().endsWith('/api/joinGame') && request.method() === 'POST');
  await submitJoinForm(bob);
  expect((await join).postDataJSON()).not.toHaveProperty('isSpectator');
  await expectInGame(bob, 'Bob');

  for (const [page, name] of [[alice, 'Alice'], [bob, 'Bob']]) {
    await expectPlayers(page, ['Alice', 'Bob']);
    await expect.poll(async () => (await heroOf(page, 'Bob')).dead).toBe(false);
    await expectPlayerPage(page, name);
    expect(page.url()).not.toContain('isSpectator');
  }
  await expectPlayerMoves(bob, 'Bob', alice);
});

test('AC1.2 of #68: the address of a player with isSpectator=true, as an old tab has it, shows the page of a player', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const { id } = await heroOf(alice, 'Alice');
  await alice.goto(`${alice.url()}&isSpectator=true`);
  await alice.reload();
  await expectInGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice', 'Bob']);
  await expectPlayerPage(alice, 'Alice');
  expect((await heroOf(alice, 'Alice')).id).toBe(id);
  await expectPlayerMoves(alice, 'Alice', bob);
});

test('a second player joins with the displayed code and password, and both see both players', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);

  for (const page of [alice, bob]) {
    await expect.poll(() => drawnPlayers(page)).toEqual([
      { name: 'Alice', centreIsOpaque: true, differsFromBackground: true },
      { name: 'Bob', centreIsOpaque: true, differsFromBackground: true },
    ]);
  }
});

test('a player who holds a movement key moves in the other browser', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expectPlayerMoves(alice, 'Alice', bob);
});

test('AC2.3: two players fight side by side, see one of them die and come back, and see it leave', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const pages = [alice, bob];
  await expectStrikes(alice, 'Alice', () => alice.locator('canvas').click(), bob);

  // The enemy comes to Alice, whose blows both see
  await walkTo(alice, 'Alice', 'x', OUTSIDE_X);
  const { mh } = await enemyOf(alice, ENEMY);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', ENEMY);
    return (await enemyOf(alice, ENEMY)).h;
  }, { intervals: [150], timeout: 15_000 }).toBeLessThan(mh);
  await expect.poll(async () => (await enemyOf(bob, ENEMY)).h).toBeLessThan(mh);

  // She stands still from here on, until it has killed her
  await expect.poll(async () => (await heroOf(bob, 'Alice')).h, { timeout: 15_000 }).toBeLessThan(100);
  await Promise.all([
    // The mark between the names is only in the kill feed
    expect.poll(() => shownTexts(alice), { intervals: [100], timeout: 20_000 })
      .toEqual(expect.arrayContaining(['Skeleton', ' \u2192 ', 'Alice', 'You died'])),
    expect.poll(() => shownTexts(bob), { intervals: [100], timeout: 20_000 })
      .toEqual(expect.arrayContaining(['Skeleton', ' \u2192 ', 'Alice'])),
    ...pages.map(page => expect.poll(async () => (await heroOf(page, 'Alice')).dead, { intervals: [100], timeout: 20_000 }).toBe(true)),
  ]);
  expect((await heroOf(bob, 'Bob')).dead).toBe(false);
  for (const page of pages) await expect.poll(async () => (await heroOf(page, 'Alice')).dead).toBe(false);
  await expectPlayerMoves(alice, 'Alice', bob);

  await exitGame(alice);
  await expectPlayers(bob, ['Bob']);
});

test('a wrong password shows an error in the lobby, and the right one then joins', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const bob = await newPlayerPage();
  const { code, password } = await createGame(alice, 'Alice');

  await fillJoinForm(bob, 'Bob', { code, password: `${password}-wrong` });
  await submitJoinForm(bob);
  await expect(bob.getByText('invalid room password')).toBeVisible();
  await expect(bob).toHaveURL('/');
  await expect(bob.getByRole('button', { name: 'Join World', exact: true })).toBeEnabled();

  // The same form with only the password changed, so the password was the cause
  await bob.getByLabel('World Password').fill(password);
  await submitJoinForm(bob);
  await expectInGame(bob, 'Bob');
  await expectPlayers(bob, ['Alice', 'Bob']);
});

test('a create shows why the server refused it, or that there was no answer, and can be sent again', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const start = alice.getByRole('button', { name: 'Start Game' });
  const refusal = alice.getByText('The server is full, try again later');
  const noAnswer = alice.getByText('Failed to connect to server');
  const answerCreatesWith = (handler) => alice.route('**/api/createGame', handler, { times: 1 });
  await openCreateForm(alice);
  await fillCreateForm(alice, 'Alice');

  await answerCreatesWith(route => route.fulfill({
    status: 503,
    headers: { 'Access-Control-Allow-Origin': '*' },
    json: { success: false, error: 'The server is full, try again later' },
  }));
  await start.click();
  await expect(refusal).toBeVisible();
  await expect(start).toBeEnabled();

  await answerCreatesWith(route => route.abort());
  await start.click();
  await expect(noAnswer).toBeVisible();
  await expect(refusal).toBeHidden();
  await expect(start).toBeEnabled();

  // The server itself answers this one
  await start.click();
  await expectInGame(alice, 'Alice');
});

test('the controls are collapsed until opened', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await openMenu(alice);
  const toggle = alice.getByText('Controls', { exact: true });
  const instructions = alice.getByText('to strike where you point');
  await expect(toggle).toBeVisible();
  await expect(instructions).toBeHidden();

  await toggle.click();
  await expect(instructions).toBeVisible();
  // Space rolls, and must not press the toggle that the click focused
  await alice.keyboard.press('Space');
  await expect(instructions).toBeVisible();

  await toggle.click();
  await expect(instructions).toBeHidden();
});

test('AC2.1 of #65: mute, reload and unmute', async ({ newPlayerPage }) => {
  const { bob } = await startTwoPlayerGame(newPlayerPage);
  await inMenu(bob, menu => expect(menu.getByText('Game master: Alice')).toBeVisible());
  const sound = roomSettings(bob).getByRole('switch', { name: 'Sound' });
  const isMuted = () => bob.evaluate(() => window.gameInstance.isMuted());
  const reload = async () => {
    await bob.reload();
    await expectInGame(bob, 'Bob');
  };
  await inMenu(bob, menu => expect(menu.getByRole('button', { name: /mute/i })).toHaveCount(0));

  await openRoomSettings(bob);
  await expect(sound).toBeChecked();
  await sound.click();
  await expect(sound).not.toBeChecked();
  // At once, with the window still open
  expect(await isMuted()).toBe(true);
  await closeRoomSettings(bob, 'Close');
  await reload();
  expect(await isMuted()).toBe(true);
  await bob.keyboard.press('m');
  expect(await isMuted()).toBe(true);

  await openRoomSettings(bob);
  await expect(sound).not.toBeChecked();
  await sound.click();
  await expect(sound).toBeChecked();
  await closeRoomSettings(bob, 'Close');
  expect(await isMuted()).toBe(false);
  await reload();
  expect(await isMuted()).toBe(false);
  await bob.keyboard.press('m');
  expect(await isMuted()).toBe(false);
});

test('Cancel of the settings does not take the sound back', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await inMenu(alice, menu => expect(menu.getByText('Game master: you')).toBeVisible());
  await openRoomSettings(alice);
  await roomSettings(alice).getByLabel('World Name').fill('Dusk');
  await roomSettings(alice).getByRole('switch', { name: 'Sound' }).click();
  await closeRoomSettings(alice, 'Cancel');
  expect(await alice.evaluate(() => window.gameInstance.isMuted())).toBe(true);
  expect(await heldSettings(alice)).toEqual({ roomName: 'Browser test' });
});
