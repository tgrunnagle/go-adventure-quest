import {
  closeRoomSettings, createGame, expect, expectPlayerMoves, expectPlayers, expectZone, heldObjects, heroOf, openRoomSettings,
  roomSettings, startTwoPlayerGame, test,
} from './game.js';
import {
  BOW, enemyOf, goToMoor, goToVale, keysTo, onPage, strikeInReach, walkTo, walkToPlace, weaponOf,
} from './quest.js';

// Tests of #64: heroes walk between the Vale, where a world starts, and the Moor, in its west

const VALE = { x: 2000, y: 1500 };
const MOOR = { x: 2400, y: 1800 };
// The fire in the camp of the Vale
const FIRE = { id: 'checkpoint-8-8', x: 170, y: 170 };
// The skeleton outside the east gate of the camp, and where it sees a hero
const VALE_SKELETON = 'enemy-30-9';
const VALE_GATE_X = 440;
// The enemy of the Moor nearest to the arrival, straight west of it
const MOOR_SKELETON = 'enemy-moor-96-45';

const roomIdOf = (page) => new URL(page.url()).searchParams.get('roomId');

// Lists the IDs of who dies, as the page hears of it from now on. Call it before the page opens the game
function noteDeaths(page) {
  const deaths = [];
  page.on('websocket', socket => socket.on('framereceived', ({ payload }) => {
    const { type, payload: update } = JSON.parse(payload);
    if (type !== 'GameState') return;
    for (const event of update.events ?? []) {
      if (event.type === 'actor_died') deaths.push(event.data.objectID);
    }
  }));
  return deaths;
}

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
  await expectPlayers(alice, ['Alice']);
  await expectPlayers(bob, ['Bob']);
  await expectPlayerMoves(bob, 'Bob');
});

test('AC1.2: a hero is in the middle of the window at the edge of the Moor, also after a reload and back in the Vale', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await goToMoor(alice, 'Alice');
  // 130 px from the east edge
  await expectInMiddle(alice, 'Alice', MOOR);
  await alice.reload();
  await expectZone(alice, 'The Moor');
  await expectInMiddle(alice, 'Alice', MOOR);
  await goToVale(alice, 'Alice');
  await expectInMiddle(alice, 'Alice', VALE);
});

test('AC1.3: a hurt hero with a bow and a kill has them in the Moor, and walks on there while its keys are held', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await walkTo(alice, 'Alice', 'x', VALE_GATE_X);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).h, { timeout: 15_000 }).toBeLessThan(100);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', VALE_SKELETON);
    return (await enemyOf(alice, VALE_SKELETON)).dead;
  }, { intervals: [150], timeout: 20_000 }).toBe(true);
  await walkToPlace(alice, 'Alice', BOW);
  await alice.keyboard.press('e');
  await expect.poll(async () => (await heldObjects(alice, 'item')).some(({ kind, own }) => kind === 'bow' && own)).toBe(true);
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('bow');
  await walkToPlace(alice, 'Alice', { x: 110, y: 270 });
  const kept = ({ id, h, wpn, kills }) => ({ id, h, wpn, kills });
  const before = kept(await heroOf(alice, 'Alice'));
  expect(before).toMatchObject({ wpn: 'bow', kills: 1 });
  expect(before.h).toBeLessThan(100);

  // The keys are pressed once, and no page sends them again before they are up
  for (const key of keysTo(-1, 0)) await alice.keyboard.down(key);
  await expectZone(alice, 'The Moor');
  await expect.poll(async () => (await heroOf(alice, 'Alice'))?.x, { intervals: [30] }).toBeLessThan(2270 - 40);
  for (const key of keysTo(-1, 0)) await alice.keyboard.up(key);
  expect(kept(await heroOf(alice, 'Alice'))).toEqual(before);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dx).toBe(0);
  const { x } = await heroOf(alice, 'Alice');
  await alice.waitForTimeout(300);
  expect((await heroOf(alice, 'Alice')).x).toBe(x);
  // The bow is hers in this zone too
  const { id } = await heroOf(alice, 'Alice');
  expect((await heldObjects(alice, 'item')).filter(({ own }) => own === id).map(({ kind }) => kind)).toEqual(['bow']);
});

test('AC1.4: a hero that touched a fire in the Vale and is killed in the Moor comes back at that fire, one death later', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  const deaths = noteDeaths(alice);
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await walkTo(alice, 'Alice', 'x', FIRE.x + 20);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).cp).toBe(FIRE.id);
  const vale = roomIdOf(alice);
  await goToMoor(alice, 'Alice');

  await walkTo(alice, 'Alice', 'x', 2100);
  await expect.poll(async () => (await enemyOf(alice, MOOR_SKELETON)).eng).toBe(true);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dead, { timeout: 40_000 }).toBe(true);
  await expectZone(alice, 'The Vale');
  await expect.poll(async () => (await heroOf(alice, 'Alice'))?.dead).toBe(false);
  expect(roomIdOf(alice)).toBe(vale);
  const back = await heroOf(alice, 'Alice');
  expect(back).toMatchObject({ h: 100, cp: FIRE.id });
  expect(Math.hypot(back.x - FIRE.x, back.y - FIRE.y)).toBeLessThan(80);
  await expectPlayerMoves(alice, 'Alice');
  expect(deaths).toEqual([back.id]);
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
