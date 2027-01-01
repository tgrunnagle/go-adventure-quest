import { expect, heldObjects, heroOf, startTwoPlayerGame, test } from './game.js';
import {
  aimAtEnemy, aimBy, BOW, drawnPlayers, enemyOf, holdKeys, letGo, onPage, runAlong, SKELETON, STRIKE_FROM_PX, strikeInReach, walkTo, walkToPlace, weaponOf,
} from './quest.js';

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

// Notes in the page, each frame from now on, how high above its shadow the arrow of a hero is drawn, in game pixels, by its ID
const noteArrows = (page) => page.evaluate(() => {
  window.arrows = {};
  const { gameStateManager, ctx } = window.gameInstance;
  const draw = gameStateManager.drawWorld;
  // Where the method of a bolt that draws one part of it puts that part on the canvas
  const noteWhere = (bolt, method, painter, places) => {
    bolt[method] = (...args) => {
      ctx[painter] = (...shape) => {
        const { e, f } = ctx.getTransform();
        places[method] = { x: e, y: f };
        CanvasRenderingContext2D.prototype[painter].apply(ctx, shape);
      };
      Object.getPrototypeOf(bolt)[method].apply(bolt, args);
      delete ctx[painter];
    };
  };
  gameStateManager.drawWorld = function (...args) {
    const noted = Object.values(this.gameObjects).filter(({ serverState }) => serverState.objectType === 'bolt' && serverState.fac === 'heroes')
      .map((bolt) => {
        const places = {};
        noteWhere(bolt, 'renderGround', 'ellipse', places);
        noteWhere(bolt, 'render', 'drawImage', places);
        return { bolt, places };
      });
    const gamePx = ctx.getTransform().d;
    draw.apply(this, args);
    for (const { bolt, places: { renderGround: shadow, render: arrow } } of noted) {
      delete bolt.renderGround;
      delete bolt.render;
      if (shadow && arrow) (window.arrows[bolt.serverState.id] ??= []).push({ height: (shadow.y - arrow.y) / gamePx, aside: (arrow.x - shadow.x) / gamePx });
    }
  };
});

// Notes in the page for each click how far it is above the feet of the skeleton, in game pixels, where that stands from the
// hero on the screen, and whether it has seen the hero
const noteClicks = (page, name, id) => page.evaluate(([name, id]) => {
  window.clicks = [];
  window.addEventListener('mousedown', ({ clientY }) => {
    const { canvas, canvasSizeY, gameStateManager: { camera, gameObjects } } = window.gameInstance;
    const [feet, hero] = [gameObjects[id], Object.values(gameObjects).find(({ serverState }) => serverState.name === name)]
      .map(actor => camera.toCanvas(actor.place(performance.now())));
    const { top } = canvas.getBoundingClientRect();
    const mouseY = (clientY - top - canvas.clientTop) * canvasSizeY / canvas.clientHeight;
    window.clicks.push({ height: feet.y - mouseY, offX: feet.x - hero.x, offY: feet.y - hero.y, isSeen: gameObjects[id].serverState.eng });
  }, { capture: true });
}, [name, id]);

// How high over its feet the head of the skeleton is clicked, and how high the server lets an arrow fly at most. Towards
// the ground below the mouse an arrow would pass the skeleton 25 px from its middle, and it hits up to 19 px from that
const [HEAD_PX, MAX_PX] = [31, 32];

