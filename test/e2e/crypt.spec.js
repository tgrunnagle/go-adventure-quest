import {
  createGame, expect, expectPlayers, expectZone, heldObjects, heroOf, joinGame, test,
} from './game.js';
import {
  enemyOf, expectInMiddle, goToCrypt, goToMoor, holdKeys, keysTo, runToLever, strikeInReach, walkTo, walkToPlace,
} from './quest.js';

// Tests of #66: the Crypt behind the Moor, and its gate, which stays open once a hero has come to its lever

const CRYPT = { x: 2560, y: 2060 };
const GATE = 'gate-crypt-way-back';
// The gate is in the way south out of the first room, from y = 660 to 680. The south wall of the room is at y = 640
const SOUTH_WALL = 640;
const GATE_TOP = 660;
const GATE_BOTTOM = 680;
// The skeleton of the first hall, and a place in the door to it that only this enemy sees
const SKELETON = 'enemy-crypt-69-23';
const HALL_DOOR = { x: 1150, y: 480 };

const gateOf = async (page) => (await heldObjects(page, 'gate')).find(({ id }) => id === GATE);

test('AC1.1: a closed gate stops a player until another one opens it from the inside, for both', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice', 'crypt');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  for (const page of [alice, bob]) await expectPlayers(page, ['Alice', 'Bob']);
  for (const page of [alice, bob]) await expect.poll(async () => (await gateOf(page))?.open).toBe(false);

  // Alice walks to the wall west of the way, and along it to the south-east into the way, against the gate. So it does not
  // matter how late her page lets a key go. She still walks as Bob opens the gate
  await holdKeys(alice, keysTo(0, 1));
  await expect.poll(async () => (await heroOf(alice, 'Alice')).y).toBeGreaterThan(SOUTH_WALL - 16);
  await holdKeys(alice, keysTo(1, 1));
  await expect.poll(async () => (await heroOf(alice, 'Alice')).y).toBeGreaterThan(GATE_TOP - 16);
  await alice.waitForTimeout(500);
  const { y, rad } = await heroOf(alice, 'Alice');
  expect(y + rad).toBeLessThanOrEqual(GATE_TOP + 0.1);

  // She stops by herself behind the gate, or she would walk on, out of what Bob is sent
  const isThrough = walkTo(alice, 'Alice', 'y', GATE_BOTTOM + 20, { timeoutMs: 90_000 });
  await Promise.all([isThrough, runToLever(bob, 'Bob')]);
  for (const page of [alice, bob]) await expect.poll(async () => (await gateOf(page)).open).toBe(true);
  // Bob came from the other side, and not through the gate
  expect((await heroOf(bob, 'Bob')).y).toBeGreaterThan(GATE_BOTTOM);

  for (const page of [alice, bob]) {
    await expect.poll(async () => (await heroOf(page, 'Alice')).y).toBeGreaterThan(GATE_BOTTOM + 14);
  }
});

test('AC2.1: a player walks from the Moor into the Crypt, where the view follows and an enemy falls', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await goToMoor(alice, 'Alice');
  await goToCrypt(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();

  await expectInMiddle(alice, 'Alice', CRYPT);
  await expectZone(alice, 'The Crypt');

  await walkToPlace(alice, 'Alice', { x: 930, y: 480 });
  await walkToPlace(alice, 'Alice', HALL_DOOR);
  await expectInMiddle(alice, 'Alice', CRYPT);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    return (await enemyOf(alice, SKELETON)).dead;
  }, { intervals: [150], timeout: 40_000 }).toBe(true);
  expect((await heroOf(alice, 'Alice')).kills).toBe(1);
});
