import {
  createGame, expect, expectPlayers, expectZone, heldObjects, heroOf, joinGame, test,
} from './game.js';
import {
  CRYPT_WAY, enemyOf, goToCrypt, goToMoor, runAlong, strikeInReach, walkToPlace,
} from './quest.js';

// Tests of #66: the Crypt behind the Moor, and its gate, which stays open once a hero has come to its lever

const CRYPT = { x: 2560, y: 1800 };
const SCREEN = { x: 800, y: 600 };
const GATE = 'gate-crypt-way-back';
// The gate is in the way south out of the first room, from y = 660 to 680
const NORTH_OF_GATE = { x: 930, y: 630 };
const GATE_TOP = 660;
const GATE_BOTTOM = 680;
// The skeleton of the first hall, and a place in the door to it that only this enemy sees
const SKELETON = 'enemy-crypt-69-23';
const HALL_DOOR = { x: 1150, y: 480 };

const gateOf = async (page) => (await heldObjects(page, 'gate')).find(({ id }) => id === GATE);

test('AC1.1: a closed gate stops a player until another one opens it from the inside, for both', async ({ newPlayerPage }) => {
  test.setTimeout(240_000);
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice', 'crypt');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  for (const page of [alice, bob]) await expectPlayers(page, ['Alice', 'Bob']);
  for (const page of [alice, bob]) await expect.poll(async () => (await gateOf(page))?.open).toBe(false);

  // Alice walks against the gate, and still does as Bob opens it
  await walkToPlace(alice, 'Alice', NORTH_OF_GATE);
  await alice.keyboard.down('s');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).y).toBeGreaterThan(GATE_TOP - 16);
  await alice.waitForTimeout(500);
  const { y, rad } = await heroOf(alice, 'Alice');
  expect(y + rad).toBeLessThanOrEqual(GATE_TOP + 0.1);

  // The way takes 17 s without a stop. On a busy machine Bob is slower and may die on it. Then he is back at the fire
  // near its beginning, and tries again
  await expect(async () => {
    await expect.poll(async () => (await heroOf(bob, 'Bob')).dead).toBe(false);
    await runAlong(bob, 'Bob', CRYPT_WAY, { timeoutMs: 60_000 });
  }).toPass({ timeout: 150_000 });
  for (const page of [alice, bob]) await expect.poll(async () => (await gateOf(page)).open).toBe(true);
  // Bob came from the other side, and not through the gate
  expect((await heroOf(bob, 'Bob')).y).toBeGreaterThan(GATE_BOTTOM);

  for (const page of [alice, bob]) {
    await expect.poll(async () => (await heroOf(page, 'Alice')).y).toBeGreaterThan(GATE_BOTTOM + 14);
  }
  await alice.keyboard.up('s');
});

test('AC2.1: a player walks from the Moor into the Crypt, where the view follows and an enemy falls', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await goToMoor(alice, 'Alice');
  await goToCrypt(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();

  // The hero is in the middle of the view, which is away from every edge of the map here
  const expectFollowed = () => expect.poll(async () => {
    const hero = await heroOf(alice, 'Alice');
    const view = await alice.evaluate(() => {
      const { camera: { x, y }, worldSizeX, worldSizeY } = window.gameInstance.gameStateManager;
      return { x, y, world: { x: worldSizeX, y: worldSizeY } };
    });
    const offBy = (axis) => Math.abs(view[axis] - Math.max(0, Math.min(hero[axis] - SCREEN[axis] / 2, CRYPT[axis] - SCREEN[axis])));
    return { follows: offBy('x') <= 2 && offBy('y') <= 2, world: view.world, isMoved: view.x > 0 && view.y > 0 };
  }).toEqual({ follows: true, world: CRYPT, isMoved: true });
  await expectFollowed();
  await expectZone(alice, 'The Crypt');

  await walkToPlace(alice, 'Alice', { x: 930, y: 480 });
  await walkToPlace(alice, 'Alice', HALL_DOOR);
  await expectFollowed();
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    return (await enemyOf(alice, SKELETON)).dead;
  }, { intervals: [150], timeout: 40_000 }).toBe(true);
  expect((await heroOf(alice, 'Alice')).kills).toBe(1);
});