test('AC1.1 and AC2.1 of the aim at a figure: an arrow shot at the head of a skeleton to the side hits it, and flies that high on both pages', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await walkToPlace(alice, 'Alice', BOW);
  await alice.keyboard.press('e');
  const alicesId = (await heroOf(alice, 'Alice')).id;
  await expect.poll(async () => (await heldObjects(alice, 'item')).find(({ kind }) => kind === 'bow')?.own).toBe(alicesId);
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('bow');
  for (const page of [alice, bob]) await noteArrows(page);
  await noteClicks(alice, 'Alice', SKELETON);

  // Out of the south gate to where the skeleton stands straight to the right on the screen, in reach of the bow but too far
  // away to see her. One that came to her would walk into a bad shot too. She shoots one arrow
  await runAlong(alice, 'Alice', [{ x: 240, y: 300 }, { x: 240, y: 380 }, { x: 390, y: 410 }]);
  // Until she stands, the camera moves the ground under her mouse
  await expect.poll(() => alice.evaluate((id) => {
    const hero = window.gameInstance.gameStateManager.gameObjects[id];
    const [{ x, y, dx, dy }, drawn] = [hero.serverState, hero.place(performance.now())];
    return dx === 0 && dy === 0 && Math.hypot(drawn.x - x, drawn.y - y) < 0.1;
  }, alicesId)).toBe(true);
  const { x, y, h } = await enemyOf(alice, SKELETON);
  const head = await onPage(alice, { x, y }, HEAD_PX);
  await alice.mouse.click(head.x, head.y);
  for (const page of [alice, bob]) await expect.poll(async () => (await enemyOf(page, SKELETON)).h).toBeLessThan(h);

  const [click, ...others] = await alice.evaluate(() => window.clicks);
  expect(others).toEqual([]);
  expect(click.height).toBeGreaterThan(29);
  expect(click.height).toBeLessThan(MAX_PX);
  expect(click.isSeen).toBe(false);
  expect(click.offX).toBeGreaterThan(200);
  expect(Math.abs(click.offY)).toBeLessThan(0.1 * click.offX);
  // Each page drew it in every frame at the height of the click, over its shadow
  for (const page of [alice, bob]) {
    const arrows = Object.values(await page.evaluate(() => window.arrows));
    expect(arrows).toHaveLength(1);
    for (const { height, aside } of arrows[0]) {
      expect(Math.abs(height - click.height)).toBeLessThan(1);
      expect(Math.abs(aside)).toBeLessThan(1);
    }
  }
});

// How many rings the page draws on the ground around the place of an enemy in its next frame
const ringsAround = (page, id) => page.evaluate((id) => new Promise((resolve) => {
  const { ctx, gameStateManager } = window.gameInstance;
  const draw = gameStateManager.drawWorld;
  gameStateManager.drawWorld = function (canvasCtx, timestamp) {
    delete gameStateManager.drawWorld;
    const rings = new Set();
    let oval = null;
    ctx.beginPath = () => {
      oval = null;
      CanvasRenderingContext2D.prototype.beginPath.call(ctx);
    };
    ctx.ellipse = (...args) => {
      oval = args;
      CanvasRenderingContext2D.prototype.ellipse.apply(ctx, args);
    };
    ctx.stroke = () => {
      if (oval) rings.add(oval);
      CanvasRenderingContext2D.prototype.stroke.call(ctx);
    };
    draw.call(this, canvasCtx, timestamp);
    for (const method of ['beginPath', 'ellipse', 'stroke']) delete ctx[method];
    // Where the ground around its feet is drawn
    const { left, right, bottom } = this.gameObjects[id].bodyBox(timestamp);
    resolve([...rings].filter(([x, y]) => Math.hypot(x - (left + right) / 2, y - bottom) < 1).length);
  };
}), id);

test('AC2.1 of the lock: a player locks a skeleton with Z and hurts it with the mouse behind her hero, and only her page marks it', async ({ newPlayerPage }) => {
  // It can take longer than 15 s on a slow machine: with two pages open the skeleton has to come to her
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  // She locks it from the camp, where it does not see her, so that it cannot strike before all is looked at
  await runAlong(alice, 'Alice', [{ x: 300, y: 200 }]);
  await aimAtEnemy(alice, SKELETON);
  expect(await ringsAround(alice, SKELETON)).toBe(0);
  await alice.keyboard.press('z');
  const pointAway = async () => {
    const [hero, enemy] = [await heroOf(alice, 'Alice'), await enemyOf(alice, SKELETON)];
    const [offX, offY] = [enemy.x - hero.x, enemy.y - hero.y];
    // To the other side of her hero, where her sword does not reach the skeleton
    await aimBy(alice, 'Alice', -offX, -offY);
    return Math.hypot(offX, offY) - enemy.rad;
  };
  await pointAway();
  await expect.poll(() => ringsAround(alice, SKELETON)).toBe(1);
  expect(await ringsAround(bob, SKELETON)).toBe(0);

  await walkTo(alice, 'Alice', 'x', 440);
  const { mh } = await enemyOf(alice, SKELETON);
  await expect.poll(async () => {
    if (await pointAway() < STRIKE_FROM_PX) {
      await alice.mouse.down();
      await alice.mouse.up();
    }
    return (await enemyOf(bob, SKELETON)).h;
  }, { intervals: [100], timeout: 15_000 }).toBeLessThan(mh);
});
