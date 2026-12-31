import {
  clickCreateNewWorld, closeMenu, createGame, expect, exitGame, fillCreateForm, menuOf, openCreateForm, openMenu,
  openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { goToMoor } from './quest.js';

// A window this high shows all of each panel, without scrolling
const HIGH = { width: 1280, height: 1800 };

// What the page has to compare pixels
const addTools = (page) => page.evaluate(() => {
  const luminance = ([r, g, b]) => {
    const [red, green, blue] = [r, g, b].map(part => part / 255).map(part => (part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4));
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  };
  window.theme = {
    luminance,
    // As WCAG 2 has it, from 1 to 21
    contrast: (a, b) => {
      const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y);
      return (high + 0.05) / (low + 0.05);
    },
    pixelsOf: async (url) => {
      const image = new Image();
      image.src = url;
      await image.decode();
      const canvas = Object.assign(document.createElement('canvas'), { width: image.width, height: image.height });
      const ctx = canvas.getContext('2d');
      ctx.drawImage(image, 0, 0);
      return (x, y, width, height) => {
        const { data } = ctx.getImageData(x, y, width, height);
        return Array.from({ length: data.length / 4 }, (_, i) => [...data.subarray(4 * i, 4 * i + 4)]);
      };
    },
  };
});
const screenshot = async (page) => `data:image/png;base64,${(await page.screenshot({ animations: 'disabled' })).toString('base64')}`;

// Each text that shows in a part of the page, with its lowest contrast to a pixel behind it, as {text, contrast}: also what
// is in a field, and the placeholder of an empty one. The pixels are those of the page without its texts
async function textsIn(page, part) {
  await addTools(page);
  await part.evaluate((root) => {
    const texts = [];
    const add = (element, text, rects, color) => {
      let opacity = 1;
      for (let at = element; at; at = at.parentElement) opacity *= getComputedStyle(at).opacity;
      const [r, g, b, alpha = 1] = color.match(/[\d.]+/g).map(Number);
      for (const { left, top, width, height } of rects) {
        if (width >= 1 && height >= 1) texts.push({ text, color: [r, g, b], alpha: alpha * opacity, rect: [left, top, width, height].map(Math.round) });
      }
    };
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const { currentNode: node } = walker;
      const element = node.parentElement;
      if (!node.data.trim() || !element.checkVisibility({ visibilityProperty: true }) || element.closest('option')) continue;
      const range = document.createRange();
      range.selectNodeContents(node);
      add(element, node.data.trim(), range.getClientRects(), getComputedStyle(element).color);
    }
    for (const field of root.querySelectorAll('input:not([type=checkbox]), select')) {
      if (!field.checkVisibility()) continue;
      const { left, top, width, height } = field.getBoundingClientRect();
      const border = parseFloat(getComputedStyle(field).borderLeftWidth);
      const inside = { left: left + border, top: top + border, width: width - 2 * border, height: height - 2 * border };
      const { color } = getComputedStyle(field, field.value ? null : '::placeholder');
      add(field, field.value || field.placeholder, [inside], color);
    }
    window.theme.texts = texts;
    const hidden = document.createElement('style');
    hidden.id = 'without-texts';
    hidden.textContent = '*, ::placeholder { color: transparent !important; text-shadow: none !important; caret-color: transparent !important; }';
    document.head.append(hidden);
  });
  const picture = await screenshot(page);
  return page.evaluate(async (picture) => {
    document.getElementById('without-texts').remove();
    const { contrast, pixelsOf, texts } = window.theme;
    const pixels = await pixelsOf(picture);
    return texts.map(({ text, color, alpha, rect }) => ({
      text,
      contrast: Math.min(...pixels(...rect).map(behind => contrast(behind, color.map((part, i) => part * alpha + behind[i] * (1 - alpha))))),
    }));
  }, picture);
}

// All texts of a part of the page can be read, and some that have to be there are. It looks again when they cannot: on a busy
// machine the browser first paints a panel without its picture
async function expectReadable(page, part, ...some) {
  await expect(async () => {
    const texts = await textsIn(page, part);
    for (const text of some) expect(texts.map(({ text }) => text)).toContain(text);
    expect(texts.filter(({ contrast }) => !(contrast >= 4.5))).toEqual([]);
  }).toPass({ timeout: 5000 });
}

test('every text of the lobby can be read, also a hint, an error and what cannot be used', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await page.setViewportSize(HIGH);
  const cards = page.locator('.landing-content');
  await openCreateForm(page);
  await expectReadable(page, cards, 'Create World', 'Your Name', 'Enter world name', 'Enter your name', 'Start Game', 'Join Existing World');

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

  await page.getByRole('button', { name: 'Join Existing World' }).click();
  await expectReadable(page, cards, 'Enter world code', 'Enter world password', 'Join World');

  // With a world to play again
  await createGame(page, 'Alice');
  await exitGame(page);
  await expect(page.getByText('Your Worlds')).toBeVisible();
  await expectReadable(page, cards, 'Your Worlds', 'Browser test', 'Remove');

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
  await expectReadable(alice, hero, 'Hero', '+0% melee damage', '+1', 'Take back all points');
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

test('the names of the world and of the zone can be read over the brightest and over the darkest of the ground and the walls', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await createGame(page, 'Alice');
  const title = page.locator('.game-title');
  await addTools(page);
  const [darkest, brightest] = await page.evaluate(async () => {
    const { luminance, pixelsOf } = window.theme;
    const colors = new Map();
    for (const sheet of ['tiles', 'backdrop-vale', 'backdrop-crypt']) {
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
