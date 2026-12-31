import {
  closeRoomSettings, expect, expectPlayerMoves, expectPlayers, expectZone, heroOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { goToMoor, goToVale } from './quest.js';

// Tests of #64: heroes walk between the Vale, where a world starts, and the Moor, in its west

const VALE = { x: 2000, y: 1500 };
const MOOR = { x: 2400, y: 1800 };
// The view: what a window of the shape 16:9 shows of a map
const SCREEN = { x: 800, y: 450 };

const roomIdOf = (page) => new URL(page.url()).searchParams.get('roomId');

// What the page shows of the map, and how large the map is
const view = (page) => page.evaluate(() => {
  const { camera: { x, y }, worldSizeX, worldSizeY } = window.gameInstance.gameStateManager;
  return { x, y, world: { x: worldSizeX, y: worldSizeY } };
});

// The view has the hero in its middle, except near an edge of the map, where it stops. At is the corner of the view
// that the test wants, on the axes it names
async function expectView(page, name, world, at = {}) {
  await expect.poll(async () => {
    const [hero, shown] = [await heroOf(page, name), await view(page)];
    const offBy = (axis) => Math.abs(shown[axis] - Math.max(0, Math.min(hero[axis] - SCREEN[axis] / 2, world[axis] - SCREEN[axis])));
    return { follows: offBy('x') <= 2 && offBy('y') <= 2, world: shown.world, ...Object.fromEntries(Object.keys(at).map(axis => [axis, shown[axis]])) };
  }).toEqual({ follows: true, world, ...at });
}

test('AC1.1: two players go to the Moor one after the other, see each other move there, and one that goes back is gone', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const vale = roomIdOf(alice);
  await expectZone(alice, 'The Vale');
  await goToMoor(alice, 'Alice');
  // The view stops at the right edge, where she arrives
  await expectView(alice, 'Alice', MOOR, { x: MOOR.x - SCREEN.x });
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
  await expectView(alice, 'Alice', VALE, { x: 0 });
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
