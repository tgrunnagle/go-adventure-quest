import {
  closeMenu, createGame, expect, expectPlayers, expectRolls, expectShown, expectStrikes, expectZone, fillJoinForm, heroOf,
  menuOf, openMenu, openRoomSettings, roomSettings, submitJoinForm, test,
} from './game.js';
import { AT_WALL, onPage, walkTo } from './quest.js';

// The size of the window, and the view it shows of a map
const WINDOWS = [
  [[1280, 720], [800, 450]],
  [[1920, 1080], [800, 450]],
  [[1024, 768], [600, 450]],
  [[3440, 1440], [800, 335]],
];

const setWindow = (page, [width, height]) => page.setViewportSize({ width, height });

const menuButton = (page) => page.getByRole('button', { name: 'Menu (Esc)' });
const mapButton = (page) => page.getByRole('button', { name: 'Map (M)' });
const zoneMap = (page) => page.getByRole('dialog', { name: 'Map', exact: true });
const inventoryButton = (page) => page.getByRole('button', { name: 'Inventory (I)' });
const inventory = (page) => page.getByRole('dialog', { name: 'Inventory', exact: true });

// Where the canvas is in the page, how large the page is, and the view, to a game pixel
const shownIn = (page) => page.evaluate(() => {
  const { canvas, canvasSizeX, canvasSizeY } = window.gameInstance;
  const { x, y, width, height } = canvas.getBoundingClientRect();
  const { scrollWidth, scrollHeight } = document.documentElement;
  return { canvas: [x, y, width, height], page: [scrollWidth, scrollHeight], view: [canvasSizeX, canvasSizeY].map(Math.round) };
});

const expectFilled = (page, size, view) =>
  expect.poll(() => shownIn(page)).toEqual({ canvas: [0, 0, ...size], page: size, view });

// The hero of the player strikes towards the place of the page that act() clicks on
async function expectStrikesTowards(page, name, { x, y }, act = () => page.mouse.click(x, y)) {
  await expect.poll(async () => (await heroOf(page, name)).sw).toBe('');
  await expectStrikes(page, name, act);
  const hero = await heroOf(page, name);
  const at = await onPage(page, hero);
  const off = hero.dir - Math.atan2(y - at.y, x - at.x);
  expect(Math.cos(off)).toBeGreaterThan(0.99);
}

const middleOf = async (locator) => {
  const { x, y, width, height } = await locator.boundingBox();
  return { x: x + width / 2, y: y + height / 2 };
};

test('AC1.1: the canvas covers exactly the window, the page does not scroll, and the view has the shape of the window', async ({ page }) => {
  await createGame(page, 'Alice');
  for (const [size, view] of WINDOWS) {
    await setWindow(page, size);
    await expectFilled(page, size, view);
    // Also in a game that starts in such a window
    await page.reload();
    await expectPlayers(page, ['Alice']);
    await expectFilled(page, size, view);
  }
});

test('AC1.2: the game fills a window that gets smaller and larger again, with the hero in the middle and a click where the mouse is', async ({ page }) => {
  await setWindow(page, [1200, 900]);
  await createGame(page, 'Alice');
  await expectPlayers(page, ['Alice']);
  // Half a view of 600x450 and more from the edges of the map, and out of sight of the enemies
  await walkTo(page, 'Alice', 'x', 320);
  await walkTo(page, 'Alice', 'y', 250);
  for (const [width, height] of [[1200, 900], [800, 600], [1200, 900]]) {
    await setWindow(page, [width, height]);
    await expectFilled(page, [width, height], [600, 450]);
    const middle = async () => {
      const { x, y } = await onPage(page, await heroOf(page, 'Alice'));
      return Math.max(Math.abs(x - width / 2), Math.abs(y - height / 2));
    };
    await expect.poll(middle).toBeLessThan(3);
    for (const [offX, offY] of [[-150, -100], [150, 100]]) {
      await expectStrikesTowards(page, 'Alice', { x: width / 2 + offX, y: height / 2 + offY });
    }
  }
});

