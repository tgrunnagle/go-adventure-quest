import {
  createGame, expect, expectPlayerMoves, expectPlayers, expectShown, expectStrikes, heldObjects, heroOf, joinAsSpectator,
  joinGame, openCreateForm, shownTexts, startGame, test,
} from './game.js';
import { enemyOf, strikeInReach, walkTo } from './quest.js';

// What of the quest's first map lies on the way of the tests: the start in a walled camp with a
// fire, and an enemy outside its gate to the east, all on open ground at the same height
const WORLD = { x: 2000, y: 1500 };
const FIRE = { x: 170, y: 170 };
const GATE_X = 440;
const FIRST_ENEMY = 'enemy-30-9';
const ENEMIES = 15;

// One screen with one enemy of each kind that a model can play, all of which see the start
const ARENA_MAP = 'arena';

const firstEnemy = (page) => enemyOf(page, FIRST_ENEMY);

const camera = (page) => page.evaluate(() => {
  const { x, y } = window.gameInstance.gameStateManager.camera;
  return { x, y };
});

// Notes the blows that the page hears of from now on, each with the kind of the attacker and the health
// that the one who is hit had before and has after it. Call it before the page opens the game
function noteHits(page) {
  const hits = [];
  const known = {};
  page.on('websocket', socket => socket.on('framereceived', ({ payload }) => {
    const message = JSON.parse(payload);
    if (message.type !== 'GameState') return;
    const before = { ...known };
    Object.assign(known, message.payload.objectStates);
    for (const { type, data } of message.payload.events ?? []) {
      if (type !== 'actor_hit') continue;
      const [victim, attacker] = [known[data.objectID], known[data.attackerID]];
      hits.push({ name: victim?.name, by: attacker?.kind, damage: data.damage, from: before[data.objectID]?.h, to: victim?.h });
    }
  }));
  return hits;
}

// Strikes at the enemy, which comes by itself, until its health has fallen below a value
const strikeUntilBelow = (page, name, health) => expect.poll(async () => {
  await strikeInReach(page, name, FIRST_ENEMY);
  return (await firstEnemy(page)).h;
}, { intervals: [150], timeout: 15_000 }).toBeLessThan(health);

test('two players in one world kill an enemy together, on a map larger than the screen', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  for (const page of [alice, bob]) {
    await expectPlayers(page, ['Alice', 'Bob']);
    const { canvas, world } = await page.evaluate(() => {
      const { canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
      return { canvas: { x: canvasSizeX, y: canvasSizeY }, world: { x: gameStateManager.worldSizeX, y: gameStateManager.worldSizeY } };
    });
    expect(canvas).toEqual({ x: 800, y: 600 });
    expect(world).toEqual(WORLD);
  }
  await expectShown([alice, bob], 'Kills: 0');

  await Promise.all([walkTo(alice, 'Alice', 'x', GATE_X), walkTo(bob, 'Bob', 'x', GATE_X)]);
  const { mh } = await firstEnemy(alice);
  // Each of them strikes it. The enemy sees neither die: it takes six blows
  await strikeUntilBelow(bob, 'Bob', mh);
  await expect.poll(async () => (await firstEnemy(alice)).h).toBeLessThan(mh);
  await strikeUntilBelow(alice, 'Alice', 1);

  // Both see it dead, by both, and both have the kill
  await expectShown([alice, bob], 'Bob', ' + ', 'Alice', 'Skeleton', 'Kills: 1');
  for (const page of [alice, bob]) {
    expect((await firstEnemy(page)).dead).toBe(true);
    expect((await heldObjects(page, 'hero')).map(({ kills }) => kills)).toEqual([1, 1]);
  }
});

