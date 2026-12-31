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
export async function walkTo(page, name, axis, place) {
  const start = (await heroOf(page, name))[axis];
  const isForward = place > start;
  const way = isForward ? 1 : -1;
  await holdKeys(page, axis === 'x' ? keysTo(way, 0) : keysTo(0, way));
  // The page itself lets the keys go: on a busy machine a call to it takes long enough to walk far past the place
  await page.evaluate(([name, axis, place, isForward]) => new Promise((resolve, reject) => {
    const deadline = Date.now() + 15_000;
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
  }), [name, axis, place, isForward]);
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

// Walks out of the camp to where the skeleton comes, and from there to each of the places, and stops there
export async function goOutside(page, name, ...places) {
  await walkTo(page, name, 'x', OUTSIDE.x);
  for (const place of [OUTSIDE, ...places]) {
    // Back again if the hero goes too far while the keys are let go
    await expect.poll(async () => {
      const hero = await heroOf(page, name);
      await headFor(page, hero, place);
      return hero.dx === 0 && hero.dy === 0 && Math.abs(hero.x - place.x) <= 10 && Math.abs(hero.y - place.y) <= 10;
    }, { intervals: [30] }).toBe(true);
  }
}

// Points the mouse at an enemy, where the page shows it
export async function aimAtEnemy(page, id) {
  const { x, y } = await enemyOf(page, id);
  const at = await bodyOnPage(page, { x, y });
  await page.mouse.move(at.x, at.y);
}

// The shieldbearer of the Vale that a hero can fight alone
export const SHIELDBEARER = 'enemy-66-14';

// Runs from the camp of the Vale to where the shieldbearer sees the hero: out of the south gate, and then straight
// east between two skeletons, which are too slow to catch it. Players that go together call it at once,
// and can go onward from there, to stand apart
export const runToShieldbearer = (page, name, ...onward) => (
  runAlong(page, name, [{ x: 250, y: 290 }, { x: 255, y: 364 }, { x: 1180, y: 364 }, ...onward])
);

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

// Runs a hero from place to place without a stop, within 10 px on each axis. The page itself presses the keys: on a
// busy machine each call to it takes so long that the hero would stop, or run far past a turn
export async function runAlong(page, name, places) {
  await page.evaluate(([name, places, KEYS_TO]) => new Promise((resolve, reject) => {
    const deadline = Date.now() + 20_000;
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
      const { x, y } = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState)
        .find(state => state.objectType === 'hero' && state.name === name);
      const isAt = (place) => Math.abs(place.x - x) <= 10 && Math.abs(place.y - y) <= 10;
      while (left.length > 0 && isAt(left[0])) left = left.slice(1);
      if (left.length === 0 || Date.now() > deadline) {
        hold('');
        if (left.length === 0) resolve();
        else reject(new Error(`${name} did not get to ${JSON.stringify(left[0])}, but to ${x}, ${y}`));
        return;
      }
      const [offX, offY] = [left[0].x - x, left[0].y - y];
      hold(KEYS_TO[[offX, offY].map(off => (Math.abs(off) > 10 ? Math.sign(off) : 0)).join()]);
      setTimeout(look, 10);
    };
    look();
  }), [name, places, KEYS_TO]);
}

// The weapons in the camp of the Vale, where players start
export const BOW = { x: 230, y: 270 };
export const LONGSWORD = { x: 330, y: 270 };

export const weaponOf = async (page, name) => (await heroOf(page, name))?.wpn;

// The item with an ID as the page holds it, or undefined
export const itemById = async (page, id) => (await heldObjects(page, 'item')).find(item => item.id === id);

// The player of a new hero in the camp picks up the bow and the longsword there, and equips the bow. Returns
// the IDs of the two items
export async function takeWeapons(page, name) {
  const heroId = (await heroOf(page, name)).id;
  const held = async () => (await heldObjects(page, 'item')).filter(item => item.own === heroId);
  await walkToPlace(page, name, BOW);
  await page.keyboard.press('e');
  await expect.poll(async () => (await held()).map(({ kind }) => kind)).toEqual(['bow']);
  await walkToPlace(page, name, LONGSWORD);
  await page.keyboard.press('e');
  await expect.poll(async () => (await held()).map(({ kind }) => kind).sort()).toEqual(['bow', 'longsword']);
  for (const next of ['longsword', 'bow']) {
    await page.keyboard.press('q');
    await expect.poll(() => weaponOf(page, name)).toBe(next);
  }
  return (await held()).map(({ id }) => id);
}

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

// Which heroes a player can see in the page, by whether the middle of the body looks different in a frame without it.
// Also a hero behind a wall counts, if the wall is see-through
export const drawnPlayers = (page) => page.evaluate(async (BODY_HEIGHT_PX) => {
  const { ctx, gameStateManager } = window.gameInstance;
  // The game requested its callback for this frame first, so it has already drawn when this one runs
  const frame = () => new Promise(resolve => { requestAnimationFrame(resolve); });
  const drawn = [];
  for (const hero of Object.values(gameStateManager.gameObjects).filter(({ serverState }) => serverState.objectType === 'hero')) {
    const pixels = async () => {
      const timestamp = await frame();
      const { predictedX, predictedY } = hero.interpPosition(timestamp);
      const { x, y } = gameStateManager.camera.toCanvas({ x: predictedX, y: predictedY });
      const middle = ctx.getTransform().transformPoint({ x, y: y - BODY_HEIGHT_PX });
      return ctx.getImageData(Math.floor(middle.x) - 5, Math.floor(middle.y) - 5, 11, 11).data;
    };
    await frame();
    const shown = await pixels();
    const parts = ['renderGround', 'render', 'renderOver'];
    for (const part of parts) hero[part] = () => {};
    const without = await pixels();
    for (const part of parts) delete hero[part];
    const changed = shown.filter((value, i) => i % 4 === 0 && [0, 1, 2].some(color => shown[i + color] !== without[i + color]));
    // Most of the 121 pixels
    if (changed.length > 60) drawn.push(hero.serverState.name);
  }
  return drawn.sort();
}, BODY_HEIGHT_PX);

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

// Notes in the page, each frame from now on, each wind-up of an enemy as it begins: where the enemy is, and
// the health of a hero. Returns a function that reads them
export async function noteWindups(page, id, name) {
  await page.evaluate(([id, name]) => {
    window.notedWindups = [];
    let last = '';
    const look = () => {
      const states = Object.values(window.gameInstance?.gameStateManager.gameObjects ?? {}).map(({ serverState }) => serverState);
      const enemy = states.find(state => state.id === id);
      const swing = enemy?.sw ?? '';
      if (swing === 'windup' && last !== 'windup') {
        window.notedWindups.push({ x: enemy.x, y: enemy.y, heroHealth: states.find(state => state.name === name)?.h });
      }
      last = swing;
      requestAnimationFrame(look);
    };
    look();
  }, [id, name]);
  return () => page.evaluate(() => window.notedWindups);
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
