import {
  continueButton, createGame, expect, expectInGame, expectPlayers, expectZone, fillCreateForm, joinGame, openCreateForm,
  openLobbyWith, roomOf, storedWorld, test,
} from './game.js';
import { expectReadable, screenshot } from './theme.js';

const SIZES = [[1280, 720], [1920, 1080], [1024, 576], [3440, 1440], [390, 844]];

const button = (page, name) => page.getByRole('button', { name, exact: true });
const worlds = (count) => JSON.stringify(Array.from({ length: count }, (_, i) => storedWorld(i + 1)));

for (const [width, height] of SIZES) {
  test(`AC1.1 of #89: the picture covers a window of ${width}x${height}, in whole screen pixels per art pixel`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.goto('/');
    await expect(button(page, 'Create New World')).toBeVisible();
    await page.addStyleTag({ content: '.landing-page > * { visibility: hidden; }' });
    const shown = await page.evaluate(async (picture) => {
      const load = async (url) => {
        const image = new Image();
        image.src = url;
        await image.decode();
        const canvas = Object.assign(document.createElement('canvas'), { width: image.width, height: image.height });
        const ctx = canvas.getContext('2d');
        ctx.drawImage(image, 0, 0);
        return ctx.getImageData(0, 0, image.width, image.height);
      };
      const { backgroundImage, backgroundPosition, backgroundSize } = getComputedStyle(document.querySelector('.landing-page'), '::before');
      const art = await load(backgroundImage.match(/url\("(.+)"\)/)[1]);
      const screen = await load(picture);
      const [left, top] = backgroundPosition.split(' ').map(parseFloat);
      const scale = parseFloat(backgroundSize) / art.width;
      // Each screen pixel has the colour of the art pixel that lies there
      let wrong = 0;
      for (let y = 0; y < screen.height; y++) {
        for (let x = 0; x < screen.width; x++) {
          const [artX, artY] = [Math.floor((x - left) / scale), Math.floor((y - top) / scale)];
          const from = 4 * (artY * art.width + artX);
          const at = 4 * (y * screen.width + x);
          const isInside = artX >= 0 && artY >= 0 && artX < art.width && artY < art.height;
          if (!isInside || [0, 1, 2].some(i => art.data[from + i] !== screen.data[at + i])) wrong += 1;
        }
      }
      // The traveller is around column 510, and stands above row 298
      const traveller = { x: left + 510 * scale, feet: top + 298 * scale };
      return { scale, traveller, wrong, size: [screen.width, screen.height] };
    }, await screenshot(page));
    expect(shown.size).toEqual([width, height]);
    expect(shown.scale).toBeGreaterThanOrEqual(1);
    expect(Number.isInteger(shown.scale)).toBe(true);
    expect(shown.wrong).toBe(0);
    expect(shown.traveller.x).toBeGreaterThan(0);
    expect(shown.traveller.x).toBeLessThan(width);
    expect(shown.traveller.feet).toBeGreaterThan(0);
    expect(shown.traveller.feet).toBeLessThanOrEqual(height);
  });
}

// In the last ones the moon is behind the title
for (const [width, height] of [...SIZES, [1366, 657], [1536, 730], [1440, 760], [844, 390]]) {
  test(`AC1.3 of #89: the title and every text on the picture can be read at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.goto('/');
    await expect(button(page, 'Join Existing World')).toBeVisible();
    await expectReadable(page, page.locator('.landing-page'), 'Adventure Quest', 'Create New World', 'Join Existing World');
  });
}

const pageScrolls = (page) => page.evaluate(() => {
  const { clientHeight, clientWidth, scrollHeight, scrollWidth } = document.documentElement;
  return { down: scrollHeight > clientHeight, aside: scrollWidth > clientWidth };
});

for (const [width, height] of SIZES) {
  test(`AC1.2 of #89: the title and the menu at ${width}x${height} with 0 and with 20 worlds`, async ({ page }) => {
    const isLarge = width >= 1280 && height >= 720;
    await page.setViewportSize({ width, height });
    const title = page.getByRole('heading', { name: 'Adventure Quest' });
    for (const count of [0, 20]) {
      await openLobbyWith(page, worlds(count));
      const list = page.getByRole('list');
      await expect(list.getByRole('listitem')).toHaveCount(count);
      const parts = [
        title, ...(count ? [continueButton(page), page.getByRole('region', { name: 'Your Worlds' })] : []),
        button(page, 'Create New World'), button(page, 'Join Existing World'),
      ];
      if (isLarge) {
        expect(await pageScrolls(page)).toEqual({ down: false, aside: false });
        for (const part of parts) await expect(part).toBeInViewport({ ratio: 1 });
      } else {
        expect((await pageScrolls(page)).aside).toBe(false);
        for (const part of parts) {
          await part.scrollIntoViewIfNeeded();
          // Not 1, as the place after the scrolling may be a part of a pixel off
          await expect(part).toBeInViewport({ ratio: 0.99 });
        }
      }
      if (count) {
        expect(await list.evaluate(({ clientHeight, scrollHeight }) => scrollHeight > clientHeight && clientHeight > 100)).toBe(true);
        const last = button(page, 'Play World 1.');
        await last.scrollIntoViewIfNeeded();
        await expect(last).toBeInViewport({ ratio: 0.99 });
      }
    }
    if (height === 576) expect((await pageScrolls(page)).down).toBe(true);
  });
}