test('AC2.3: a player at 1920x1080 sees its health, kills and weapon, and "You died" after a death', async ({ page }) => {
  test.setTimeout(60_000);
  await setWindow(page, [1920, 1080]);
  await createGame(page, 'Alice');
  await expectPlayers(page, ['Alice']);
  await expectShown([page], 'Health: 100', 'Kills: 0', 'Weapon: Sword');
  // The skeleton outside the camp comes and kills her
  await walkTo(page, 'Alice', 'x', AT_WALL.x + 40);
  await expect.poll(async () => (await heroOf(page, 'Alice')).dead, { intervals: [100], timeout: 40_000 }).toBe(true);
  await expectShown([page], 'You died');
});

test('AC3.1: the world and the zone lie over the game, and Escape opens the menu with the rest, by which a second player joins', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const { code, password } = await createGame(alice, 'Alice');
  await expect(menuOf(alice)).toBeHidden();
  await expect(alice.getByRole('heading', { name: 'World: Browser test' })).toBeVisible();
  await expectZone(alice, 'The Vale');
  for (const text of ['World Code:', 'Password:', code, password]) await expect(alice.getByText(text)).toBeHidden();

  await alice.keyboard.press('Escape');
  const menu = menuOf(alice);
  await expect(menu).toBeVisible();
  for (const text of ['Player Name: Alice', `World Code: ${code}`, `Password: ${password}`, 'Game master: you']) {
    await expect(menu.getByText(text)).toBeVisible();
  }
  for (const name of ['Settings', 'Exit Game', 'Close']) {
    await expect(menu.getByRole('button', { name, exact: true })).toBeVisible();
  }
  await menu.getByText('Controls', { exact: true }).click();
  await expect(menu.locator('details.instructions')).toContainText('Escape');

  const bob = await newPlayerPage();
  await fillJoinForm(bob, 'Bob', { code, password });
  await submitJoinForm(bob);
  await expectPlayers(alice, ['Alice', 'Bob']);
});

test('AC3.2: the game goes on beside the open menu, and Escape, the button, Close and the inventory each close it', async ({ page }) => {
  await createGame(page, 'Alice');
  await expectPlayers(page, ['Alice']);
  await page.keyboard.press('Escape');
  await expect(menuOf(page)).toBeVisible();
  await walkTo(page, 'Alice', 'x', 300);
  await expectStrikesTowards(page, 'Alice', { x: 640, y: 500 });
  await expect(menuOf(page)).toBeVisible();

  for (const close of [
    () => page.keyboard.press('Escape'),
    () => menuButton(page).click(),
    () => menuOf(page).getByRole('button', { name: 'Close', exact: true }).click(),
  ]) {
    await expect(menuOf(page)).toBeVisible();
    await close();
    await expect(menuOf(page)).toBeHidden();
    await menuButton(page).click();
  }

  // One of the two windows is open at most, by the keys and by the buttons
  for (const [toInventory, toMenu] of [
    [() => page.keyboard.press('i'), () => page.keyboard.press('Escape')],
    [() => inventoryButton(page).click(), () => menuButton(page).click()],
  ]) {
    await toInventory();
    await expect(inventory(page)).toBeVisible();
    await expect(menuOf(page)).toBeHidden();
    await toMenu();
    await expect(menuOf(page)).toBeVisible();
    await expect(inventory(page)).toHaveCount(0);
  }
});