test('the camera follows the hero, which gets updates of what is near only', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const watcher = await joinAsSpectator(newPlayerPage, 'Watcher', room);
  await expect.poll(async () => (await heldObjects(watcher, 'enemy')).length).toBe(ENEMIES);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  expect(await camera(alice)).toEqual({ x: 0, y: 0 });
  const nearStart = (await heldObjects(alice, 'enemy')).map(({ id }) => id);
  expect(nearStart).toContain(FIRST_ENEMY);
  expect(nearStart.length).toBeLessThan(ENEMIES);

  // South through the other gate of the camp, away from the enemies in the east
  await walkTo(alice, 'Alice', 'x', 245);
  await walkTo(alice, 'Alice', 'y', 640);
  // The hero still walks for a moment after the key is up, so each look at a camera reads her place anew
  const cameraOffBy = async (page) => {
    const { y } = await heroOf(alice, 'Alice');
    return Math.abs((await camera(page)).y - (y - 300));
  };
  await expect.poll(() => cameraOffBy(alice)).toBeLessThanOrEqual(2);
  const { x } = await heroOf(alice, 'Alice');
  expect((await camera(alice)).x).toBe(Math.max(0, Math.round(x - 400)));
  // The first enemy has left the area, and others have come into it
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ id }) => id)).not.toContain(FIRST_ENEMY);
  expect((await heldObjects(alice, 'enemy')).some(({ id }) => !nearStart.includes(id))).toBe(true);
  // The spectator follows the hero, and has them all
  await expect.poll(() => cameraOffBy(watcher)).toBeLessThanOrEqual(2);
  expect(await heldObjects(watcher, 'enemy')).toHaveLength(ENEMIES);
});

test('a hero that touched a fire dies and comes back there with its health', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await walkTo(alice, 'Alice', 'x', FIRE.x + 20);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).cp).toBe('checkpoint-8-8');

  await walkTo(alice, 'Alice', 'x', GATE_X);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).h, { timeout: 15_000 }).toBeLessThan(100);
  await expect.poll(() => shownTexts(alice), { timeout: 20_000 }).toContain('You died');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dead, { timeout: 10_000 }).toBe(false);
  const back = await heroOf(alice, 'Alice');
  expect(back.h).toBe(100);
  expect(Math.hypot(back.x - FIRE.x, back.y - FIRE.y)).toBeLessThan(80);
});

test('a hero walks in all directions with its keys, also diagonally, and a wall stops it', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const start = await heroOf(alice, 'Alice');
  await alice.keyboard.down('w');
  await alice.keyboard.down('a');
  await expect.poll(async () => {
    const { x, y } = await heroOf(alice, 'Alice');
    return x < start.x - 40 && y < start.y - 40;
  }).toBe(true);
  // Into the corner of the camp, whose walls end at 80 px
  await expect.poll(async () => {
    const { x, y, rad } = await heroOf(alice, 'Alice');
    return [Math.round(x - rad), Math.round(y - rad)];
  }).toEqual([80, 80]);
  await alice.keyboard.up('w');
  await alice.keyboard.up('a');
});

test('AC2.1: the lobby offers the arena, with a skeleton, an archer and a brute', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await openCreateForm(alice);
  await expect(alice.getByLabel('Select Map').getByRole('option', { name: 'The Arena' })).toHaveCount(1);
  await startGame(alice, 'Alice', ARENA_MAP);
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ kind, name }) => [kind, name]).sort())
    .toEqual([['archer', 'Archer'], ['brute', 'Brute'], ['skeleton', 'Skeleton']]);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  // All of the map is on the canvas
  expect(await alice.evaluate(() => {
    const { canvasSizeX, canvasSizeY, gameStateManager: { worldSizeX, worldSizeY } } = window.gameInstance;
    return [canvasSizeX, canvasSizeY, worldSizeX, worldSizeY];
  })).toEqual([800, 600, 800, 600]);
});

