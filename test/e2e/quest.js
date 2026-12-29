// What the browser tests of fights and items share
import { expect, heldObjects, heroOf } from './game.js';

export const enemyOf = async (page, id) => (await heldObjects(page, 'enemy')).find(enemy => enemy.id === id);

// Walks along one axis until the hero has passed a place on it
export async function walkTo(page, name, axis, place) {
  const start = (await heroOf(page, name))[axis];
  const isForward = place > start;
  const key = axis === 'x' ? (isForward ? 'd' : 'a') : (isForward ? 's' : 'w');
  await page.keyboard.down(key);
  await expect.poll(async () => {
    const at = (await heroOf(page, name))[axis];
    return isForward ? at >= place : at <= place;
  }, { intervals: [20], timeout: 15_000 }).toBe(true);
  await page.keyboard.up(key);
}

// Clicks on an enemy, where the page shows it
export async function strike(page, id) {
  const point = await page.evaluate((id) => {
    const { canvas, canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
    const state = gameStateManager.gameObjects[id]?.serverState;
    if (!state) return null;
    const { x, y } = gameStateManager.camera.toCanvas(state);
    const rect = canvas.getBoundingClientRect();
    return {
      x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
      y: rect.top + canvas.clientTop + y * canvas.clientHeight / canvasSizeY,
    };
  }, id);
  if (point) await page.mouse.click(point.x, point.y);
}

// From how near a hero strikes: its reach of 34 px past its own edge, and it is 14 px wide to each side.
// It stands still in a blow, so one that strikes from further away never gets there
export const STRIKE_FROM_PX = 48;

const DIRECTION_KEYS = ['w', 'a', 's', 'd'];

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
export async function headFor(page, hero, place) {
  const [x, y] = [place.x - hero.x, place.y - hero.y];
  const wanted = { w: y < -10, a: x < -10, s: y > 10, d: x > 10 };
  for (const key of DIRECTION_KEYS) await page.keyboard[wanted[key] ? 'down' : 'up'](key);
}

export async function letGo(page) {
  for (const key of DIRECTION_KEYS) await page.keyboard.up(key);
}
