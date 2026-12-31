import { expect, heroOf, startTwoPlayerGame, test } from './game.js';
import { drawnPlayers, enemyOf, holdKeys, letGo, onPage, runAlong, SKELETON, strikeInReach, walkTo } from './quest.js';

// Test of #90: the game is seen from an angle, with walls that stand up. The details are in the unit tests of the page:
// isometric.test.mjs has the projection, the order and the walls, and input.test.mjs the keys and the pointer

// How solid the cells of walls are that share a part of the screen with a hero: those that are nearer to the viewer, which
// cover it, and those behind it
const wallsAt = (page, name) => page.evaluate((name) => {
  const { gameObjects, walls } = window.gameInstance.gameStateManager;
  const hero = Object.values(gameObjects).find(({ serverState }) => serverState.name === name);
  const [box, { x, y }] = [hero.bodyBox(performance.now()), hero.place(performance.now())];
  const cells = walls.pieces.filter(piece => piece.covers(box));
  const alphas = (some) => [...new Set(some.map(({ alpha }) => alpha))];
  return { inFront: alphas(cells.filter(({ depth }) => depth > x + y)), behind: alphas(cells.filter(({ depth }) => depth <= x + y)) };
}, name);

const middleOf = (page) => {
  const { width, height } = page.viewportSize();
  return { x: width / 2, y: height / 2 };
};

test('AC1.1, AC2.1, AC2.2 and AC3.1: a hero walks, hides behind a wall and strikes on a slanted ground', async ({ newPlayerPage }) => {
  // It takes about 10 s, and longer only beside many other tests on a busy machine
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const alicesPlace = async (page) => {
    const { x, y } = await heroOf(page, 'Alice');
    return onPage(page, { x, y });
  };
  const isInMiddle = async () => {
    const [at, middle] = [await alicesPlace(alice), middleOf(alice)];
    return Math.hypot(at.x - middle.x, at.y - middle.y) < 3;
  };
  expect(await isInMiddle()).toBe(true);
  // The skeleton is straight east of her on the map
  const [skeleton, middle] = [await onPage(alice, await enemyOf(alice, SKELETON)), middleOf(alice)];
  expect(skeleton.x).toBeGreaterThan(middle.x + 100);
  expect(skeleton.y).toBeGreaterThan(middle.y + 50);

  // Bob stands, so his page shows where she goes on the screen, and she ends at the same place of the ground on both
  for (const [keys, x, y] of [['s', 0, 1], ['w', 0, -1], ['d', 1, 0], ['wa', -2, -1]]) {
    // From the middle of the camp, far from its walls
    await runAlong(alice, 'Alice', [{ x: 250, y: 190 }]);
    await expect.poll(async () => {
      const { dx, dy } = await heroOf(bob, 'Alice');
      return [dx, dy];
    }).toEqual([0, 0]);
    const start = await alicesPlace(bob);
    let way;
    await holdKeys(alice, keys);
    await expect.poll(async () => {
      const at = await alicesPlace(bob);
      way = { x: at.x - start.x, y: at.y - start.y };
      return Math.hypot(way.x, way.y);
    }, { intervals: [30] }).toBeGreaterThan(50);
    await letGo(alice);
    expect(Math.cos(Math.atan2(way.y, way.x) - Math.atan2(y, x)), keys).toBeGreaterThan(0.97);
    await expect.poll(async () => {
      const [here, there] = [await heroOf(alice, 'Alice'), await heroOf(bob, 'Alice')];
      return here.dx === 0 && here.dy === 0 && Math.hypot(here.x - there.x, here.y - there.y) < 1;
    }).toBe(true);
    await expect.poll(isInMiddle).toBe(true);
  }

  // North of the south wall of the camp, which covers her, and then south of the north wall
  for (const [place, walls] of [[{ x: 150, y: 300 }, { inFront: [0.35], behind: [] }], [{ x: 250, y: 105 }, { inFront: [], behind: [1] }]]) {
    await runAlong(alice, 'Alice', [place]);
    for (const page of [alice, bob]) {
      await expect.poll(() => wallsAt(page, 'Alice')).toEqual(walls);
      await expect.poll(() => drawnPlayers(page)).toEqual(['Alice', 'Bob']);
    }
  }

  await runAlong(alice, 'Alice', [{ x: 300, y: 200 }]);
  await walkTo(alice, 'Alice', 'x', 440);
  const { mh } = await enemyOf(alice, SKELETON);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    return (await enemyOf(bob, SKELETON)).h;
  }, { intervals: [100], timeout: 15_000 }).toBeLessThan(mh);
});
