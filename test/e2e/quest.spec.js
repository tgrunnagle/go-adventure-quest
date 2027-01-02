import {
  createGame, expect, expectPlayerMoves, expectPlayers, expectShown, expectStrikes, heldObjects, heroOf, joinGame,
  openCreateForm, openMenu, startTwoPlayerGame, test,
} from './game.js';
import {
  aimBy, allEnemies, AT_WALL, enemyOf, expectLooksTowards, goOutside, lastFigure, noteFigures, notedFigures, runAlong, SKELETON, strikeInReach, walkTo, walkToPlace, weaponOf,
} from './quest.js';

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
// its length, the part of the clip, and the number of its frame, by frame in window.attackFrames
const noteAttackFrames = (page, name) => page.evaluate((name) => {
  window.attackFrames = [];
  // The game requested its callback for this frame first, so it has already drawn when this one runs
  const note = () => {
    requestAnimationFrame(note);
    const hero = Object.values(window.gameInstance.gameStateManager.gameObjects)
      .find(({ serverState }) => serverState.objectType === 'hero' && serverState.name === name);
    if (!hero) return;
    const { sw, partMs } = hero.serverState;
    window.attackFrames.push({ sw, partMs, clip: hero.animation.part, frame: hero.pictureAt(hero.direction() ?? 0).frame });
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
    // The weapon goes up in all of them, in the first four frames of the clip: a blow is in a later one
    const frames = windup.map(({ frame }) => frame);
    expect(frames).toEqual([...frames].sort((a, b) => a - b));
    expect(frames.at(-1)).toBeLessThan(4);
    expect(next.clip).toBe('recovery');
    expect(next.frame).toBeGreaterThanOrEqual(4);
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
  for (const page of [alice, bob]) await noteFigures(page, 'Alice');
  // The direction of her body, of the eight that a hero stands in
  const sideOn = async (page) => {
    const body = (await lastFigure(page, 'Alice'))?.layers.find(({ layer }) => layer === 'hero');
    return body && `${body.clip} ${body.direction}`;
  };
  for (let i = 0; i < 8; i++) {
    const angle = i * Math.PI / 4;
    await aimBy(alice, 'Alice', 100 * Math.cos(angle), 100 * Math.sin(angle));
    for (const page of [alice, bob]) await expect.poll(() => sideOn(page)).toBe(`stand ${i}`);
  }
});

// The steps of two directions on the ground, in radians, from one to the other
const apart = (a, b) => Math.abs(Math.atan2(Math.sin(a - b), Math.cos(a - b)));

// Whether a figure that noteFigures() has noted is one body that does what the page shows and looks there, with nothing but its
// sword, which is in the same frame as the body and at the same place
function isRight({ dir, sw, layers }) {
  const bodies = layers.filter(({ layer }) => layer === 'hero');
  if (bodies.length !== 1) return false;
  const [body] = bodies;
  const fits = layers.every(({ layer, ...at }) => (
    ['hero', 'sword'].includes(layer) && ['clip', 'direction', 'frame', 'x', 'y'].every(key => at[key] === body[key])));
  // Of eight directions the last one stays until the hero has turned some degrees further than half the way to the next
  const most = (body.directions === 16 ? 11.25 : 22.5 + 8) * Math.PI / 180;
  return fits && (body.clip === 'strike') === (sw !== '') && apart(dir, body.direction * 2 * Math.PI / body.directions) <= most + 1e-6;
}

// Issue 108
test('AC1.1: two players fight in the Vale, and each sees the other stand, walk and strike where it looks, with its weapon in its hand', async ({ newPlayerPage }) => {
  // It takes longer than 15 s, as both walk out of the camp to an enemy
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const pairs = [[alice, bob, 'Alice'], [bob, alice, 'Bob']];
  for (const [page, watcher, name] of pairs) for (const each of [page, watcher]) await noteFigures(each, name);
  const { mh } = await enemyOf(alice, SKELETON);
  for (const [page, , name] of pairs) await goOutside(page, name, AT_WALL);
  for (const [page, , name] of pairs) {
    await expect.poll(async () => {
      await strikeInReach(page, name, SKELETON);
      // Also if the other one has killed the skeleton: a strike hits nothing then
      if ((await enemyOf(page, SKELETON)).dead) {
        await aimBy(page, name, 60, 0);
        await page.mouse.down();
        await page.mouse.up();
      }
      return (await notedFigures(page, name)).some(({ sw }) => sw === 'recovery');
    }, { intervals: [100], timeout: 15_000 }).toBe(true);
  }
  await expect.poll(async () => (await enemyOf(bob, SKELETON)).h).toBeLessThan(mh);

  const clips = (figures) => new Set(figures.flatMap(({ layers }) => layers.map(({ clip }) => clip)));
  for (const [page, watcher, name] of pairs) {
    for (const each of [watcher, page]) {
      await expect.poll(async () => [...clips(await notedFigures(each, name))]).toEqual(expect.arrayContaining(['stand', 'walk', 'strike']));
      const figures = await notedFigures(each, name);
      // One assertion for all of the many frames, as each one takes time in the trace
      expect(figures.filter(figure => !isRight(figure))).toEqual([]);
      expect(figures.filter(({ layers }) => layers.some(({ layer }) => layer === 'sword')).length).toBeGreaterThan(0);
    }
  }
});

test('the page shows the game master and no bots', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await openMenu(alice);
  await expect(alice.getByText('Game master:')).toBeVisible();
  await expect(alice.getByRole('region', { name: 'Bots' })).toHaveCount(0);
});
