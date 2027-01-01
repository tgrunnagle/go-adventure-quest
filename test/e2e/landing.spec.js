import {
  expect, expectInGame, expectPlayers, expectZone, fillCreateForm, joinGame, openCreateForm, roomOf, test,
} from './game.js';
import { expectReadable, screenshot } from './theme.js';

const SIZES = [[1280, 720], [1920, 1080], [1024, 576], [3440, 1440], [390, 844]];

const button = (page, name) => page.getByRole('button', { name, exact: true });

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
      return { scale, wrong, size: [screen.width, screen.height] };
    }, await screenshot(page));
    expect(shown.size).toEqual([width, height]);
    expect(shown.scale).toBeGreaterThanOrEqual(1);
    expect(Number.isInteger(shown.scale)).toBe(true);
    expect(shown.wrong).toBe(0);
  });
}

// The last one is so low that the moon may be behind the title
for (const [width, height] of [...SIZES, [844, 390]]) {
  test(`AC1.3 of #89: the title and every text on the picture can be read at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.goto('/');
    await expect(button(page, 'Join Existing World')).toBeVisible();
    await expectReadable(page, page.locator('.landing-page'), 'Adventure Quest', 'Create New World', 'Join Existing World');
  });
}

test('AC1.9 of #64: the lobby shows no map, and a new world starts in the Vale for who creates it and who joins', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const asked = [];
  alice.on('request', request => asked.push(new URL(request.url()).pathname));
  await openCreateForm(alice);
  const form = alice.locator('form');
  await expect(form.getByRole('textbox')).toHaveCount(2);
  await expect(form.getByRole('combobox')).toHaveCount(0);
  await expect(form.getByRole('checkbox')).toHaveCount(0);
  await expect(form.getByRole('button')).toHaveText(['Start Game']);
  await expect(alice.getByRole('img')).toHaveCount(0);
  await expect(alice.locator('body')).not.toContainText(/\b(map|vale|moor|arena|ruins)\b/i);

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
