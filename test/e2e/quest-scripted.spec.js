import { createGame, expect, expectShown, heldObjects, heroOf, test } from './game.js';
import { enemyOf, headFor, letGo, strike, STRIKE_FROM_PX } from './quest.js';

// The marauder, which only ever follows its script, on the map that has it: one screen with long walls, where the
// start is at the bottom left and a marauder at the bottom right, behind a wall that ends 60 px above the lower edge
const RUINS_MAP = 'ruins';
const SKELETON = 'enemy-6-6';
const MARAUDER = 'enemy-33-23';
const OTHER_MARAUDER = 'enemy-33-6';
const HUNTER = 'enemy-25-5';
const WAY_TO_MARAUDER = [{ x: 110, y: 555 }, { x: 460, y: 555 }];

// Walks along a way until isDone. A hero that dies on it begins again from the start of the map
async function goUntil(page, name, way, isDone) {
  let [left, hasDied] = [way, false];
  await expect.poll(async () => {
    if (await isDone()) return true;
    const hero = await heroOf(page, name);
    if (hero.dead) {
      hasDied = true;
    } else if (hasDied) {
      [left, hasDied] = [way, false];
    }
    if (left.length > 1 && Math.hypot(left[0].x - hero.x, left[0].y - hero.y) < 20) left = left.slice(1);
    await headFor(page, hero, left[0]);
    return false;
  }, { intervals: [30], timeout: 45_000 }).toBe(true);
  await letGo(page);
}

test('AC3.1: a player kills a marauder in the Ruins', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', RUINS_MAP);
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ id, kind, name }) => [id, kind, name]).sort()).toEqual([
    [HUNTER, 'hunter', 'Hunter'], [MARAUDER, 'marauder', 'Marauder'], [OTHER_MARAUDER, 'marauder', 'Marauder'], [SKELETON, 'skeleton', 'Skeleton'],
  ]);
  await expectShown([alice], 'Kills: 0');

  // She may die on the way: it keeps its wounds
  await expect.poll(async () => {
    const sees = async () => (await enemyOf(alice, MARAUDER)).eng || (await enemyOf(alice, MARAUDER)).dead;
    if (!(await sees())) await goUntil(alice, 'Alice', WAY_TO_MARAUDER, sees);
    const [hero, marauder] = [await heroOf(alice, 'Alice'), await enemyOf(alice, MARAUDER)];
    if (!hero.dead && !marauder.dead) {
      await headFor(alice, hero, marauder);
      if (Math.hypot(marauder.x - hero.x, marauder.y - hero.y) < STRIKE_FROM_PX) await strike(alice, MARAUDER);
    }
    return marauder.dead;
  }, { intervals: [30], timeout: 90_000 }).toBe(true);
  await letGo(alice);
  await expectShown([alice], 'Alice', 'Marauder', 'Kills: 1');
  expect((await heroOf(alice, 'Alice')).kills).toBe(1);
});