test('AC3.2: a bolt and a charge hurt a hero who stands still, and another player sees the bolt fly', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const hits = noteHits(alice);
  const room = await createGame(alice, 'Alice', ARENA_MAP);
  const bob = await joinGame(newPlayerPage, 'Bob', room);

  // The same bolt in two places in Bob's page, further on along its way
  const flight = await bob.waitForFunction(() => {
    const { gameObjects } = window.gameInstance.gameStateManager;
    window.boltsSeen ??= {};
    for (const { serverState: bolt } of Object.values(gameObjects)) {
      if (bolt.objectType !== 'bolt') continue;
      const first = window.boltsSeen[bolt.id] ??= bolt;
      const [x, y] = [bolt.x - first.x, bolt.y - first.y];
      if (Math.hypot(x, y) > 40) return { dir: bolt.dir, way: Math.atan2(y, x) };
    }
    return null;
  }, null, { timeout: 20_000 });
  const { dir, way } = await flight.jsonValue();
  expect(way).toBeCloseTo(dir, 3);

  // Alice never moves. She loses what the bolt and the charge take, on top of what else hits her then
  const lost = (by) => hits.filter(hit => hit.name === 'Alice' && hit.by === by && hit.from - hit.to >= hit.damage).map(({ damage }) => damage);
  await expect.poll(() => lost('archer'), { timeout: 20_000 }).toContain(15);
  await expect.poll(() => lost('brute'), { timeout: 20_000 }).toContain(35);
});

// Where on the page the canvas shows a point of the canvas, in game pixels
const onPage = (page, point) => page.evaluate(({ x, y }) => {
  const { canvas, canvasSizeX, canvasSizeY } = window.gameInstance;
  const rect = canvas.getBoundingClientRect();
  return {
    x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
    y: rect.top + canvas.clientTop + y * canvas.clientHeight / canvasSizeY,
  };
}, point);

// How many pixels of the canvas near a point are of the red of the reticle sprite
const reticlePixels = (page, point) => page.evaluate(({ x, y }) => new Promise((resolve) => {
  // The game has requested its callback for this frame first, so it has drawn when this one runs
  requestAnimationFrame(() => {
    const { ctx } = window.gameInstance;
    const [from, to] = [-16, 16].map(by => ctx.getTransform().transformPoint({ x: x + by, y: y + by }));
    const { data } = ctx.getImageData(from.x, from.y, to.x - from.x, to.y - from.y);
    let count = 0;
    for (let i = 0; i < data.length; i += 4) {
      if (data[i] === 0xd6 && data[i + 1] === 0x45 && data[i + 2] === 0x45) count++;
    }
    resolve(count);
  });
}), point);

test('AC2.1: a player starts in the Vale that the lobby has chosen, walks, strikes, and sees the reticle and the controls', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await openCreateForm(alice);
  await expect(alice.getByLabel('Select Map')).toHaveValue('vale');
  await alice.getByLabel('Room Name').fill('Browser test');
  await alice.getByLabel('Your Name').fill('Alice');
  await alice.getByRole('button', { name: 'Start Game' }).click();
  await expectPlayerMoves(alice, 'Alice');

  // On open ground of the camp, where nothing else is red
  const target = { x: 330, y: 120 };
  expect(await reticlePixels(alice, target)).toBe(0);
  const { x, y } = await onPage(alice, target);
  await alice.mouse.move(x, y);
  await expect.poll(() => reticlePixels(alice, target)).toBeGreaterThan(0);
  await expect(alice.locator('canvas')).toHaveCSS('cursor', 'none');

  // A left click strikes towards it
  await expectStrikes(alice, 'Alice', () => alice.mouse.click(x, y));
  const hero = await heroOf(alice, 'Alice');
  expect(hero.dir).toBeCloseTo(Math.atan2(target.y - hero.y, target.x - hero.x), 1);

  await alice.getByText('Controls', { exact: true }).click();
  for (const text of ['W, A, S and D to walk', 'to strike where you point', 'Space to roll where you walk', 'to pick up a weapon, Q for your next weapon']) {
    await expect(alice.getByText(text)).toBeVisible();
  }
});

test('the page shows the game master and no bots', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect(alice.getByText('Game master:')).toBeVisible();
  await expect(alice.getByRole('region', { name: 'Bots' })).toHaveCount(0);
});
