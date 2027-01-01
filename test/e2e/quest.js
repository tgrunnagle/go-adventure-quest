// What the browser tests of fights and items share
import { expect, expectZone, heldObjects, heroOf } from './game.js';

// The enemies of the whole map, as the server has them. A page itself holds only those near its hero
export async function allEnemies(page) {
  const { url, token } = await page.evaluate(() => {
    const params = new URLSearchParams(window.location.search);
    return {
      url: `${window.APP_CONFIG.BACKEND_API_URL}/api/rooms/${encodeURIComponent(params.get('roomId'))}/state`,
      token: params.get('playerToken'),
    };
  });
  const response = await page.request.get(url, { headers: { 'X-Player-Token': token } });
  expect(response.status()).toBe(200);
  return Object.values((await response.json()).objectStates).filter(({ objectType }) => objectType === 'enemy');
}

export const enemyOf = async (page, id) => (await heldObjects(page, 'enemy')).find(enemy => enemy.id === id);

// The page shows the ground turned: its axes lead down to the right (x) and down to the left (y). These are the keys that
// walk along them, by the signs of the way in x and y
export const KEYS_TO = {
  '0,0': '', '1,0': 'sd', '-1,0': 'wa', '0,1': 'sa', '0,-1': 'wd', '1,1': 's', '-1,-1': 'w', '1,-1': 'd', '-1,1': 'a',
};
// The keys that lead a way over the ground, on the axes on which it is longer than some px
export const keysTo = (offX, offY, px = 0) => KEYS_TO[[offX, offY].map(off => (Math.abs(off) > px ? Math.sign(off) : 0)).join()];

// Where a way over the ground goes on the screen, as project() in frontend/public/Camera.js has it
export const onScreen = ({ x, y }) => ({ x: 0.7 * (x - y), y: 0.35 * (x + y) });

// Holds these walking keys, and no other. The page itself presses them, all at once: on a busy machine a call for each
// takes so long that the hero walks another way until the last one
export const holdKeys = (page, keys) => page.evaluate((keys) => {
  const held = window.heldKeys ?? '';
  window.heldKeys = keys;
  for (const key of held) if (!keys.includes(key)) window.dispatchEvent(new KeyboardEvent('keyup', { key }));
  for (const key of keys) if (!held.includes(key)) window.dispatchEvent(new KeyboardEvent('keydown', { key }));
}, keys);

// Walks along one axis until the hero has passed a place on it
export async function walkTo(page, name, axis, place, { timeoutMs = 15_000 } = {}) {
  const start = (await heroOf(page, name))[axis];
  const isForward = place > start;
  const way = isForward ? 1 : -1;
  await holdKeys(page, axis === 'x' ? keysTo(way, 0) : keysTo(0, way));
  // The page itself lets the keys go: on a busy machine a call to it takes long enough to walk far past the place
  await page.evaluate(([name, axis, place, isForward, timeoutMs]) => new Promise((resolve, reject) => {
    const deadline = Date.now() + timeoutMs;
    const look = () => {
      const at = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState)
        .find(state => state.objectType === 'hero' && state.name === name)?.[axis];
      const isThere = isForward ? at >= place : at <= place;
      if (!isThere && Date.now() < deadline) {
        setTimeout(look, 10);
        return;
      }
      for (const key of window.heldKeys) window.dispatchEvent(new KeyboardEvent('keyup', { key }));
      window.heldKeys = '';
      if (isThere) resolve();
      else reject(new Error(`${name} did not get to ${axis} ${place}, but to ${at}`));
    };
    look();
  }), [name, axis, place, isForward, timeoutMs]);
}

// Walks until the hero stands within 15 px of a place on each axis. When a
// busy page takes it past the place, it goes back
export async function walkToPlace(page, name, place) {
  const isNear = (hero, axis) => Math.abs(hero[axis] - place[axis]) <= 15;
  await expect(async () => {
    for (const axis of ['x', 'y']) {
      if (!isNear(await heroOf(page, name), axis)) await walkTo(page, name, axis, place[axis]);
    }
    await expect.poll(async () => {
      const { dx, dy } = await heroOf(page, name);
      return [dx, dy];
    }, { intervals: [20] }).toEqual([0, 0]);
    const hero = await heroOf(page, name);
    expect([isNear(hero, 'x'), isNear(hero, 'y')]).toEqual([true, true]);
  }).toPass({ intervals: [20], timeout: 20_000 });
}

