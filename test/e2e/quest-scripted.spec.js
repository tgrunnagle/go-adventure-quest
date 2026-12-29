import { createGame, expect, expectShown, heldObjects, heroOf, openCreateForm, shownTexts, test } from './game.js';
import { enemyOf, headFor, letGo, noteEnemies, noteWindups, strike, STRIKE_FROM_PX, walkTo } from './quest.js';

// The marauder and the hunter, which only ever follow their scripts, on the map that has them: one screen
// with long walls, where the start is at the bottom left, the skeleton behind a wall above it, and a marauder
// at the bottom right, behind a wall with a foot to the left, 60 px above the lower edge. The hunter is at
// the top, right of the middle, over a wall that begins at x = 480
const RUINS_MAP = 'ruins';
const SKELETON = 'enemy-6-6';
const MARAUDER = 'enemy-33-23';
const OTHER_MARAUDER = 'enemy-33-6';
const HUNTER = 'enemy-25-5';
// The foot of the upright wall between the start and the marauder. It goes to the left, with room below it,
// and in the corner above it a hero is out of sight from below and from the left end of the foot
const FOOT = { left: 220, top: 480, bottom: 520 };
const BELOW_FOOT_Y = 550;
const CORNER = { x: 330, y: 455 };

// Ways through open ground, where only the enemy at the end sees the hero
const WAY_TO_SKELETON = [{ x: 50, y: 470 }, { x: 50, y: 200 }];
const WAY_TO_MARAUDER = [{ x: 110, y: 555 }, { x: 460, y: 555 }];
// Through the middle of the map and up, to where the wall below the hunter hides the marauder beside it
const WAY_TO_HUNTER = [{ x: 110, y: 365 }, { x: 340, y: 352 }, { x: 350, y: 300 }, { x: 450, y: 300 }, { x: 450, y: 180 }];
const IN_SIGHT_OF_HUNTER_Y = 202;
const WAY_FROM_SKELETON = [{ x: 50, y: 250 }, { x: 50, y: 470 }, ...WAY_TO_MARAUDER];

// Walks along a way until isDone. A hero that dies on it takes restart from the start of the map
async function goUntil(page, name, way, isDone, restart = way) {
  let [left, hasDied] = [way, false];
  await expect.poll(async () => {
    if (await isDone()) return true;
    const hero = await heroOf(page, name);
    if (hero.dead) {
      hasDied = true;
    } else if (hasDied) {
      [left, hasDied] = [restart, false];
    }
    if (left.length > 1 && Math.hypot(left[0].x - hero.x, left[0].y - hero.y) < 20) left = left.slice(1);
    await headFor(page, hero, left[0]);
    return false;
  }, { intervals: [30], timeout: 45_000 }).toBe(true);
  await letGo(page);
}

test('AC1.1: a model controls the skeleton of the Ruins, and never a marauder', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', RUINS_MAP, { trainedEnemies: true });
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const [controlled, attacking] = [await noteEnemies(alice, 'ctl'), await noteEnemies(alice, 'sw')];

  await goUntil(alice, 'Alice', WAY_TO_SKELETON, async () => (await controlled()).includes(SKELETON));
  // Now the game has a controller. The marauder sees her, comes and attacks, as its script says
  const isAttacking = async () => (await enemyOf(alice, MARAUDER)).eng && (await attacking()).includes(MARAUDER);
  await goUntil(alice, 'Alice', WAY_FROM_SKELETON, isAttacking, WAY_TO_MARAUDER);
  // Longer than a model takes to decide, several times
  await alice.waitForTimeout(1000);
  expect(await controlled()).toEqual([SKELETON]);
});

test('AC2.1: a marauder comes around a wall to a hero that hides behind it, and strikes it', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', RUINS_MAP);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const engaged = await noteEnemies(alice, 'eng');
  await goUntil(alice, 'Alice', WAY_TO_MARAUDER, async () => (await enemyOf(alice, MARAUDER)).eng);

  // It follows her below the wall. There she lets it come nearer, or it would forget her on the long way. But
  // not much nearer: it has to be so far behind that she is out of sight of the place where it last saw her
  // before it gets there, also when her keys take effect late
  await walkTo(alice, 'Alice', 'y', BELOW_FOOT_Y);
  await walkTo(alice, 'Alice', 'x', FOOT.left - 24);
  await expect.poll(async () => {
    const [hero, marauder] = [await heroOf(alice, 'Alice'), await enemyOf(alice, MARAUDER)];
    return Math.hypot(marauder.x - hero.x, marauder.y - hero.y);
  }, { intervals: [30] }).toBeLessThan(270);
  // Two turns, so it does not see her from where it last saw her: going there is not enough
  await walkTo(alice, 'Alice', 'y', CORNER.y);
  await walkTo(alice, 'Alice', 'x', CORNER.x);
  await expect.poll(async () => {
    const { dx, dy } = await heroOf(alice, 'Alice');
    return [dx, dy];
  }).toEqual([0, 0]);
  const hidden = await heroOf(alice, 'Alice');
  expect(hidden.x).toBeGreaterThan(FOOT.left + 100);
  expect(hidden.y).toBeLessThan(FOOT.top);
  expect(hidden.h).toBe(hidden.mh);

  await expect.poll(async () => (await heroOf(alice, 'Alice')).h, { timeout: 10_000 }).toBeLessThan(hidden.h);
  const [struck, marauder] = [await heroOf(alice, 'Alice'), await enemyOf(alice, MARAUDER)];
  expect([struck.x, struck.y]).toEqual([hidden.x, hidden.y]);
  // It is on her side of the wall, and nobody else has come
  expect(marauder.y).toBeLessThan(FOOT.top);
  expect(await engaged()).toEqual([MARAUDER]);
});

