import {
  closeRoomSettings, createGame, expect, expectRolls, heroOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { aimBy, headFor, walkTo } from './quest.js';

// Outside the gate of the camp, which is open from y = 160 to 240, and the enemy that stands there
const OUTSIDE = { x: 480, y: 280 };
const ENEMY = 'enemy-30-9';
// Against the outer side of the camp's wall below the gate, whose edge is at x = 420. The enemy sees a hero there
const AT_WALL = { x: 434, y: 280 };

// Notes in the page, from now on, the stamina of its hero each time that it changes, or 100 ms later, with how full
// the bar shows it, from 0 to 1, and whether the bar flashes. Returns a function that reads the notes
async function noteStamina(page) {
  await page.evaluate(() => {
    window.staminaNotes = [];
    const BAR = [232, 195, 60]; // HERO_STAMINA_COLOR in Constants.js
    const FLASH = [255, 106, 92]; // HUD_STAMINA_FLASH_COLOR
    // The row through the middle of the bar, below that of the health, in game pixels
    const [left, width, y] = [20, 190, 528];
    let [lastSt, lastMs] = [null, 0];
    const look = () => {
      const { ctx, gameStateManager: { gameObjects, currentPlayerObjectId } } = window.gameInstance;
      const hero = gameObjects[currentPlayerObjectId]?.serverState;
      // To read the canvas in each frame would slow the page down
      if (hero && (hero.st !== lastSt || performance.now() - lastMs > 100)) {
        [lastSt, lastMs] = [hero.st, performance.now()];
        const from = ctx.getTransform().transformPoint({ x: left, y });
        const to = ctx.getTransform().transformPoint({ x: left + width, y });
        const { data } = ctx.getImageData(from.x, from.y, to.x - from.x, 1);
        const share = (color) => {
          let count = 0;
          for (let i = 0; i < data.length; i += 4) count += Number(color.every((value, j) => data[i + j] === value));
          return count / (data.length / 4);
        };
        window.staminaNotes.push({ st: hero.st, mst: hero.mst, bar: share(BAR), isFlashing: share(FLASH) > 0.5 });
      }
      requestAnimationFrame(look);
    };
    // After the game's own callback, so that the bar is that of the state
    requestAnimationFrame(look);
  });
  return () => page.evaluate(() => window.staminaNotes);
}

test('AC1.4: a player strikes until its stamina is gone, and sees the bar fall, flash and fill again', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const notes = await noteStamina(alice);
  const stamina = async () => (await heroOf(alice, 'Alice')).st;
  expect(await stamina()).toBe(100);

  await expect.poll(async () => {
    await alice.locator('canvas').click();
    return stamina();
  }, { intervals: [100], timeout: 15_000 }).toBe(0);
  // One more, which finds none
  await alice.locator('canvas').click();
  await expect.poll(async () => (await notes()).some(({ st, isFlashing }) => st === 0 && isFlashing)).toBe(true);
  await expect.poll(stamina, { timeout: 10_000 }).toBe(100);
  await expect.poll(async () => (await notes()).at(-1)).toMatchObject({ st: 100, isFlashing: false });

  const seen = await notes();
  for (const { st, mst, bar } of seen) {
    expect(mst).toBe(100);
    expect(Math.abs(bar - st / mst), `a bar of ${bar} for ${st}`).toBeLessThan(0.02);
  }
  // Blow by blow down to nothing, and then up again by itself
  const values = seen.map(({ st }) => st);
  expect(values).toEqual(expect.arrayContaining([100, 85, 70, 0]));
  const refill = values.slice(values.lastIndexOf(0));
  expect(refill).toEqual([...refill].sort((a, b) => a - b));
  expect(new Set(refill).size).toBeGreaterThan(5);
});

// Notes in the page, each frame from now on, each blow of the enemy: whether the hero was in a roll as it fell,
// its health before and after it, and its place. window.windupStartMs is when the wind-up that runs began, or null
async function noteBlows(page, id, name) {
  await page.evaluate(([id, name]) => {
    window.notedBlows = [];
    window.windupStartMs = null;
    let [last, before] = ['', null];
    const look = () => {
      const states = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState);
      const swing = states.find(state => state.id === id)?.sw ?? '';
      const hero = states.find(state => state.name === name);
      if (swing === 'recovery' && last === 'windup') {
        window.notedBlows.push({ act: hero.act, before, h: hero.h, x: hero.x, y: hero.y });
      }
      if (swing !== last) window.windupStartMs = swing === 'windup' ? performance.now() : null;
      [last, before] = [swing, hero.h];
      requestAnimationFrame(look);
    };
    look();
  }, [id, name]);
  return () => page.evaluate(() => window.notedBlows);
}