// Outside the gate of the camp of the Vale, which is open from y = 160 to 240, and the skeleton that stands there
export const OUTSIDE = { x: 480, y: 280 };
export const SKELETON = 'enemy-30-9';
// Against the outer side of the camp's wall below the gate, whose edge is at x = 420. The skeleton sees a hero there
export const AT_WALL = { x: 434, y: 280 };

// Walks out of the camp to where the skeleton comes, and from there to a place, and stops there
export async function goOutside(page, name, place) {
  // A hero in the gate to the south would walk against the side of that gate
  if ((await heroOf(page, name)).y > 300) await walkTo(page, name, 'y', 360);
  await walkTo(page, name, 'x', OUTSIDE.x);
  for (const stop of [OUTSIDE, place]) {
    // Back again if the hero goes too far while the keys are let go
    await expect.poll(async () => {
      const hero = await heroOf(page, name);
      await headFor(page, hero, stop);
      return hero.dx === 0 && hero.dy === 0 && Math.abs(hero.x - stop.x) <= 10 && Math.abs(hero.y - stop.y) <= 10;
    }, { intervals: [30] }).toBe(true);
  }
}

// Points the mouse at an enemy, where the page shows it
export async function aimAtEnemy(page, id) {
  const { x, y } = await enemyOf(page, id);
  const at = await bodyOnPage(page, { x, y });
  await page.mouse.move(at.x, at.y);
}

// The hero of a player in the camp of the Vale walks through the west gate to the Moor, and stands where it arrives
export async function goToMoor(page, name) {
  await walkToPlace(page, name, { x: 110, y: 270 });
  await goThrough(page, name, keysTo(-1, 0), 'The Moor');
}

// The hero of a player in the Moor walks back to the Vale, from near the place where it arrived
export async function goToVale(page, name) {
  await walkToPlace(page, name, { x: 2270, y: 910 });
  await goThrough(page, name, keysTo(1, 0), 'The Vale');
}

// The hero of a player that has just arrived in the Moor walks around the wall beside the arrival, along a way where no
// enemy sees it, to the passage in the north-east, and through it to the Crypt
export async function goToCrypt(page, name) {
  await runAlong(page, name, [{ x: 2270, y: 826 }, { x: 2174, y: 826 }, { x: 2174, y: 130 }, { x: 2290, y: 130 }]);
  await goThrough(page, name, keysTo(1, 0), 'The Crypt');
}

// From the start of the Crypt to near the lever of its gate, past enemies that do not catch who does not stop. With
// CRYPT_LEVER the same as cryptWay in backend/pkg/quest/crypt_test.go, whose test shows that a runner who turns up to
// 400 ms late gets there too
const CRYPT_WAY = [
  [930, 500], [1230, 500], [1230, 640], [1700, 640], [1700, 500], [1890, 500], [1890, 990],
  [1700, 990], [1700, 780], [1100, 780],
].map(([x, y]) => ({ x, y }));
const CRYPT_LEVER = { x: 870, y: 730 };

// Runs a hero from the start of the Crypt to the lever, which takes 17 s
export async function runToLever(page, name) {
  await runAlong(page, name, CRYPT_WAY, { withinPx: 30, timeoutMs: 60_000 });
  // Through the reach of the lever, in which the hero does not have to stop
  await runAlong(page, name, [CRYPT_LEVER], { withinPx: 20 });
}

// Walks through the passage beside a hero until it is in the zone with a name. The page lets the keys go by itself, as
// the hero walks on in the new zone
async function goThrough(page, name, keys, zone) {
  const { roomId } = await page.evaluate(() => window.gameInstance.roomInfo);
  await holdKeys(page, keys);
  await page.evaluate(([name, roomId]) => new Promise((resolve, reject) => {
    const deadline = Date.now() + 10_000;
    const look = () => {
      const { roomInfo, gameStateManager } = window.gameInstance;
      const isThere = roomInfo.roomId !== roomId && Object.values(gameStateManager.gameObjects)
        .some(({ serverState }) => serverState.objectType === 'hero' && serverState.name === name);
      if (!isThere && Date.now() < deadline) {
        setTimeout(look, 10);
        return;
      }
      for (const key of window.heldKeys) window.dispatchEvent(new KeyboardEvent('keyup', { key }));
      window.heldKeys = '';
      if (isThere) resolve();
      else reject(new Error(`${name} did not get through the passage`));
    };
    look();
  }), [name, roomId]);
  await expectZone(page, zone);
}