test('AC3.1: a player finds the Ruins in the lobby and kills a marauder there', async ({ newPlayerPage }) => {
  test.setTimeout(150_000);
  const alice = await newPlayerPage();
  await openCreateForm(alice);
  await expect(alice.getByLabel('Select Map').getByRole('option', { name: 'The Ruins' })).toHaveCount(1);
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

test('AC2.1 of the hunter: it hits a hero that stands still from two places', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', RUINS_MAP);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const [engaged, windups] = [await noteEnemies(alice, 'eng'), await noteWindups(alice, HUNTER, 'Alice')];
  await goUntil(alice, 'Alice', WAY_TO_HUNTER, async () => (await heroOf(alice, 'Alice')).y <= IN_SIGHT_OF_HUNTER_Y);
  await expect.poll(async () => {
    const { dx, dy } = await heroOf(alice, 'Alice');
    return [dx, dy];
  }).toEqual([0, 0]);
  const stands = await heroOf(alice, 'Alice');
  expect(stands.h).toBe(stands.mh);

  // Nobody else has seen her, so the health that she loses is by its bolts
  const boltDamage = 15;
  await expect.poll(async () => (await heroOf(alice, 'Alice')).h, { timeout: 15_000 }).toBeLessThanOrEqual(stands.mh - 2 * boltDamage);
  expect(await engaged()).toEqual([HUNTER]);
  const struck = await heroOf(alice, 'Alice');
  expect([struck.x, struck.y]).toEqual([stands.x, stands.y]);
  const [first, second] = await windups();
  // The first bolt has hit before the second shot
  expect([first.heroHealth, second.heroHealth]).toEqual([stands.mh, stands.mh - boltDamage]);
  expect(Math.hypot(second.x - first.x, second.y - first.y)).toBeGreaterThan(60 - 1e-6);
});

test('AC3.1 of the hunter: a player kills it, and no model ever controls it', async ({ newPlayerPage }) => {
  test.setTimeout(180_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', RUINS_MAP, { trainedEnemies: true });
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const [controlled, engaged] = [await noteEnemies(alice, 'ctl'), await noteEnemies(alice, 'eng')];
  await goUntil(alice, 'Alice', WAY_TO_SKELETON, async () => (await controlled()).includes(SKELETON));

  // Now the game has a controller. She may die on the way: the hunter keeps its wounds
  let way = [{ x: 50, y: 250 }, { x: 50, y: 400 }, ...WAY_TO_HUNTER];
  await expect.poll(async () => {
    const sees = async () => (await enemyOf(alice, HUNTER)).eng || (await enemyOf(alice, HUNTER)).dead;
    if (!(await sees())) await goUntil(alice, 'Alice', way, sees, WAY_TO_HUNTER);
    way = WAY_TO_HUNTER;
    const [hero, hunter] = [await heroOf(alice, 'Alice'), await enemyOf(alice, HUNTER)];
    if (!hero.dead && !hunter.dead) {
      await headFor(alice, hero, hunter);
      if (Math.hypot(hunter.x - hero.x, hunter.y - hero.y) < STRIKE_FROM_PX) await strike(alice, HUNTER);
    }
    return hunter.dead;
  }, { intervals: [30], timeout: 120_000 }).toBe(true);
  await letGo(alice);
  // In the kill feed
  await expect.poll(async () => (await shownTexts(alice)).join(''), { intervals: [100] }).toContain('Alice \u2192 Hunter');
  expect((await heroOf(alice, 'Alice')).kills).toBeGreaterThan(0);
  expect(await engaged()).toContain(HUNTER);
  expect(await controlled()).toEqual([SKELETON]);
});
