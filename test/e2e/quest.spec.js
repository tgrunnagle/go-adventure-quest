import {
  createGame, expect, expectPlayerMoves, expectPlayers, expectShown, expectStrikes, heldObjects, heroOf, joinGame,
  openCreateForm, openMenu, startTwoPlayerGame, test,
} from './game.js';
import { aimBy, allEnemies, drawnFigure, enemyOf, expectLooksTowards, runAlong, strikeInReach, walkTo, walkToPlace, weaponOf } from './quest.js';

// What of the quest's first map lies on the way of the tests: the start in a walled camp, and an
// enemy outside its gate to the east, all on open ground at the same height
const WORLD = { x: 2000, y: 1500 };
const GATE_X = 440;
const FIRST_ENEMY = 'enemy-30-9';
const SOUTH_OF_CAMP = 'enemy-5-28';
const ENEMIES = 15;

// A map of 800x600 with a skeleton, an archer and a brute, all of which see the start
const ARENA_MAP = 'arena';

// What a window of the shape 16:9 shows of a map
const VIEW = { x: 800, y: 450 };

const firstEnemy = (page) => enemyOf(page, FIRST_ENEMY);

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
  // Each of them strikes it. The enemy sees neither die: it takes six blows or seven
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

test('a hero gets updates of what is near only, also after a walk', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  expect(await allEnemies(alice)).toHaveLength(ENEMIES);
  const nearStart = (await heldObjects(alice, 'enemy')).map(({ id }) => id);
  expect(nearStart).toEqual(expect.arrayContaining([FIRST_ENEMY, SOUTH_OF_CAMP]));
  expect(nearStart.length).toBeLessThan(ENEMIES);

  // Out of the south gate of the camp and to the east, too fast for the enemies on the way
  await runAlong(alice, 'Alice', [{ x: 250, y: 290 }, { x: 255, y: 364 }, { x: 1100, y: 364 }]);
  // An enemy near the start has left the area, and others have come into it
  await expect.poll(async () => (await heldObjects(alice, 'enemy')).map(({ id }) => id)).not.toContain(SOUTH_OF_CAMP);
  expect((await heldObjects(alice, 'enemy')).some(({ id }) => !nearStart.includes(id))).toBe(true);
  // The page still has only some of them
  expect((await heldObjects(alice, 'enemy')).length).toBeLessThan(ENEMIES);
  expect(await allEnemies(alice)).toHaveLength(ENEMIES);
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

// Notes of each frame that a page draws from now on what it shows of the attacks of a hero: the part that the state says and
// its length, the part of the clip, and the angle of the weapon, by frame in window.attackFrames
const noteAttackFrames = (page, name) => page.evaluate((name) => {
  window.attackFrames = [];
  // The game requested its callback for this frame first, so it has already drawn when this one runs
  const note = () => {
    requestAnimationFrame(note);
    const hero = Object.values(window.gameInstance.gameStateManager.gameObjects)
      .find(({ serverState }) => serverState.objectType === 'hero' && serverState.name === name);
    if (!hero) return;
    const { sw, partMs } = hero.serverState;
    window.attackFrames.push({ sw, partMs, clip: hero.animation.part, angle: hero.weaponPose(hero.shown.sw, hero.animation.progress).angle });
  };
  requestAnimationFrame(note);
}, name);

// The frames of the first attack that a page has noted from its wind-up to its blow: those of the wind-up, and the first one
// after it. The enemies of the Arena can kill a hero in a wind-up, which then has no blow
const firstAttack = (page) => page.evaluate(() => {
  const frames = window.attackFrames;
  const blow = frames.findIndex(({ sw }, i) => sw === 'recovery' && frames[i - 1]?.sw === 'windup');
  if (blow < 0) return null;
  const before = frames.slice(0, blow).findLastIndex(({ sw }) => sw !== 'windup');
  return { windup: frames.slice(before + 1, blow), next: frames[blow] };
});

// Issue 106
test('AC2.1: each of two players sees the other strike as fast as the weapon is, a sword and a longsword, and no blow before it falls', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice', ARENA_MAP);
  await walkToPlace(alice, 'Alice', { x: 210, y: 270 }); // Where the longsword lies
  await alice.keyboard.press('e');
  await expect.poll(async () => (await heldObjects(alice, 'item')).find(({ kind }) => kind === 'longsword').own).not.toBe('');
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('longsword');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expect.poll(() => weaponOf(bob, 'Alice')).toBe('longsword');
  await expect.poll(() => weaponOf(alice, 'Bob')).toBe('sword');

  await Promise.all([[alice, bob, 'Alice', 240], [bob, alice, 'Bob', 140]].map(async ([page, watcher, name, windupMs]) => {
    await noteAttackFrames(watcher, name);
    await aimBy(page, name, 100, 0);
    await expect.poll(async () => {
      await page.mouse.down();
      await page.mouse.up();
      return firstAttack(watcher);
    }, { intervals: [500] }).not.toBeNull();
    const { windup, next } = await firstAttack(watcher);
    for (const frame of windup) expect(frame).toMatchObject({ partMs: windupMs, clip: 'windup' });
    // The weapon goes up in all of them: a blow would bring it back
    const angles = windup.map(({ angle }) => angle);
    expect(angles).toEqual([...angles].sort((a, b) => b - a));
    expect(next.clip).toBe('recovery');
  }));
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

// How many pixels of the canvas near a point are of the light colour of the reticle sprite, which nothing else has
const reticlePixels = (page, point) => page.evaluate(({ x, y }) => new Promise((resolve) => {
  // The game has requested its callback for this frame first, so it has drawn when this one runs
  requestAnimationFrame(() => {
    const { ctx } = window.gameInstance;
    const [from, to] = [-16, 16].map(by => ctx.getTransform().transformPoint({ x: x + by, y: y + by }));
    const { data } = ctx.getImageData(from.x, from.y, to.x - from.x, to.y - from.y);
    let count = 0;
    for (let i = 0; i < data.length; i += 4) {
      if (data[i] === 0xff && data[i + 1] === 0xe2 && data[i + 2] === 0xb0) count++;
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

  // In the camp, up to the right of the hero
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

test('a hero turns to eight sides as its player points around, and the other player sees the same', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const seen = [];
  for (let i = 0; i < 8; i++) {
    const angle = i * Math.PI / 4;
    await aimBy(alice, 'Alice', 100 * Math.cos(angle), 100 * Math.sin(angle));
    await expect.poll(async () => {
      seen[i] = await drawnFigure(alice, 'Alice');
      return !seen.slice(0, i).includes(seen[i]);
    }).toBe(true);
    await expect.poll(() => drawnFigure(bob, 'Alice')).toBe(seen[i]);
  }
  expect(new Set(seen).size).toBe(8);
  for (const figure of seen) expect(figure).toMatch(/^\d+,\d+,32,36,/);
});

test('the page shows the game master and no bots', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await openMenu(alice);
  await expect(alice.getByText('Game master:')).toBeVisible();
  await expect(alice.getByRole('region', { name: 'Bots' })).toHaveCount(0);
});
