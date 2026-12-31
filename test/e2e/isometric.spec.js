import { expect, heroOf, startTwoPlayerGame, test } from './game.js';
import { drawnPlayers, enemyOf, holdKeys, letGo, onPage, runAlong, SKELETON, strikeInReach, walkTo } from './quest.js';

// Test of #90: the game is seen from an angle, with walls that stand up. This is its main path. The unit tests of the page
// have the rest: isometric.test.mjs the projection, the order and the walls, and input.test.mjs all keys and the pointer

// How solid the cells of walls are that cover a hero: those that share a part of the screen with it and are nearer to the viewer
const wallsBefore = (page, name) => page.evaluate((name) => {
  const { gameObjects, walls } = window.gameInstance.gameStateManager;
  const hero = Object.values(gameObjects).find(({ serverState }) => serverState.name === name);
  const [box, { x, y }] = [hero.bodyBox(performance.now()), hero.place(performance.now())];
  return [...new Set(walls.pieces.filter(piece => piece.depth > x + y && piece.covers(box)).map(({ alpha }) => alpha))];
}, name);

test('AC1.1, AC2.1, AC2.2 and AC3.1: a hero walks, hides behind a wall and strikes on a slanted ground', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const alicesPlace = async (page) => {
    const { x, y } = await heroOf(page, 'Alice');
    return onPage(page, { x, y });
  };
  // Bob stands, so his page shows where she goes on the screen: A leads her to the left. She begins far from the walls of the
  // camp, and ends at the same place of the ground on both pages
  await runAlong(alice, 'Alice', [{ x: 250, y: 190 }]);
  await expect.poll(async () => {
    const { dx, dy } = await heroOf(bob, 'Alice');
    return [dx, dy];
  }).toEqual([0, 0]);
  const start = await alicesPlace(bob);
  let way;
  await holdKeys(alice, 'a');
  await expect.poll(async () => {
    const at = await alicesPlace(bob);
    way = { x: at.x - start.x, y: at.y - start.y };
    return Math.hypot(way.x, way.y);
  }, { intervals: [30] }).toBeGreaterThan(50);
  await letGo(alice);
  expect(-way.x / Math.hypot(way.x, way.y)).toBeGreaterThan(0.97);
  await expect.poll(async () => {
    const [here, there] = [await heroOf(alice, 'Alice'), await heroOf(bob, 'Alice')];
    return here.dx === 0 && here.dy === 0 && Math.hypot(here.x - there.x, here.y - there.y) < 1;
  }).toBe(true);
  const { width, height } = alice.viewportSize();
  await expect.poll(async () => {
    const { x, y } = await alicesPlace(alice);
    return Math.hypot(x - width / 2, y - height / 2);
  }).toBeLessThan(3);

  // North of the south wall of the camp, which covers her. Both see her through it
  await runAlong(alice, 'Alice', [{ x: 150, y: 300 }]);
  for (const page of [alice, bob]) {
    await expect.poll(() => wallsBefore(page, 'Alice')).toEqual([0.35]);
    await expect.poll(() => drawnPlayers(page)).toEqual(['Alice', 'Bob']);
  }

  // The mouse points at the body of the skeleton on her page, and Bob sees it hurt
  await runAlong(alice, 'Alice', [{ x: 300, y: 200 }]);
  await walkTo(alice, 'Alice', 'x', 440);
  const { mh } = await enemyOf(alice, SKELETON);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    return (await enemyOf(bob, SKELETON)).h;
  }, { intervals: [100], timeout: 15_000 }).toBeLessThan(mh);
});