// Runs a hero from place to place without a stop, within withinPx on each axis. The page itself presses the keys: on a
// busy machine each call to it takes so long that the hero would stop, or run far past a turn. A long way needs a
// timeout of its own. Stops with an error if the hero dies
export async function runAlong(page, name, places, { withinPx = 10, timeoutMs = 20_000 } = {}) {
  await page.evaluate(([name, places, KEYS_TO, withinPx, timeoutMs]) => new Promise((resolve, reject) => {
    const deadline = Date.now() + timeoutMs;
    const held = new Set();
    const hold = (wanted) => {
      for (const key of ['w', 'a', 's', 'd']) {
        if (wanted.includes(key) === held.has(key)) continue;
        window.dispatchEvent(new KeyboardEvent(held.has(key) ? 'keyup' : 'keydown', { key }));
        if (!held.delete(key)) held.add(key);
      }
    };
    let left = places;
    const look = () => {
      const { x, y, dead } = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState)
        .find(state => state.objectType === 'hero' && state.name === name);
      const isAt = (place) => Math.abs(place.x - x) <= withinPx && Math.abs(place.y - y) <= withinPx;
      while (left.length > 0 && isAt(left[0])) left = left.slice(1);
      if (left.length === 0 || dead || Date.now() > deadline) {
        hold('');
        if (left.length === 0) resolve();
        else if (dead) reject(new Error(`${name} died at ${x}, ${y}`));
        else reject(new Error(`${name} did not get to ${JSON.stringify(left[0])}, but to ${x}, ${y}`));
        return;
      }
      const [offX, offY] = [left[0].x - x, left[0].y - y];
      hold(KEYS_TO[[offX, offY].map(off => (Math.abs(off) > 10 ? Math.sign(off) : 0)).join()]);
      setTimeout(look, 10);
    };
    look();
  }), [name, places, KEYS_TO, withinPx, timeoutMs]);
}

// The weapons in the camp of the Vale, where players start
export const BOW = { x: 230, y: 270 };
export const LONGSWORD = { x: 330, y: 270 };

export const weaponOf = async (page, name) => (await heroOf(page, name))?.wpn;