test('AC2.1: with its back to a wall, a hero that rolls under the club takes no harm, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await walkTo(alice, 'Alice', 'x', OUTSIDE.x);
  for (const place of [OUTSIDE, AT_WALL]) {
    // Back again if she goes too far while the keys are let go
    await expect.poll(async () => {
      const hero = await heroOf(alice, 'Alice');
      await headFor(alice, hero, place);
      return hero.dx === 0 && hero.dy === 0 && Math.abs(hero.x - place.x) <= 10 && Math.abs(hero.y - place.y) <= 10;
    }, { intervals: [30] }).toBe(true);
  }
  await aimBy(alice, 'Alice', 100, 0);
  const [blows, bobsBlows] = [await noteBlows(alice, ENEMY, 'Alice'), await noteBlows(bob, ENEMY, 'Alice')];

  // Here the club reaches her while she stands. It may have done so before, on her way
  await expect.poll(async () => (await blows()).length, { timeout: 15_000 }).toBeGreaterThan(0);
  const [first] = await blows();
  expect(first.act).toBe('');
  expect(first.before - first.h).toBe(20);

  // She rolls while the club is up, against the wall, so she stays within its reach. A page that is slow presses
  // too late or too early, which costs her health: she has enough for three attempts
  let evaded;
  for (let attempt = 0; attempt < 3 && !evaded; attempt++) {
    // Not in a wind-up that runs already, which may be almost over
    await alice.waitForFunction(() => window.windupStartMs === null, null, { timeout: 15_000 });
    const seen = (await blows()).length;
    const { h } = await heroOf(alice, 'Alice');
    await alice.waitForFunction(() => window.windupStartMs !== null && performance.now() - window.windupStartMs > 200,
      null, { timeout: 15_000 });
    await alice.keyboard.press('Space');
    await expect.poll(async () => (await blows()).length).toBeGreaterThan(seen);
    const blow = (await blows())[seen];
    if (blow.act === 'roll' && blow.h === h) evaded = blow;
  }
  expect(evaded, JSON.stringify(await blows())).toBeDefined();
  expect(Math.hypot(evaded.x - first.x, evaded.y - first.y)).toBeLessThan(12);
  // Bob saw the same: the blow fell, she rolled, and her health stayed
  await expect.poll(async () => (await bobsBlows()).some(({ act, h }) => act === 'roll' && h === evaded.h)).toBe(true);
});

test('AC2.1: in open ground a roll moves the hero, on the page of the other player too', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  // In the camp, out of sight of every enemy, with a free way to the east
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  await walkTo(alice, 'Alice', 'x', 140);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dx).toBe(0);
  const start = await heroOf(bob, 'Alice');
  // Without a key held she rolls away from the mouse
  await aimBy(alice, 'Alice', -50, 0);
  await expectRolls(alice, 'Alice', () => alice.keyboard.press('Space'), bob);
  for (const page of [bob, alice]) {
    await expect.poll(async () => (await heroOf(page, 'Alice')).act).toBe('');
    const end = await heroOf(page, 'Alice');
    expect(end.x - start.x).toBeGreaterThan(100);
    expect(end.x - start.x).toBeLessThan(115);
    expect(Math.abs(end.y - start.y)).toBeLessThan(5);
  }
  expect((await heroOf(alice, 'Alice')).h).toBe(100);
});

test('AC2.7: Space rolls and does not strike, and in a text field it does neither', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await openRoomSettings(alice);
  // The click on the button of the page was a strike too
  await expect.poll(async () => (await heroOf(alice, 'Alice')).sw).toBe('');
  // What the hero has done, seen in each frame from here on
  await alice.evaluate(() => {
    window.done = new Set();
    const look = () => {
      const { gameObjects, currentPlayerObjectId } = window.gameInstance.gameStateManager;
      const { act, sw } = gameObjects[currentPlayerObjectId]?.serverState ?? {};
      [act, sw].filter(Boolean).forEach(part => window.done.add(part));
      requestAnimationFrame(look);
    };
    look();
  });
  const done = () => alice.evaluate(() => [...window.done].sort());

  const field = roomSettings(alice).getByRole('textbox').first();
  await field.fill('a');
  await field.press('Space');
  await field.press('b');
  await expect(field).toHaveValue('a b');
  // Long enough for a roll or an attack that should not begin
  await alice.waitForTimeout(400);
  expect(await done()).toEqual([]);
  await closeRoomSettings(alice, 'Cancel');

  await alice.keyboard.press('Space');
  await expect.poll(done).toEqual(['recover', 'roll']);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).act).toBe('');
  expect(await done()).toEqual(['recover', 'roll']);
});