test('the map is below the buttons of the corner, and stays open beside the menu and the inventory, which lie over it', async ({ page }) => {
  await createGame(page, 'Alice');
  await mapButton(page).click();
  for (const size of [[1280, 720], [800, 600]]) {
    await setWindow(page, size);
    await expectFilled(page, size, size[0] === 800 ? [600, 450] : [800, 450]);
    // The map gets its size in the next frame
    await expect.poll(async () => {
      const [map, button] = [await zoneMap(page).boundingBox(), await inventoryButton(page).boundingBox()];
      return map.y >= button.y + button.height && map.y + map.height <= size[1];
    }).toBe(true);
    await expect(zoneMap(page).getByRole('button', { name: 'Close' })).toBeInViewport({ ratio: 1 });
  }
  // One so narrow that the corner has more rows, which reach the map
  await setWindow(page, [400, 600]);

  await menuButton(page).click();
  await expect(menuOf(page)).toBeVisible();
  await menuOf(page).getByRole('button', { name: 'Close', exact: true }).click();
  await inventoryButton(page).click();
  await inventory(page).getByRole('button', { name: 'Close', exact: true }).click();
  await expect(inventory(page)).toHaveCount(0);
  await expect(zoneMap(page)).toBeVisible();
  await mapButton(page).click();
  await expect(zoneMap(page)).toHaveCount(0);
});

