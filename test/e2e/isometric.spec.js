import { expect, heroOf, startTwoPlayerGame, test } from './game.js';
import { aimBy, drawnPlayers, enemyOf, holdKeys, letGo, onPage, runAlong, SKELETON, strikeInReach, walkTo } from './quest.js';

// Test of #90: the game is seen from an angle, with walls that stand up. This is its main path. The unit tests of the page
// have the rest: isometric.test.mjs the projection, the order and the walls, and input.test.mjs all keys and the pointer

// How solid the cells of walls are that cover a hero: those that share a part of the screen with it and are nearer to the viewer
const wallsBefore = (page, name) => page.evaluate((name) => {
  const { gameObjects, walls } = window.gameInstance.gameStateManager;
  const hero = Object.values(gameObjects).find(({ serverState }) => serverState.name === name);
  const [box, { x, y }] = [hero.bodyBox(performance.now()), hero.place(performance.now())];
  return [...new Set(walls.pieces.filter(piece => piece.depth > x + y && piece.covers(box)).map(({ alpha }) => alpha))];
}, name);

test('AC1.1, AC2.1, AC2.2 and AC3.1: a hero walks, hides behind a wall and strikes on a slanted ground', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const alicesPlace = async (page) => {
    const { x, y } = await heroOf(page, 'Alice');
    return onPage(page, { x, y });
  };
  // Bob stands, so his page shows where she goes on the screen: A leads her to the left. She begins far from the walls of the
  // camp, and ends at the same place of the ground on both pages
  await runAlong(alice, 'Alice', [{ x: 250, y: 190 }]);
  await expect.poll(async () => {
    const { dx, dy } = await heroOf(bob, 'Alice');
    return [dx, dy];
  }).toEqual([0, 0]);
  const start = await alicesPlace(bob);
  let way;
  await holdKeys(alice, 'a');
  await expect.poll(async () => {
    const at = await alicesPlace(bob);
    way = { x: at.x - start.x, y: at.y - start.y };
    return Math.hypot(way.x, way.y);
  }, { intervals: [30] }).toBeGreaterThan(50);
  await letGo(alice);
  expect(-way.x / Math.hypot(way.x, way.y)).toBeGreaterThan(0.97);
  await expect.poll(async () => {
    const [here, there] = [await heroOf(alice, 'Alice'), await heroOf(bob, 'Alice')];
    return here.dx === 0 && here.dy === 0 && Math.hypot(here.x - there.x, here.y - there.y) < 1;
  }).toBe(true);
  const { width, height } = alice.viewportSize();
  await expect.poll(async () => {
    const { x, y } = await alicesPlace(alice);
    return Math.hypot(x - width / 2, y - height / 2);
  }).toBeLessThan(3);

  // North of the south wall of the camp, which covers her. Both see her through it
  await runAlong(alice, 'Alice', [{ x: 150, y: 300 }]);
  for (const page of [alice, bob]) {
    await expect.poll(() => wallsBefore(page, 'Alice')).toEqual([0.35]);
    await expect.poll(() => drawnPlayers(page)).toEqual(['Alice', 'Bob']);
  }

  // The mouse points at the body of the skeleton on her page, and Bob sees it hurt
  await runAlong(alice, 'Alice', [{ x: 300, y: 200 }]);
  await walkTo(alice, 'Alice', 'x', 440);
  const { mh } = await enemyOf(alice, SKELETON);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    return (await enemyOf(bob, SKELETON)).h;
  }, { intervals: [100], timeout: 15_000 }).toBeLessThan(mh);
});

// Notes in the page, each frame from now on, how long the sword of a hero is drawn while its blow falls, with the direction
// on the ground in which it strikes, and whether the sword points to a side of the screen
const noteBlades = (page, name) => page.evaluate((name) => {
  window.blades = [];
  const { gameObjects } = window.gameInstance.gameStateManager;
  const heroes = Object.getPrototypeOf(Object.values(gameObjects).find(({ serverState }) => serverState.name === name));
  const { drawWeapon } = heroes;
  heroes.drawWeapon = function (ctx, ...args) {
    const { sw, dir } = this.shown;
    if (this.serverState.name === name && sw === 'recovery') {
      ctx.drawImage = (...image) => {
        const { a, b } = ctx.getTransform();
        window.blades.push({ dir, length: Math.hypot(a, b) * image[7], isLevel: Math.abs(a) > 0.97 * Math.hypot(a, b) });
        CanvasRenderingContext2D.prototype.drawImage.apply(ctx, image);
      };
    }
    drawWeapon.call(this, ctx, ...args);
    delete ctx.drawImage;
  };
}, name);

// What it has noted of the strikes within 20 degrees of a direction on the ground
const bladesAlong = async (page, way) => (await page.evaluate(() => window.blades))
  .filter(({ dir }) => Math.cos(dir - way) > Math.cos(Math.PI / 9));

// On the ground, what is straight up on the screen and what is to the right
const [UP, RIGHT] = [-3 * Math.PI / 4, -Math.PI / 4];

test('AC1.1 of the weapons: a hero hurts a skeleton straight above it, with a sword half as long there as to the side', async ({ newPlayerPage }) => {
  // It takes longer than 15 s: with two pages open she strikes to the side, then leads the skeleton to where it is straight
  // above her, and strikes until both pages have drawn a frame with the sword straight up
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const pages = [alice, bob];
  for (const page of pages) await noteBlades(page, 'Alice');
  // On a busy machine not every strike has a frame in which the sword points to the side
  await expect.poll(async () => {
    await aimBy(alice, 'Alice', 60, -60);
    await alice.mouse.down();
    await alice.mouse.up();
    return Promise.all(pages.map(async page => (await bladesAlong(page, RIGHT)).some(({ isLevel }) => isLevel)));
  }, { intervals: [800] }).toEqual([true, true]);
  const longest = await Promise.all(pages.map(async page => Math.max(...(await bladesAlong(page, RIGHT)).map(({ length }) => length))));

  // The skeleton follows her out of the gate to the north. Then she runs straight down the screen, so that it comes after
  // her from straight above
  const wayToSkeleton = async () => {
    const [hero, { x, y }] = [await heroOf(alice, 'Alice'), await enemyOf(alice, SKELETON)];
    return { distance: Math.hypot(x - hero.x, y - hero.y), dir: Math.atan2(y - hero.y, x - hero.x) };
  };
  const untilNear = (px) => expect.poll(async () => (await wayToSkeleton()).distance, { intervals: [30] }).toBeLessThan(px);
  await runAlong(alice, 'Alice', [{ x: 380, y: 200 }, { x: 440, y: 200 }]);
  await untilNear(100);
  await runAlong(alice, 'Alice', [{ x: 440, y: 80 }]);
  await untilNear(90);
  await runAlong(alice, 'Alice', [{ x: 630, y: 270 }]);
  await untilNear(62);
  expect(Math.cos((await wayToSkeleton()).dir - UP)).toBeGreaterThan(Math.cos(Math.PI / 9));

  const { mh } = await enemyOf(alice, SKELETON);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    const isHurt = (await enemyOf(bob, SKELETON)).h < mh;
    // At its shortest it points straight up
    const shares = await Promise.all(pages.map(async (page, i) => Math.min(...(await bladesAlong(page, UP)).map(({ length }) => length)) / longest[i]));
    return [isHurt, ...shares.map(share => share > 0.45 && share < 0.65)];
  }, { intervals: [100], timeout: 25_000 }).toEqual([true, true, true]);
});
