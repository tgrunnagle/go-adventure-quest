import {
  closeRoomSettings, createGame, expect, expectPlayerMoves, expectPlayers, expectZone, heldObjects, heroOf, openRoomSettings,
  roomSettings, startTwoPlayerGame, test,
} from './game.js';
import {
  BOW, enemyOf, goToMoor, goToVale, runAlong, strikeInReach, walkTo, walkToPlace, weaponOf,
} from './quest.js';

// Tests of #64: heroes walk between the Vale, where a world starts, and the Moor, in its west

const VALE = { x: 2000, y: 1500 };
const MOOR = { x: 2400, y: 1800 };
// The view: what a window of the shape 16:9 shows of a map
const SCREEN = { x: 800, y: 450 };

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

test('AC1.2: the view follows a hero to each edge of the Moor and stops there, also after a reload and back in the Vale', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await goToMoor(alice, 'Alice');
  await expectView(alice, 'Alice', MOOR, { x: MOOR.x - SCREEN.x });

  // Around the map, along a way where no enemy sees her
  const [left, top, right, bottom] = [90, 70, 2290, 1730];
  // Around the wall beside the arrival first
  await runAlong(alice, 'Alice', [{ x: 2270, y: 826 }, { x: 2174, y: 826 }, { x: 2174, y: top }, { x: 2270, y: top }]);
  await expectView(alice, 'Alice', MOOR, { x: MOOR.x - SCREEN.x, y: 0 });
  // In the middle of the way the view has left the edge
  await runAlong(alice, 'Alice', [{ x: 1200, y: top }]);
  await expectView(alice, 'Alice', MOOR, { y: 0 });
  expect((await view(alice)).x).toBeGreaterThan(700);
  expect((await view(alice)).x).toBeLessThan(900);
  await runAlong(alice, 'Alice', [{ x: left, y: top }]);
  await expectView(alice, 'Alice', MOOR, { x: 0, y: 0 });
  await runAlong(alice, 'Alice', [{ x: left, y: bottom }]);
  await expectView(alice, 'Alice', MOOR, { x: 0, y: MOOR.y - SCREEN.y });

  await alice.reload();
  await expectZone(alice, 'The Moor');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await expectView(alice, 'Alice', MOOR, { x: 0, y: MOOR.y - SCREEN.y });
  await runAlong(alice, 'Alice', [{ x: right, y: bottom }]);
  await expectView(alice, 'Alice', MOOR, { x: MOOR.x - SCREEN.x, y: MOOR.y - SCREEN.y });

  await runAlong(alice, 'Alice', [{ x: right, y: 1100 }, { x: 2174, y: 1100 }, { x: 2174, y: 990 }, { x: 2270, y: 990 }]);
  await goToVale(alice, 'Alice');
  await expectView(alice, 'Alice', VALE, { x: 0 });
  await alice.reload();
  await expectZone(alice, 'The Vale');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  // South through the gate of the camp, until the view has left the upper edge
  await walkToPlace(alice, 'Alice', { x: 245, y: 640 });
  await expectView(alice, 'Alice', VALE, { x: 0 });
  expect((await view(alice)).y).toBeGreaterThan(300);
});

test('AC1.3: a hurt hero with a bow and a kill has them in the Moor, and walks on there while its key is held', async ({ newPlayerPage }) => {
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

  // The key is pressed once, and no page sends it again before it is up
  await alice.keyboard.down('a');
  await expectZone(alice, 'The Moor');
  await expect.poll(async () => (await heroOf(alice, 'Alice'))?.x, { intervals: [30] }).toBeLessThan(2270 - 40);
  await alice.keyboard.up('a');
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
