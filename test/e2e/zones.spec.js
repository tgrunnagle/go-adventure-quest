import {
  closeRoomSettings, expect, expectPlayerMoves, expectPlayers, expectZone, heroOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { goToMoor, goToVale, onPage } from './quest.js';

// Tests of #64: heroes walk between the Vale, where a world starts, and the Moor, in its west

const VALE = { x: 2000, y: 1500 };
const MOOR = { x: 2400, y: 1800 };

const roomIdOf = (page) => new URL(page.url()).searchParams.get('roomId');

// The hero is in the middle of the window, also at the edge of a map, and the page knows how large the map is
const expectInMiddle = (page, name, world) => expect.poll(async () => {
  const hero = await heroOf(page, name);
  if (!hero) return null;
  const [{ x, y }, { width, height }] = [await onPage(page, hero), page.viewportSize()];
  return {
    isInMiddle: Math.hypot(x - width / 2, y - height / 2) < 3,
    world: await page.evaluate(() => {
      const { worldSizeX, worldSizeY } = window.gameInstance.gameStateManager;
      return { x: worldSizeX, y: worldSizeY };
    }),
  };
}).toEqual({ isInMiddle: true, world });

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