// Where the page shows a place on the ground of the map, or what is some px above it
export const onPage = (page, place, heightPx = 0) => page.evaluate(([place, heightPx]) => {
  const { canvas, canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
  const { x, y } = gameStateManager.camera.toCanvas(place);
  const rect = canvas.getBoundingClientRect();
  return {
    x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
    y: rect.top + canvas.clientTop + (y - heightPx) * canvas.clientHeight / canvasSizeY,
  };
}, [place, heightPx]);

// The hero is in the middle of the window, also at the edge of a map, and the page knows how large the map is
export const expectInMiddle = (page, name, world) => expect.poll(async () => {
  const hero = await heroOf(page, name);
  if (!hero) return null;
  const [{ x, y }, { width, height }] = [await onPage(page, hero), page.viewportSize()];
  return {
    isInMiddle: Math.hypot(x - width / 2, y - height / 2) < 3,
    world: await page.evaluate(() => {
      const { worldSizeX, worldSizeY } = window.gameInstance.gameStateManager;
      return { x: worldSizeX, y: worldSizeY };
    }),
  };
}).toEqual({ isInMiddle: true, world });

// Where it shows the middle of the body of who stands there. The mouse means the place on the ground below it
const BODY_HEIGHT_PX = 18;
export const bodyOnPage = (page, place) => onPage(page, place, BODY_HEIGHT_PX);

// The hero looks on the screen where a point of the page is
export async function expectLooksTowards(page, name, { x, y }) {
  const hero = await heroOf(page, name);
  const at = await bodyOnPage(page, hero);
  const way = onScreen({ x: Math.cos(hero.dir), y: Math.sin(hero.dir) });
  expect(Math.cos(Math.atan2(way.y, way.x) - Math.atan2(y - at.y, x - at.x))).toBeGreaterThan(0.99);
}

// Which actors of a type a player can see in the page, by their state key: whether the middle of the body looks different in
// a frame without it, and much of it brighter or darker than the ground. Also one behind a wall counts, if the wall is
// see-through
const drawnActors = (page, type, key) => page.evaluate(async ([BODY_HEIGHT_PX, type, key]) => {
  const { ctx, gameStateManager } = window.gameInstance;
  // The game requested its callback for this frame first, so it has already drawn when this one runs
  const frame = () => new Promise(resolve => { requestAnimationFrame(resolve); });
  const drawn = [];
  for (const actor of Object.values(gameStateManager.gameObjects).filter(({ serverState }) => serverState.objectType === type)) {
    const pixels = async () => {
      const timestamp = await frame();
      const { predictedX, predictedY } = actor.interpPosition(timestamp);
      const { x, y } = gameStateManager.camera.toCanvas({ x: predictedX, y: predictedY });
      const middle = ctx.getTransform().transformPoint({ x, y: y - BODY_HEIGHT_PX });
      return ctx.getImageData(Math.floor(middle.x) - 5, Math.floor(middle.y) - 5, 11, 11).data;
    };
    await frame();
    const shown = await pixels();
    const parts = ['renderGround', 'render', 'renderOver'];
    for (const part of parts) actor[part] = () => {};
    const without = await pixels();
    for (const part of parts) delete actor[part];
    const starts = Array.from({ length: shown.length / 4 }, (_, i) => 4 * i);
    const changed = starts.filter(i => [0, 1, 2].some(color => shown[i + color] !== without[i + color]));
    const brightness = (data, i) => 0.299 * data[i] + 0.587 * data[i + 1] + 0.114 * data[i + 2];
    const standsOut = starts.filter(i => Math.abs(brightness(shown, i) - brightness(without, i)) >= 40);
    // Most of the 121 pixels, and a fifth
    if (changed.length > 60 && standsOut.length > 24) drawn.push(actor.serverState[key]);
  }
  return drawn.sort();
}, [BODY_HEIGHT_PX, type, key]);
export const drawnPlayers = (page) => drawnActors(page, 'hero', 'name');
export const drawnEnemies = (page) => drawnActors(page, 'enemy', 'id');

// Which picture of the quest sheet the page draws for the body of a hero in its next frame, and whether it is mirrored
export const drawnFigure = (page, name) => page.evaluate((name) => new Promise((resolve) => {
  const { ctx, gameStateManager } = window.gameInstance;
  const hero = Object.values(gameStateManager.gameObjects).find(({ serverState }) => serverState.name === name);
  hero.render = (...args) => {
    delete hero.render;
    const drawn = [];
    ctx.drawImage = function (image, ...place) {
      if (image.src?.endsWith('/quest.png')) drawn.push([...place.slice(0, 4), this.getTransform().a < 0 ? 'mirrored' : 'as it is']);
      CanvasRenderingContext2D.prototype.drawImage.call(this, image, ...place);
    };
    hero.render(...args);
    delete ctx.drawImage;
    // Its weapon is smaller
    resolve(String(drawn.find(([, , width, height]) => width === 32 && height === 36)));
  };
}), name);

// Clicks on an enemy, where the page shows it
export async function strike(page, id) {
  const enemy = await enemyOf(page, id);
  if (!enemy) return;
  const { x, y } = await bodyOnPage(page, { x: enemy.x, y: enemy.y });
  await page.mouse.click(x, y);
}

// Points the mouse at a place this far from the hero
export async function aimBy(page, name, offX, offY) {
  const hero = await heroOf(page, name);
  const { x, y } = await bodyOnPage(page, { x: hero.x + offX, y: hero.y + offY });
  await page.mouse.move(x, y);
}

// From how near a hero strikes: its reach of 34 px past its own edge, and it is 14 px wide to each side.
// It stands still in a blow, so one that strikes from further away never gets there
export const STRIKE_FROM_PX = 48;

// Strikes at an enemy that comes by itself, once it is in reach: a blow at nobody costs stamina too
export async function strikeInReach(page, name, id) {
  const [hero, enemy] = [await heroOf(page, name), await enemyOf(page, id)];
  if (Math.hypot(enemy.x - hero.x, enemy.y - hero.y) < STRIKE_FROM_PX + enemy.rad) await strike(page, id);
}

// Notes in the page, each frame from now on, which enemies it has seen with a state key set, such as ctl for
// those under control. Returns a function that reads their IDs
export async function noteEnemies(page, key) {
  await page.evaluate((key) => {
    const seen = new Set();
    (window.notedEnemies ??= {})[key] = seen;
    const look = () => {
      for (const { serverState } of Object.values(window.gameInstance?.gameStateManager.gameObjects ?? {})) {
        if (serverState.objectType === 'enemy' && serverState[key]) seen.add(serverState.id);
      }
      requestAnimationFrame(look);
    };
    look();
  }, key);
  return () => page.evaluate((key) => [...window.notedEnemies[key]], key);
}

// Holds the keys that lead the hero to a place, and no other direction
export const headFor = (page, hero, place) => holdKeys(page, keysTo(place.x - hero.x, place.y - hero.y, 10));

export const letGo = (page) => holdKeys(page, '');

// The payloads of the messages of a type that the page sends from now on. Call it before the page opens
// the game
export function noteSent(page, type) {
  const sent = [];
  page.on('websocket', socket => socket.on('framesent', ({ payload }) => {
    const message = JSON.parse(payload);
    if (message.type === type) sent.push(message.payload);
  }));
  return sent;
}

// In the Vale: the gate of the camp at the start, to its south, and an archer that stands alone in reach of a bow from it.
// It gives 40 experience, with which level 2 begins
export const GATE = { x: 240, y: 342 };
export const ARCHER = 'enemy-5-28';

export const heroWindow = (page) => page.getByRole('dialog', { name: 'Hero' });
// The two parts of the window of a hero, and what is in one of them
export const part = (page, name) => heroWindow(page).getByRole('region', { name, exact: true });
export const button = (page, name, region = 'Attributes') => part(page, region).getByRole('button', { name, exact: true });
export const skillButton = (page, name) => button(page, name, 'Skills');
export const row = (page, region, name) => part(page, region).getByRole('listitem').filter({ has: page.locator('strong', { hasText: name }) });

// The player of a new hero fetches the bow of the camp, and stands with it where it reaches the archer
export async function takeBowToGate(page, name) {
  await walkToPlace(page, name, BOW);
  await page.keyboard.press('e');
  await expect.poll(async () => (await heldObjects(page, 'item')).find(({ kind }) => kind === 'bow')?.own).toBe((await heroOf(page, name)).id);
  await page.keyboard.press('q');
  await expect.poll(() => weaponOf(page, name)).toBe('bow');
  await walkToPlace(page, name, GATE);
}

// The player of a new hero fetches that bow and shoots the archer with it
export async function shootArcher(page, name) {
  await takeBowToGate(page, name);
  await killArcher(page);
}

// The player of a hero with a bow at the gate shoots the archer
export async function killArcher(page) {
  await expect.poll(async () => {
    await strike(page, ARCHER);
    return (await enemyOf(page, ARCHER)).dead;
  }, { intervals: [100], timeout: 25_000 }).toBe(true);
}

export const skillsOf = async (page, name) => (await heroOf(page, name)).skills;

// Does this in the window of the hero, which it opens and closes
export async function inHeroWindow(page, act) {
  await page.keyboard.press('k');
  await act();
  await page.keyboard.press('k');
}

export const learn = (page, name, skill, id) => inHeroWindow(page, async () => {
  await skillButton(page, `${skill} +1`).click();
  await expect.poll(() => skillsOf(page, name)).toContain(`${id}:1`);
});

// The hero strikes the skeleton outside the camp, which comes to it, until it is dead. That gives level 2
export async function killSkeleton(page, name) {
  await goOutside(page, name, AT_WALL);
  await expect.poll(async () => {
    const skeleton = await enemyOf(page, SKELETON);
    if (skeleton && !skeleton.dead) await strikeInReach(page, name, SKELETON);
    return (await heroOf(page, name)).lvl;
  }, { intervals: [50], timeout: 40_000 }).toBe(2);
}
