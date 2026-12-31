import { createGame, expect, heldObjects, heroOf, test } from './game.js';
import { allEnemies, headFor, holdKeys, keysTo, letGo, noteEnemies, strike, STRIKE_FROM_PX, walkTo } from './quest.js';

// The enemies of the quest under the control of the Bot Service, which plays them with the shipped model.
// How it plays is up to the model, and changes with it. So nothing here depends on what an enemy does:
// only on who controls it, and on that it can be fought

// One screen with a skeleton, an archer and a brute, all of which see the start
const ARENA_MAP = 'arena';

const VALE_ENEMIES = 15;
// Three enemies see a hero who has walked straight down from the start to here, out of the camp's gate and
// past the rocks that hide the hero from one of them
const VALE_SEEN_FROM_Y = 525;
const VALE_SEERS = ['enemy-12-37', 'enemy-24-28', 'enemy-5-28'];
// And this one is near, but does not
const VALE_BLIND = 'enemy-30-9';

// Goes after the nearest living enemy and strikes at it, also after deaths of its own, until the hero has
// a kill. An enemy keeps its wounds while the hero is dead, so this ends however the enemies fight
async function fightUntilKill(page, name) {
  await expect.poll(async () => {
    const hero = await heroOf(page, name);
    if (hero.kills > 0) return hero.kills;
    const away = (enemy) => Math.hypot(enemy.x - hero.x, enemy.y - hero.y);
    const enemies = (await heldObjects(page, 'enemy')).filter(enemy => !enemy.dead).sort((a, b) => away(a) - away(b));
    if (!hero.dead && enemies.length > 0) {
      await headFor(page, hero, enemies[0]);
      if (away(enemies[0]) < STRIKE_FROM_PX) await strike(page, enemies[0].id);
    }
    return 0;
  }, { intervals: [50], timeout: 90_000 }).toBeGreaterThan(0);
  await letGo(page);
}

test('AC1.1: a player meets an enemy that a trained model controls, and kills one', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const alice = await newPlayerPage();
  let createdAt;
  alice.on('request', (request) => {
    if (request.method() === 'POST' && request.url().endsWith('/api/createGame')) createdAt = Date.now();
  });
  await createGame(alice, 'Alice', ARENA_MAP, { trainedEnemies: true });
  const controlled = await noteEnemies(alice, 'ctl');

  // Towards the skeleton, which sees her all the way
  await holdKeys(alice, keysTo(1, 0));
  await expect.poll(controlled, { intervals: [50], timeout: 15_000 }).not.toEqual([]);
  expect(Date.now() - createdAt).toBeLessThan(15_000);
  await letGo(alice);

  await fightUntilKill(alice, 'Alice');
  // The one that she killed was one of them
  const killed = (await heldObjects(alice, 'enemy')).filter(({ dead }) => dead).map(({ id }) => id);
  expect(killed).not.toEqual([]);
  expect(await controlled()).toEqual(expect.arrayContaining(killed));
});

test('AC1.2: no enemy of a game with scripted enemies is ever controlled', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const alice = await newPlayerPage();
  const createdAt = Date.now();
  await createGame(alice, 'Alice', ARENA_MAP);
  const controlled = await noteEnemies(alice, 'ctl');
  await fightUntilKill(alice, 'Alice');
  // As long as a controller may take to come to a room that wants one
  await expect.poll(() => Date.now() - createdAt, { timeout: 20_000 }).toBeGreaterThan(15_000);
  expect((await heldObjects(alice, 'enemy')).map(({ ctl }) => ctl)).toEqual([false, false, false]);
  expect(await controlled()).toEqual([]);
});

test('AC2.1: a model controls the enemies that have seen a player, and no others', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', undefined, { trainedEnemies: true });
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  expect(await allEnemies(alice)).toHaveLength(VALE_ENEMIES);
  await walkTo(alice, 'Alice', 'y', VALE_SEEN_FROM_Y);

  // Who is controlled, among which enemies, at one moment
  const look = async (read) => {
    const enemies = await read();
    const ids = (some) => some.map(({ id }) => id).sort();
    return {
      known: ids(enemies),
      controlled: ids(enemies.filter(({ ctl }) => ctl)),
      controlledUnseeing: ids(enemies.filter(({ ctl, eng }) => ctl && !eng)),
    };
  };
  // Her page has the enemies near her, and the server all of them. Both at once, as she does not live long there
  const nearHer = () => heldObjects(alice, 'enemy');
  const onTheMap = () => allEnemies(alice);
  await Promise.all([[nearHer, 1], [onTheMap, VALE_ENEMIES - VALE_SEERS.length]].map(async ([read, others]) => {
    await expect.poll(async () => (await look(read)).controlled, { intervals: [50], timeout: 15_000 }).toEqual(VALE_SEERS);
    const { known, controlledUnseeing } = await look(read);
    expect(controlledUnseeing).toEqual([]);
    expect(known).toEqual(expect.arrayContaining([...VALE_SEERS, VALE_BLIND]));
    expect(known.length - VALE_SEERS.length).toBeGreaterThanOrEqual(others);
  }));
});