test('with a large default font the page scrolls, and the list keeps room for its worlds', async ({ playwright, baseURL }) => {
  const browser = await playwright.chromium.launch({ args: ['--blink-settings=defaultFontSize=24'] });
  try {
    const page = await browser.newPage({ baseURL, viewport: { width: 1280, height: 720 } });
    await openLobbyWith(page, worlds(20));
    expect(await page.evaluate(() => getComputedStyle(document.documentElement).fontSize)).toBe('24px');
    expect((await page.getByRole('list').boundingBox()).height).toBeGreaterThan(100);
    expect(await pageScrolls(page)).toEqual({ down: true, aside: false });
  } finally {
    await browser.close();
  }
});

test('AC2.2 of #89: a new browser has only the two forms, in which a player creates a world and another one joins it', async ({ newPlayerPage }) => {
  const [alice, bob] = [await newPlayerPage(), await newPlayerPage()];
  for (const page of [alice, bob]) {
    await page.goto('/');
    await expect(page.getByRole('button')).toHaveText(['Create New World', 'Join Existing World']);
    await expect(page.getByRole('region', { name: 'Your Worlds' })).toHaveCount(0);
  }
  const { code, password } = await createGame(alice, 'Alice');
  await button(bob, 'Join Existing World').click();
  await bob.getByLabel('World Code').fill(code);
  await bob.getByLabel('World Password').fill(password);
  await bob.getByLabel('Your Name').fill('Bob');
  await bob.getByLabel('Your Name').press('Enter');
  await expectInGame(bob, 'Bob');
  for (const page of [alice, bob]) await expectPlayers(page, ['Alice', 'Bob']);
});

test('AC2.4 of #89: with the keyboard only, Back and Escape lead to the menu, and the forms keep their texts', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await page.goto('/');
  const [create, join] = [button(page, 'Create New World'), button(page, 'Join Existing World')];
  await expect(create).toBeVisible();
  await page.keyboard.press('Tab');
  await expect(create).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByLabel('World Name')).toBeFocused();
  await expect(create).toHaveCount(0);
  await expect(join).toHaveCount(0);
  await page.keyboard.type('Dusk');
  await page.keyboard.press('Tab');
  await page.keyboard.type('Alice');
  await page.keyboard.press('Escape');
  await expect(create).toBeFocused();
  await expect(page.locator('form')).toHaveCount(0);

  await page.keyboard.press('Tab');
  await expect(join).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByLabel('World Code')).toBeFocused();
  await page.keyboard.type('CODE');
  await page.keyboard.press('Tab');
  await page.keyboard.type('PASSWORD');
  for (let i = 0; i < 3; i++) await page.keyboard.press('Tab');
  await expect(button(page, 'Back')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(join).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByLabel('World Code')).toHaveValue('CODE');
  await expect(page.getByLabel('World Password')).toHaveValue('PASSWORD');
  await page.keyboard.press('Escape');
  await expect(join).toBeFocused();

  await page.keyboard.press('Shift+Tab');
  await page.keyboard.press('Enter');
  await expect(page.getByLabel('World Name')).toBeFocused();
  await expect(page.getByLabel('World Name')).toHaveValue('Dusk');
  await expect(page.getByLabel('Your Name')).toHaveValue('Alice');
  await page.keyboard.press('Enter');
  await expectInGame(page, 'Alice');
  await expect(page.getByRole('heading', { name: 'World: Dusk' })).toBeVisible();
});

test('AC1.9 of #64: the lobby shows no map, and a new world starts in the Vale for who creates it and who joins', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const asked = [];
  alice.on('request', request => asked.push(new URL(request.url()).pathname));
  const expectNoMap = () => expect(alice.locator('body')).not.toContainText(/\b(map|vale|moor|arena|ruins|crypt|parish)\b/i);
  await alice.goto('/');
  await expect(button(alice, 'Create New World')).toBeVisible();
  await expectNoMap();
  await openCreateForm(alice);
  const form = alice.locator('form');
  await expect(form.getByRole('textbox')).toHaveCount(2);
  await expect(form.getByRole('combobox')).toHaveCount(0);
  await expect(form.getByRole('checkbox')).toHaveCount(0);
  await expect(form.getByRole('button')).toHaveText(['Start Game']);
  await expect(alice.getByRole('img')).toHaveCount(0);
  await expectNoMap();

  await fillCreateForm(alice, 'Alice');
  const request = alice.waitForRequest(request => request.method() === 'POST' && request.url().endsWith('/api/createGame'));
  await alice.getByRole('button', { name: 'Start Game' }).click();
  expect((await request).postDataJSON()).toEqual({ playerName: 'Alice', roomName: 'Browser test' });
  await expectInGame(alice, 'Alice');
  expect(asked.filter(path => path.startsWith('/api/'))).toEqual(expect.not.arrayContaining(['/api/maps']));

  const bob = await joinGame(newPlayerPage, 'Bob', await roomOf(alice));
  for (const page of [alice, bob]) {
    await expectZone(page, 'The Vale');
    await expectPlayers(page, ['Alice', 'Bob']);
  }
});
