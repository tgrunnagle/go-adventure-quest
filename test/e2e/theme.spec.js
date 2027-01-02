import {
  clickCreateNewWorld, closeMenu, continueButton, createGame, expect, exitGame, fillCreateForm, heroOf, menuOf, openCreateForm,
  openMenu, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { goToMoor, heroWindow, shootArcher, skillButton } from './quest.js';
import { addTools, expectReadable, screenshot } from './theme.js';

// A window this high shows all of each panel, without scrolling
const HIGH = { width: 1280, height: 3200 };

test('every text of the lobby can be read, also a hint, an error and what cannot be used', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await page.setViewportSize(HIGH);
  const cards = page.locator('.landing-content');
  await openCreateForm(page);
  await expectReadable(page, cards, 'Create World', 'Your Name', 'Enter world name', 'Enter your name', 'Start Game', 'Back');

  // The server takes its time, and then refuses
  let answer;
  const isAsked = new Promise((resolve) => {
    page.route('**/api/createGame', (route) => {
      answer = () => route.fulfill({
        status: 503, headers: { 'Access-Control-Allow-Origin': '*' }, json: { success: false, error: 'The server is full' },
      });
      resolve();
    }, { times: 1 });
  });
  await fillCreateForm(page, 'Alice');
  await page.getByRole('button', { name: 'Start Game' }).click();
  await isAsked;
  await expect(page.getByLabel('World Name')).toBeDisabled();
  await expectReadable(page, cards, 'Browser test', 'Alice', 'Creating...');
  await answer();
  await expect(page.getByText('The server is full')).toBeVisible();
  await expectReadable(page, cards, 'The server is full');

  await page.getByRole('button', { name: 'Back' }).click();
  await expectReadable(page, cards, 'Create New World', 'Join Existing World');
  await page.getByRole('button', { name: 'Join Existing World' }).click();
  await expectReadable(page, cards, 'Enter world code', 'Enter world password', 'Join World');

  // With a world to play again
  await createGame(page, 'Alice');
  await exitGame(page);
  await expect(page.getByText('Your Worlds')).toBeVisible();
  await expectReadable(page, cards, 'Continue', 'Your Worlds', 'Browser test', 'Remove');
  // Refused, with all buttons disabled meanwhile
  let refuse;
  const isJoining = new Promise((resolve) => {
    page.route('**/api/joinGame', (route) => {
      refuse = () => route.fulfill({
        status: 409, headers: { 'Access-Control-Allow-Origin': '*' }, json: { success: false, error: 'Room is full' },
      });
      resolve();
    }, { times: 1 });
  });
  await continueButton(page).click();
  await isJoining;
  await expect(page.getByRole('button', { name: 'Opening...' })).toBeVisible();
  for (const button of await page.getByRole('button').all()) await expect(button).toBeDisabled();
  await expectReadable(page, cards, 'Opening...', 'Play', 'Create New World', 'Join Existing World');
  await refuse();
  await expect(page.getByText('Room is full')).toBeVisible();
  await expectReadable(page, cards, 'Room is full');

  // A world that is not there
  await page.goto('/game?roomId=none&playerId=none&playerToken=none&canvasSizeX=800&canvasSizeY=450');
  const message = page.locator('.game-messages');
  await expect(message.getByRole('button', { name: 'Back to the lobby' })).toBeVisible();
  await expectReadable(page, message, 'Back to the lobby');
});

test('every text of the menu, the inventory and the window of the hero can be read', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await alice.setViewportSize(HIGH);
  const room = await createGame(alice, 'Alice');
  await (await openMenu(alice)).getByText('Controls', { exact: true }).click();
  await expectReadable(alice, menuOf(alice), 'Menu', 'Alice', room.code, 'Settings', 'Controls', 'Space', 'Exit Game');
  await expectReadable(alice, alice.locator('.game-corner'), 'Menu (Esc)', 'Inventory (I)');
  await closeMenu(alice);

  await alice.keyboard.press('i');
  await expectReadable(alice, alice.getByRole('dialog', { name: 'Inventory' }), 'Inventory', 'Sword', 'Close');
  await alice.keyboard.press('k');
  // Without a point to spend its buttons cannot be used
  const hero = alice.getByRole('dialog', { name: 'Hero' });
  await expect(hero.getByRole('button', { name: 'Strength +1' })).toBeDisabled();
  await expectReadable(alice, hero, 'Hero', '+0% melee damage', '25 stamina, 4 s cooldown', 'Needs 20 Strength', 'Needs a ranged weapon', '+1',
    'Take back all points');
});