test('AC3.3: Escape in "World settings" closes that window alone and drops its draft', async ({ page }) => {
  await createGame(page, 'Alice');
  await openRoomSettings(page);
  await roomSettings(page).getByLabel('World Name').fill('Dropped');
  await page.keyboard.press('Escape');
  await expect(roomSettings(page)).toHaveCount(0);
  await expect(menuOf(page)).toBeVisible();
  await expect(page.getByRole('heading', { name: 'World: Browser test' })).toBeVisible();
  await openRoomSettings(page);
  await expect(roomSettings(page).getByLabel('World Name')).toHaveValue('Browser test');
  await page.keyboard.press('Escape');
  await expect(roomSettings(page)).toHaveCount(0);

  // The next Escape is the menu's again
  await expect(menuOf(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(menuOf(page)).toBeHidden();
});

test('AC3.6: in a window of 1024x576 every button of a full menu can be reached by scrolling in it', async ({ page }) => {
  const size = [1024, 576];
  await setWindow(page, size);
  // No game has bot players for now, so the list is staged
  const bots = Array.from({ length: 10 }, (_, i) => ({ botId: `bot_${i}`, playerName: `Bot ${i} (M)` }));
  await page.route(/\/api\/rooms\/[^/]+\/bots$/, route => route.fulfill({
    json: { success: true, bots }, headers: { 'Access-Control-Allow-Origin': '*' },
  }));
  await createGame(page, 'Alice');
  const menu = await openMenu(page);
  await expect(menu.getByRole('listitem')).toHaveCount(10);
  await menu.getByText('Controls', { exact: true }).click();
  await expect(menu.locator('details.instructions')).toHaveAttribute('open', '');

  const box = await menu.boundingBox();
  expect(box.y).toBeGreaterThanOrEqual(0);
  expect(box.y + box.height).toBeLessThanOrEqual(size[1]);
  const buttons = await menu.getByRole('button').all();
  // Settings, those of the 10 bots, "Add bot", "Exit Game" and "Close"
  expect(buttons).toHaveLength(14);
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  for (const button of buttons) {
    // By the wheel, as a player does it
    await expect(async () => {
      const { y, height } = await button.boundingBox();
      if (y >= box.y && y + height <= box.y + box.height) return;
      await page.mouse.wheel(0, y < box.y ? -60 : 60);
      throw new Error('not in sight yet');
    }).toPass({ intervals: [30], timeout: 10_000 });
    // Nothing lies over it
    await button.click({ trial: true });
  }
  await expectFilled(page, size, [800, 450]);
  expect(await page.evaluate(() => window.scrollY)).toBe(0);
});

test('the next page of a game that was left with the Back button begins without a window', async ({ page }) => {
  await createGame(page, 'Alice');
  await openMenu(page);
  await page.goBack();
  await expect(page).toHaveURL('/');
  await page.goForward();
  await expect(menuButton(page)).toBeVisible();
  await expectPlayers(page, ['Alice']);
  await expect(menuOf(page)).toBeHidden();
});

test('an inventory that is higher than the window scrolls inside itself, and its texts are not bold', async ({ page }) => {
  await createGame(page, 'Alice');
  await inventoryButton(page).click();
  await expect(inventory(page).getByText('Sword')).toHaveCSS('font-weight', '400');
  const size = [1024, 150];
  await setWindow(page, size);
  const box = await inventory(page).boundingBox();
  expect(box.y).toBeGreaterThanOrEqual(0);
  expect(box.y + box.height).toBeLessThanOrEqual(size[1]);
  const close = inventory(page).getByRole('button', { name: 'Close', exact: true });
  await expect(close).not.toBeInViewport({ ratio: 1 });
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.wheel(0, 1000);
  await expect(close).toBeInViewport({ ratio: 1 });
  await close.click();
  await expect(inventory(page)).toHaveCount(0);
});

test('AC4.1: a click on the buttons of the overlay and in the menu is no attack, and one on the name of the world is', async ({ page }) => {
  const clicks = [];
  page.on('websocket', socket => socket.on('framesent', ({ payload }) => {
    const { type } = JSON.parse(payload);
    if (type === 'Click') clicks.push(type);
  }));
  await createGame(page, 'Alice');
  await expectPlayers(page, ['Alice']);
  const { mst } = await heroOf(page, 'Alice');
  await page.evaluate(() => {
    window.leastStamina = Infinity;
    const look = () => {
      const { gameObjects, currentPlayerObjectId } = window.gameInstance.gameStateManager;
      window.leastStamina = Math.min(window.leastStamina, gameObjects[currentPlayerObjectId]?.serverState.st ?? Infinity);
      requestAnimationFrame(look);
    };
    look();
  });
  await inventoryButton(page).click();
  await expect(inventory(page)).toBeVisible();
  await menuButton(page).click();
  const menu = menuOf(page);
  await expect(menu).toBeVisible();
  await menu.getByRole('heading', { name: 'Menu' }).click();
  await menu.getByText('Player Name: Alice').click();
  await menu.getByText('Controls', { exact: true }).click();
  await menu.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(menu).toBeHidden();
  // That no attack follows has no sign to wait for
  await page.waitForTimeout(500);
  expect(clicks).toEqual([]);
  expect(await page.evaluate(() => window.leastStamina)).toBe(mst);

  await expectStrikesTowards(page, 'Alice', await middleOf(page.getByRole('heading', { name: 'World: Browser test' })));
  expect(clicks).toHaveLength(1);
  await expect.poll(() => page.evaluate(() => window.leastStamina)).toBeLessThan(mst);
});

test('AC4.3: after a click on a button of the overlay Space rolls and does not press it again', async ({ page }) => {
  await createGame(page, 'Alice');
  await expectPlayers(page, ['Alice']);
  const roll = async () => {
    await expect.poll(async () => {
      const { act, st, mst } = await heroOf(page, 'Alice');
      return act === '' && st === mst;
    }).toBe(true);
    await expectRolls(page, 'Alice', () => page.keyboard.press('Space'));
  };

  await mapButton(page).click();
  await expect(zoneMap(page)).toBeVisible();
  await roll();
  await expect(zoneMap(page)).toBeVisible();
  await zoneMap(page).getByRole('button', { name: 'Close' }).click();
  await roll();
  await expect(zoneMap(page)).toHaveCount(0);

  await inventoryButton(page).click();
  await expect(inventory(page)).toBeVisible();
  await roll();
  await expect(inventory(page)).toBeVisible();

  await menuButton(page).click();
  const menu = menuOf(page);
  await expect(menu).toBeVisible();
  await roll();
  await expect(menu).toBeVisible();

  await menu.getByText('Controls', { exact: true }).click();
  const controls = menu.locator('details.instructions');
  await expect(controls).toHaveAttribute('open', '');
  await roll();
  await expect(controls).toHaveAttribute('open', '');

  await closeMenu(page);
  await roll();
  await expect(menu).toBeHidden();
});
