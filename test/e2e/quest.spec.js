import {
  createGame, expect, expectPlayerMoves, expectPlayers, expectShown, expectStrikes, heldObjects, heroOf, joinGame,
  openCreateForm, openMenu, shownTexts, test,
} from './game.js';
import { allEnemies, enemyOf, expectLooksTowards, onPage, runAlong, strikeInReach, walkTo, walkToPlace } from './quest.js';

// What of the quest's first map lies on the way of the tests: the start in a walled camp with a
// fire, and an enemy outside its gate to the east, all on open ground at the same height
const WORLD = { x: 2000, y: 1500 };
const FIRE = { x: 170, y: 170 };
const GATE_X = 440;
const FIRST_ENEMY = 'enemy-30-9';
const SOUTH_OF_CAMP = 'enemy-5-28';
const ENEMIES = 15;

// A map of 800x600 with a skeleton, an archer and a brute, all of which see the start
const ARENA_MAP = 'arena';

// What a window of the shape 16:9 shows of a map
const VIEW = { x: 800, y: 450 };

const firstEnemy = (page) => enemyOf(page, FIRST_ENEMY);

// How far the hero is from the middle of the window
const offMiddle = async (page, name) => {
  const [{ x, y }, { width, height }] = [await onPage(page, await heroOf(page, name)), page.viewportSize()];
  return Math.hypot(x - width / 2, y - height / 2);
};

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
    expect(canvas).toEqual(VIEW);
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
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  expect(await allEnemies(alice)).toHaveLength(ENEMIES);
  expect(await offMiddle(alice, 'Alice')).toBeLessThan(3);
  const nearStart = (await heldObjects(alice, 'enemy')).map(({ id }) => id);
  expect(nearStart).toEqual(expect.arrayContaining([FIRST_ENEMY, SOUTH_OF_CAMP]));
  expect(nearStart.length).toBeLessThan(ENEMIES);

  // Out of the south gate of the camp and to the east, too fast for the enemies on the way
  await runAlong(alice, 'Alice', [{ x: 250, y: 290 }, { x: 255, y: 364 }, { x: 1100, y: 364 }]);
  await expect.poll(() => offMiddle(alice, 'Alice')).toBeLessThan(3);
  // An enemy near the start has left the area, and others have come into it
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ id }) => id)).not.toContain(SOUTH_OF_CAMP);
  expect((await heldObjects(alice, 'enemy')).some(({ id }) => !nearStart.includes(id))).toBe(true);
  // The page still has only some of them
  expect((await heldObjects(alice, 'enemy')).length).toBeLessThan(ENEMIES);
  expect(await allEnemies(alice)).toHaveLength(ENEMIES);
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

test('W leads a hero straight up on the screen, into the corner of the camp, whose walls stop it', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const start = await heroOf(alice, 'Alice');
  await alice.keyboard.down('w');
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
});

test('AC2.1: the arena has a skeleton, an archer and a brute', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', ARENA_MAP);
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ kind, name }) => [kind, name]).sort())
    .toEqual([['archer', 'Archer'], ['brute', 'Brute'], ['skeleton', 'Skeleton']]);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  expect(await alice.evaluate(() => {
    const { canvasSizeX, canvasSizeY, gameStateManager: { worldSizeX, worldSizeY } } = window.gameInstance;
    return [canvasSizeX, canvasSizeY, worldSizeX, worldSizeY];
  })).toEqual([VIEW.x, VIEW.y, 800, 600]);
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

// Where on the page a point of the canvas is, in game pixels
const canvasOnPage = (page, point) => page.evaluate(({ x, y }) => {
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

test('AC2.1: a player starts in the Vale, walks, strikes, and sees the reticle and the controls', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await openCreateForm(alice);
  await alice.getByLabel('World Name').fill('Browser test');
  await alice.getByLabel('Your Name').fill('Alice');
  await alice.getByRole('button', { name: 'Start Game' }).click();
  await expectPlayerMoves(alice, 'Alice');

  // In the camp, up to the right of the hero, where nothing else is red
  const target = { x: 460, y: 180 };
  expect(await reticlePixels(alice, target)).toBe(0);
  const { x, y } = await canvasOnPage(alice, target);
  await alice.mouse.move(x, y);
  await expect.poll(() => reticlePixels(alice, target)).toBeGreaterThan(0);
  await expect(alice.locator('canvas')).toHaveCSS('cursor', 'none');

  // A left click strikes towards it
  await expectStrikes(alice, 'Alice', () => alice.mouse.click(x, y));
  await expectLooksTowards(alice, 'Alice', { x, y });

  await (await openMenu(alice)).getByText('Controls', { exact: true }).click();
  for (const text of ['W, A, S and D to walk', 'to strike where you point', 'Space to roll where you walk', 'to pick up a weapon, Q for your next weapon']) {
    await expect(alice.getByText(text)).toBeVisible();
  }
});

test('the page shows the game master and no bots', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await openMenu(alice);
  await expect(alice.getByText('Game master:')).toBeVisible();
  await expect(alice.getByRole('region', { name: 'Bots' })).toHaveCount(0);
});