// Longer than 15 s on a busy machine, as level 2 takes a kill
test('the numbers of the slots of a learned skill can be read, in the one that it is in and in the others', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await shootArcher(alice, 'Alice');
  await alice.setViewportSize(HIGH);
  await alice.keyboard.press('k');
  await skillButton(alice, 'Challenge +1').click();
  await expect(skillButton(alice, 'Challenge in slot 1')).toHaveAttribute('aria-pressed', 'true');
  await expectReadable(alice, heroWindow(alice), 'Slot', '1', '2', '3', '4');
});

test('every text of the settings can be read, without a name and after a refusal', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await alice.setViewportSize(HIGH);
  await createGame(alice, 'Alice');
  await openRoomSettings(alice);
  const settings = roomSettings(alice);
  await settings.getByLabel('World Name').fill('');
  await expect(settings.getByRole('button', { name: 'OK' })).toBeDisabled();
  await expectReadable(alice, settings, 'World settings', 'Sound', 'The world needs a name', 'OK', 'Cancel');
  await settings.getByLabel('World Name').fill('Dusk');
  await alice.route('**/settings', route => route.abort());
  await settings.getByRole('button', { name: 'OK' }).click();
  await expect(settings.getByText('The settings could not be saved')).toBeVisible();
  await expectReadable(alice, settings, 'The settings could not be saved', 'Dusk');
});

test('every text can be read in the settings of a player who cannot change them, and beside the map', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  for (const page of [alice, bob]) await page.setViewportSize(HIGH);
  await openRoomSettings(bob);
  await expect(roomSettings(bob).getByLabel('World Name')).toBeDisabled();
  await expectReadable(bob, roomSettings(bob), 'Browser test', 'Only the game master can change the name');
  await roomSettings(bob).getByRole('button', { name: 'Close' }).click();
  await closeMenu(bob);
  // The map names who is in another zone
  await goToMoor(bob, 'Bob');
  await alice.keyboard.press('m');
  const map = alice.getByRole('dialog', { name: 'Map' });
  await expect(map.getByText('Bob')).toBeVisible();
  await expectReadable(alice, map, 'Bob', 'Close');
});

test('every text of the bots can be read, and of a refusal to add one', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await alice.setViewportSize(HIGH);
  // The worlds of the game have no bot players, so the page gets its answers from here
  await alice.route('**/api/rooms/*/bots', route => route.fulfill({
    headers: { 'Access-Control-Allow-Origin': '*' },
    ...(route.request().method() === 'GET'
      ? { json: { bots: [{ botId: 'one', playerName: 'Bot 1 (H)' }] } }
      : { status: 503, json: { success: false, error: 'No place for a bot' } }),
  }));
  await createGame(alice, 'Alice');
  const bots = (await openMenu(alice)).getByRole('region', { name: 'Bots' });
  await expectReadable(alice, bots, 'Bots:', 'Bot 1 (H)', 'Remove', 'medium', 'Add bot');
  await bots.getByRole('button', { name: 'Add bot' }).click();
  await expect(bots.getByRole('alert')).toBeVisible();
  await expectReadable(alice, bots, 'No place for a bot');
});

test('the text of each kind of button can be read while the mouse is over it and while it is pressed', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await page.setViewportSize(HIGH);
  const expectReadableUnderMouse = async (button, text) => {
    const pictureOf = () => button.evaluate(element => getComputedStyle(element).borderImageSource);
    const rest = await pictureOf();
    await button.hover();
    await expect.poll(() => button.evaluate(element => getComputedStyle(element).filter)).toMatch(/^brightness/);
    await expectReadable(page, button, text);
    await page.mouse.down();
    await expect.poll(pictureOf).not.toBe(rest);
    await expectReadable(page, button, text);
    // Let go beside it, which is no click
    await page.mouse.move(1, 1);
    await page.mouse.up();
  };
  await page.goto('/');
  await expectReadableUnderMouse(page.getByRole('button', { name: 'Create New World' }), 'Create New World');
  await expectReadableUnderMouse(page.getByRole('button', { name: 'Join Existing World' }), 'Join Existing World');
  await createGame(page, 'Alice');
  await expectReadableUnderMouse(page.getByRole('button', { name: 'Inventory (I)' }), 'Inventory (I)');
  await expectReadableUnderMouse((await openMenu(page)).getByRole('button', { name: 'Exit Game' }), 'Exit Game');
});

