// What the browser tests of fights and items share
import { expect, expectZone, heldObjects, heroOf } from './game.js';
import { KEYS_TO, pilot } from './pilot.js';

export { KEYS_TO };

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

// The keys that lead a way over the ground, on the axes on which it is longer than some px
export const keysTo = (offX, offY, px = 0) => KEYS_TO[[offX, offY].map(off => (Math.abs(off) > px ? Math.sign(off) : 0)).join()];

// Where a way over the ground goes on the screen, as project() in frontend/public/Camera.js has it
export const onScreen = ({ x, y }) => ({ x: 0.7 * (x - y), y: 0.35 * (x + y) });

// Holds these walking keys, and no other. The page itself presses them, all at once: on a busy machine a call for each
// takes so long that the hero walks another way until the last one
export const holdKeys = (page, keys) => pilot(page, 'hold', keys);

// Walks along one axis until the hero has passed a place on it. It walks a little on after that
export const walkTo = (page, name, axis, place, { timeoutMs = 15_000 } = {}) => pilot(page, 'pass', name, axis, place, { timeoutMs });

// Walks along x and then along y until the hero stands within 15 px of a place on each axis
export const walkToPlace = (page, name, place) => pilot(page, 'stop', name, place, { withinPx: 15, oneByOne: true, timeoutMs: 20_000 });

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
  await runAlong(page, name, [OUTSIDE]);
  await pilot(page, 'stop', name, place, { withinPx: 10, oneByOne: false, timeoutMs: 15_000 });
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
  await pilot(page, 'leave', name, keys, { timeoutMs: 10_000 });
  await expectZone(page, zone);
}

// Runs a hero from place to place without a stop, within withinPx on each axis. A long way needs a timeout of its own.
// Stops with an error if the hero dies
export const runAlong = (page, name, places, { withinPx = 10, timeoutMs = 20_000 } = {}) => pilot(page, 'run', name, places, { withinPx, timeoutMs });

// Runs a hero from place to place and presses a key there, once another hero loses health in what act does. The page does all
// of it, and watches before act begins: the other hero can die while a test on a busy machine waits for an answer
export async function runToHelp(page, name, hurtName, places, key, act) {
  await pilot(page, 'startHelp', name, hurtName, places, key, { withinPx: 10, timeoutMs: 40_000 });
  await act();
  await pilot(page, 'endHelp');
}

// The weapons in the camp of the Vale, where players start
export const BOW = { x: 230, y: 270 };
export const LONGSWORD = { x: 330, y: 270 };

export const weaponOf = async (page, name) => (await heroOf(page, name))?.wpn;

// Where the page shows a place on the ground of the map, or what is some px above it
export const onPage = (page, place, heightPx = 0) => pilot(page, 'onPage', place, heightPx);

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
// see-through: that takes a share of its contrast, so the least difference in brightness is less for it
const drawnActors = (page, type, key, least = 40) => page.evaluate(async ([BODY_HEIGHT_PX, type, key, least]) => {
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
    const standsOut = starts.filter(i => Math.abs(brightness(shown, i) - brightness(without, i)) >= least);
    // Most of the 121 pixels, and a fifth
    if (changed.length > 60 && standsOut.length > 24) drawn.push(actor.serverState[key]);
  }
  return drawn.sort();
}, [BODY_HEIGHT_PX, type, key, least]);
export const drawnPlayers = (page, least) => drawnActors(page, 'hero', 'name', least);
export const drawnEnemies = (page) => drawnActors(page, 'enemy', 'id');

// Notes what the page draws of a hero in each frame from now on, in window.figures[name]: what the page shows it to do (sw,
// act, and dir, where it looks), and its layers in the order in which they are drawn. Each layer has its clip, direction and
// frame, as the page looks them up in the sheet, where the picture of it was put (x, y), which is the same for all layers that
// fit together, and how far on the screen it goes from the middle of the body (far)
export const noteFigures = (page, name) => page.evaluate(async ([name, heightPx]) => {
  const [{ ACTOR_FRAMES }, { CLIPS, frameCount }] = await Promise.all([import('/ActorFrames.js'), import('/Clips.js')]);
  const { gameObjects } = window.gameInstance.gameStateManager;
  const frameAt = (layer, x, y, w, h, left, top) => {
    for (const [part, clips] of Object.entries(ACTOR_FRAMES[layer])) for (const [clip, numbers] of Object.entries(clips)) {
      for (let i = 0; i < numbers.length; i += 6) {
        if (!w || numbers[i] !== x || numbers[i + 1] !== y || numbers[i + 2] !== w) continue;
        const [offX, offY] = numbers.slice(i + 4, i + 6);
        const count = frameCount(CLIPS[clip]);
        return {
          layer, part, clip, direction: Math.floor(i / 6 / count), directions: CLIPS[clip].directions, frame: i / 6 % count,
          x: Math.round(left - offX), y: Math.round(top - offY), far: Math.max(-offX, offX + w, -heightPx - offY, offY + h + heightPx),
        };
      }
    }
    return null;
  };
  window.figures ??= {};
  window.figures[name] = [];
  const heroes = Object.getPrototypeOf(Object.values(gameObjects).find(({ serverState }) => serverState.name === name));
  const { drawSprites } = heroes;
  heroes.drawSprites = function (ctx, ...args) {
    if (this.serverState.name !== name) return drawSprites.call(this, ctx, ...args);
    const layers = [];
    ctx.drawImage = function (image, ...place) {
      // The coloured sheet of a body is a canvas
      const layer = image instanceof HTMLCanvasElement ? 'hero' : image.src.match(/\/actors\/(\w+)\.png$/)?.[1];
      const shown = layer && frameAt(layer, ...place);
      if (shown) layers.push(shown);
      CanvasRenderingContext2D.prototype.drawImage.call(this, image, ...place);
    };
    drawSprites.call(this, ctx, ...args);
    delete ctx.drawImage;
    const { sw, act } = this.shown;
    if (layers.length > 0) window.figures[name].push({ sw, act, dir: this.direction(), layers });
  };
}, [name, BODY_HEIGHT_PX]);
export const notedFigures = (page, name) => page.evaluate(name => window.figures[name], name);
export const lastFigure = async (page, name) => (await notedFigures(page, name)).at(-1);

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

// The hero goes after the nearest living enemy, or the one with an ID, and strikes it, until isDone. One that dies goes on
// when it is back, and an enemy keeps its wounds meanwhile, so this ends however they fight. With a way, the hero walks along
// that until the enemy sees it
export async function fightUntil(page, name, isDone, { id, way = [], timeoutMs = 90_000 } = {}) {
  await pilot(page, 'startFight', name, { id, way, strikeFromPx: STRIKE_FROM_PX });
  await expect.poll(isDone, { intervals: [50], timeout: timeoutMs }).toBe(true);
  await pilot(page, 'stopFight');
}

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
async function takeBowToGate(page, name) {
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
async function killArcher(page) {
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
