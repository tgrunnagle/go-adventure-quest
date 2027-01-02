import {
  closeRoomSettings, createGame, expect, expectPlayerMoves, expectPlayers, expectZone, heroOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { expectInMiddle, goFromParish, goToMoor, goToParish, goToVale } from './quest.js';
import { addTools, screenshot } from './theme.js';

// Tests of #64: heroes walk between the Vale, where a world starts, and the Moor, in its west. And of #127: between the
// Parish and the Crypt

const VALE = { x: 2000, y: 1500 };
const MOOR = { x: 2400, y: 1800 };
const CRYPT = { x: 2560, y: 2060 };
const PARISH = { x: 2400, y: 1800 };

const roomIdOf = (page) => new URL(page.url()).searchParams.get('roomId');

test('AC1.1: two players go to the Moor one after the other, see each other move there, and one that goes back is gone', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const vale = roomIdOf(alice);
  await expectZone(alice, 'The Vale');
  await goToMoor(alice, 'Alice');
  // 130 px from the east edge
  await expectInMiddle(alice, 'Alice', MOOR);
  await expectPlayers(alice, ['Alice']);
  await expectPlayers(bob, ['Bob']);
  expect(roomIdOf(alice)).not.toBe(vale);
  expect(roomIdOf(bob)).toBe(vale);

  await goToMoor(bob, 'Bob');
  expect(roomIdOf(bob)).toBe(roomIdOf(alice));
  for (const page of [alice, bob]) await expectPlayers(page, ['Alice', 'Bob']);
  for (const [page, name, other] of [[alice, 'Alice', bob], [bob, 'Bob', alice]]) {
    await expectPlayerMoves(page, name, other);
    await expect.poll(async () => {
      const [here, there] = [await heroOf(page, name), await heroOf(other, name)];
      return Math.hypot(here.x - there.x, here.y - there.y);
    }).toBeLessThan(1);
  }

  await goToVale(alice, 'Alice');
  expect(roomIdOf(alice)).toBe(vale);
  await expectInMiddle(alice, 'Alice', VALE);
  await expectPlayers(alice, ['Alice']);
  await expectPlayers(bob, ['Bob']);
  await expectPlayerMoves(bob, 'Bob');
});

test('AC2.8: a rename in the Vale is on the page of a player in the Moor', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await goToMoor(bob, 'Bob');
  await openRoomSettings(alice);
  await roomSettings(alice).getByLabel('World Name').fill('Two zones');
  await closeRoomSettings(alice, 'OK');
  for (const page of [alice, bob]) await expect(page.getByRole('heading', { name: 'World: Two zones' })).toBeVisible();
  await expectZone(bob, 'The Moor');
});

// The theme whose ground most of the page is drawn with, of those whose picture has colours that no other one has
const groundOn = async (page) => {
  await addTools(page);
  return page.evaluate(async (picture) => {
    const colorsOf = async (url, ...rect) => (await window.theme.pixelsOf(url))(...rect).filter(([, , , alpha]) => alpha === 255).map(color => color.join());
    const grounds = {};
    for (const theme of ['vale', 'crypt', 'parish']) grounds[theme] = new Set(await colorsOf(`/sprites/backdrop-${theme}.png`, 0, 0, 560, 280));
    const shown = await colorsOf(picture, 0, 0, window.innerWidth, window.innerHeight);
    const counts = Object.entries(grounds).map(([theme, colors]) => {
      const others = Object.entries(grounds).filter(([name]) => name !== theme).map(([, other]) => other);
      return [theme, shown.filter(color => colors.has(color) && !others.some(other => other.has(color))).length];
    });
    const [[most, count]] = counts.sort(([, a], [, b]) => b - a);
    return count > shown.length / 20 ? most : null;
  }, await screenshot(page));
};

test('AC1.1 of #127: a player who begins in the Parish walks into the Crypt and back, and each zone has its name and its look', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await createGame(page, 'Alice', 'parish');
  const parish = roomIdOf(page);
  await expectZone(page, 'The Drowned Parish');
  await expectInMiddle(page, 'Alice', PARISH);
  await expect.poll(() => groundOn(page)).toBe('parish');

  await goFromParish(page, 'Alice');
  expect(roomIdOf(page)).not.toBe(parish);
  await expectInMiddle(page, 'Alice', CRYPT);
  await expect.poll(() => groundOn(page)).toBe('crypt');

  await goToParish(page, 'Alice');
  expect(roomIdOf(page)).toBe(parish);
  await expectInMiddle(page, 'Alice', PARISH);
  await expect.poll(() => groundOn(page)).toBe('parish');
});