test('the names of the world and of the zone can be read over the brightest and over the darkest of the ground and the walls', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await createGame(page, 'Alice');
  const title = page.locator('.game-title');
  await addTools(page);
  const [darkest, brightest] = await page.evaluate(async () => {
    const { luminance, pixelsOf } = window.theme;
    const colors = new Map();
    for (const sheet of ['tiles', 'backdrop-vale', 'backdrop-crypt', 'backdrop-parish']) {
      const url = `/sprites/${sheet}.png`;
      const image = new Image();
      image.src = url;
      await image.decode();
      (await pixelsOf(url))(0, 0, image.width, image.height).filter(([, , , alpha]) => alpha)
        .forEach(([r, g, b]) => colors.set(`rgb(${r}, ${g}, ${b})`, luminance([r, g, b])));
    }
    const sorted = [...colors.keys()].sort((a, b) => colors.get(a) - colors.get(b));
    return [sorted[0], sorted.at(-1)];
  });
  expect(brightest).not.toBe(darkest);
  for (const color of [darkest, brightest]) {
    // In the place of the game, below what lies over it
    await page.evaluate((color) => {
      const behind = document.getElementById('behind') ?? Object.assign(document.createElement('div'), { id: 'behind' });
      behind.style.cssText = `position: absolute; inset: 0; background: ${color}`;
      document.querySelector('.game-canvas').after(behind);
    }, color);
    // The title has no other text over the plain colour, and the picture beside it is that colour
    await expectReadable(page, title, 'Browser test', 'The Vale');
    const beside = await page.evaluate(async (picture) => (await window.theme.pixelsOf(picture))(640, 400, 1, 1)[0], await screenshot(page));
    expect(`rgb(${beside.slice(0, 3).join(', ')})`).toBe(color);
  }
});

test('a button and a field that have the focus show it by a ring that stands out from the panel', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await page.setViewportSize(HIGH);
  // The contrast between what is right at an edge of an element and what is a little further out, at its left and its top
  const ringOf = async (element) => {
    await addTools(page);
    const { x, y, width, height } = await element.boundingBox();
    return page.evaluate(async ([picture, places]) => {
      const { contrast, pixelsOf } = window.theme;
      const pixels = await pixelsOf(picture);
      return places.map(([near, far]) => contrast(pixels(...near, 1, 1)[0], pixels(...far, 1, 1)[0]));
    }, [await screenshot(page), [
      [[x - 2, y + height / 2], [x - 6, y + height / 2]],
      [[x + width / 2, y - 2], [x + width / 2, y - 6]],
    ].map(side => side.map(place => place.map(Math.round)))]);
  };
  const expectRing = async (element, before) => {
    await before.focus();
    await expect.poll(async () => Math.max(...await ringOf(element))).toBeLessThan(1.5);
    // By the keyboard, as a click shows no ring on a button
    await before.press('Tab');
    await expect(element).toBeFocused();
    await expect.poll(async () => Math.min(...await ringOf(element))).toBeGreaterThanOrEqual(3);
  };

  await page.goto('/');
  await clickCreateNewWorld(page);
  await expectRing(page.getByLabel('Your Name'), page.getByLabel('World Name'));
  await expectRing(page.getByRole('button', { name: 'Start Game' }), page.getByLabel('Your Name'));

  await createGame(page, 'Alice');
  await openRoomSettings(page);
  await expectRing(roomSettings(page).getByLabel('World Name'), roomSettings(page).getByRole('switch', { name: 'Sound' }));
  await expectRing(roomSettings(page).getByRole('button', { name: 'OK' }), roomSettings(page).getByLabel('World Name'));
});
