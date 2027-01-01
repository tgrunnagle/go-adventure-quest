import { createGame, expect, expectShown, heldObjects, heroOf, test } from './game.js';
import { enemyOf, fightUntil } from './quest.js';

// The marauder, which only ever follows its script, on the map that has it: one screen with long walls, where the
// start is at the bottom left and a marauder at the bottom right, behind a wall that ends 60 px above the lower edge
const RUINS_MAP = 'ruins';
const SKELETON = 'enemy-6-6';
const MARAUDER = 'enemy-33-23';
const OTHER_MARAUDER = 'enemy-33-6';
const HUNTER = 'enemy-25-5';
const WAY_TO_MARAUDER = [{ x: 110, y: 555 }, { x: 460, y: 555 }];

test('AC3.1: a player kills a marauder in the Ruins', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', RUINS_MAP);
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ id, kind, name }) => [id, kind, name]).sort()).toEqual([
    [HUNTER, 'hunter', 'Hunter'], [MARAUDER, 'marauder', 'Marauder'], [OTHER_MARAUDER, 'marauder', 'Marauder'], [SKELETON, 'skeleton', 'Skeleton'],
  ]);
  await expectShown([alice], 'Kills: 0');

  // She may die on the way: it keeps its wounds
  await fightUntil(alice, 'Alice', async () => (await enemyOf(alice, MARAUDER)).dead, { id: MARAUDER, way: WAY_TO_MARAUDER });
  await expectShown([alice], 'Alice', 'Marauder', 'Kills: 1');
  expect((await heroOf(alice, 'Alice')).kills).toBe(1);
});
