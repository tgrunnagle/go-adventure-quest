import { createGame, expect, expectPlayers, test } from './game.js';
import { aimBy, AT_WALL, goOutside, SKELETON } from './quest.js';

// Half of the round trip of a slow connection
const ONE_WAY_MS = 75;
// How long before the club falls the page presses. It falls 450 ms after it goes up
const PRESS_BEFORE_MS = 60;

// Puts a connection between the page and the server that holds every message back for as long as the returned
// function says, in each direction. At first it does not
async function delayMessages(page) {
  let delayMs = 0;
  await page.routeWebSocket(/\/ws\?/, (client) => {
    const server = client.connectToServer();
    client.onMessage(message => setTimeout(() => server.send(message), delayMs));
    server.onMessage(message => setTimeout(() => client.send(message), delayMs));
  });
  return (ms) => { delayMs = ms; };
}

// Lets the page meet the next blow of the skeleton with a roll in the last moment, by the state that it holds. It
// does that by itself, since a call to it takes too long. Returns how long before the blow fell on the page it pressed,
// where the two stood then, and what the blow did to the hero once it was settled. Another skeleton can come and hit the
// hero too, which does not count
const rollLate = (page, name) => page.evaluate(([id, name, pressAfterMs]) => new Promise((resolve, reject) => {
  const { gameStateManager } = window.gameInstance;
  const states = () => Object.values(gameStateManager.gameObjects).map(({ serverState }) => serverState);
  const hero = () => states().find(state => state.objectType === 'hero' && state.name === name);
  const enemy = () => states().find(state => state.id === id);
  const deadline = setTimeout(() => reject(new Error(`no blow falls: ${JSON.stringify([enemy(), hero()])}`)), 10_000);
  const { handleActorHit } = gameStateManager;
  let lost = 0;
  gameStateManager.handleActorHit = (data) => {
    if (data.objectID === hero().id && data.attackerID === id) lost += data.damage;
    handleActorHit.call(gameStateManager, data);
  };
  let [last, pressedMs] = [null, null];
  // Each update, as soon as the page has it
  const { handleGameStateUpdate } = gameStateManager;
  gameStateManager.handleGameStateUpdate = (payload) => {
    handleGameStateUpdate.call(gameStateManager, payload);
    const swing = enemy()?.sw;
    if (swing === 'windup' && last === '') {
      lost = 0;
      setTimeout(() => {
        pressedMs = performance.now();
        window.dispatchEvent(new KeyboardEvent('keydown', { key: ' ' }));
      }, pressAfterMs);
    }
    if (swing === 'recovery' && last === 'windup' && pressedMs !== null) {
      const { x, y } = hero();
      const at = { beforeMs: performance.now() - pressedMs, x, distance: Math.hypot(enemy().x - x, enemy().y - y) };
      // The server settles it after at most 200 ms
      setTimeout(() => {
        clearTimeout(deadline);
        Object.assign(gameStateManager, { handleActorHit, handleGameStateUpdate });
        resolve({ ...at, movedPx: Math.abs(hero().x - x), lost });
      }, 400);
    }
    last = swing;
  };
}), [SKELETON, name, 450 - PRESS_BEFORE_MS]);

// Only a real page shows that its clock and that of the server agree
test('AC1.1: with a round trip of 150 ms, a roll with the back to a wall in the last moment on the page is in time', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const setDelay = await delayMessages(alice);
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  await goOutside(alice, 'Alice', AT_WALL);
  setDelay(ONE_WAY_MS);

  const tries = [];
  const isInTime = ({ beforeMs, lost }) => beforeMs > 0 && beforeMs < 100 && lost === 0;
  // A page that is slow presses too late, and each such try costs health
  while (!tries.some(isInTime) && tries.length < 3) {
    // The roll goes away from the aim: straight against the wall
    await aimBy(alice, 'Alice', 100, 0);
    tries.push(await rollLate(alice, 'Alice'));
  }
  const best = tries.find(isInTime);
  expect(best, JSON.stringify(tries)).toBeDefined();
  // It fell where the club reaches: 28 px from edge to edge, of 14 px to each side. The wall kept her there
  expect(best.distance).toBeLessThan(56);
  expect(best.movedPx).toBeLessThan(12);
});

// Notes from now on where the page draws a hero in each frame, next to what the server last said of it. The page keeps
// them in window.frames, as { atMs, x, y, dx, dy, act, sw, held, server: { x, y } }, where held are the walking keys
const noteFrames = (page, name) => page.evaluate((name) => {
  const { gameStateManager } = window.gameInstance;
  const hero = Object.values(gameStateManager.gameObjects)
    .find(({ serverState }) => serverState.objectType === 'hero' && serverState.name === name);
  const { interpPosition } = hero;
  let drawn = null;
  hero.interpPosition = function (timestamp) {
    drawn = interpPosition.call(this, timestamp);
    return drawn;
  };
  window.frames = [];
  const look = (atMs) => {
    if (drawn) {
      const { dx, dy, act, sw } = hero.shown;
      const { x, y } = hero.serverState;
      const held = gameStateManager.prediction.hero?.held;
      window.frames.push({ atMs, x: drawn.predictedX, y: drawn.predictedY, dx, dy, act, sw, held, server: { x, y } });
    }
    requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}, name);

// Waits until the server has all inputs of the page, and the hero stands and is drawn where the server has it. A
// correction that still fades out would move the hero too, and turn the first step of a walk
const untilStanding = (page) => page.waitForFunction(() => {
  const { act, sw, x, y, server } = window.frames.at(-1) ?? { act: 'none yet' };
  const { pending, corrections, state } = window.gameInstance.gameStateManager.prediction;
  return pending.length === 0 && corrections.length === 0 && !act && !sw && !state.dx && !state.dy && !state.act && !state.sw
    && Math.hypot(x - server.x, y - server.y) < 0.5;
});

// Presses a key in the page, by itself since a call to it takes too long, and returns the first frame that draws the
// hero somewhere else than before, with how long after the press that was
const firstMove = (page, key) => page.evaluate((key) => new Promise((resolve) => {
  const { frames } = window;
  const before = frames.at(-1);
  const pressedMs = performance.now();
  window.dispatchEvent(new KeyboardEvent('keydown', { key }));
  const look = () => {
    const moved = frames.find(({ atMs, x, y }) => atMs > before.atMs && Math.hypot(x - before.x, y - before.y) > 1);
    if (!moved && performance.now() - pressedMs < 1000) {
      requestAnimationFrame(look);
      return;
    }
    window.dispatchEvent(new KeyboardEvent('keyup', { key }));
    resolve(moved && {
      afterMs: performance.now() - pressedMs, act: moved.act, way: { x: moved.x - before.x, y: moved.y - before.y },
      serverMoved: Math.hypot(moved.server.x - before.server.x, moved.server.y - before.server.y),
    });
  };
  requestAnimationFrame(look);
}), key);

test('AC1.1 of the prediction: with a round trip of 150 ms the hero walks and rolls within 50 ms of the press', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const setDelay = await delayMessages(alice);
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  await aimBy(alice, 'Alice', 100, 0);
  setDelay(ONE_WAY_MS);
  await noteFrames(alice, 'Alice');
  // Down on the screen, and in a roll away from the aim in the east
  for (const [key, act, way] of [['s', '', { x: 1, y: 1 }], [' ', 'roll', { x: -1, y: 0 }]]) {
    const tries = [];
    // A busy machine draws too few frames
    const isAtOnce = (move) => move?.afterMs <= 50;
    while (!tries.some(isAtOnce) && tries.length < 5) {
      await untilStanding(alice);
      tries.push(await firstMove(alice, key));
    }
    const best = tries.find(isAtOnce);
    expect(best, JSON.stringify(tries)).toBeDefined();
    expect(best.act).toBe(act);
    expect(Math.cos(Math.atan2(best.way.y, best.way.x) - Math.atan2(way.y, way.x))).toBeGreaterThan(0.99);
    // The answer has not come yet
    expect(best.serverMoved).toBe(0);
  }
});

test('AC1.2 of the prediction: on a walk of 10 s with that delay the hero never jumps, and ends where the server has it', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const setDelay = await delayMessages(alice);
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  await aimBy(alice, 'Alice', 100, 0);
  setDelay(ONE_WAY_MS);
  await noteFrames(alice, 'Alice');
  await untilStanding(alice);
  // In the camp, whose walls she runs into. Each is what she holds from a time on, and what she does then
  await alice.evaluate(() => new Promise((resolve) => {
    const { canvas } = window.gameInstance;
    const plan = [
      [0, 'sd'], [400, 's'], [900, 'sa', 'roll'], [1700, 'a'], [2100, 'wa', 'strike'], [2350, 'wd', 'strike'], [3000, 'w'],
      [3900, 'wa', 'roll'], [4100, 'wd'], [4900, 'd', 'strike'], [5500, 'sd'], [6000, 'sa'], [6200, 's', 'roll'], [6900, 's', 'roll'],
      [7600, 'wa'], [8000, 'wd', 'strike'], [8150, 'wd', 'roll'], [9000, 'w'], [9600, 'sd'], [10_000, ''],
    ];
    const held = new Set();
    for (const [atMs, keys, action] of plan) {
      setTimeout(() => {
        for (const key of 'wasd') {
          if (keys.includes(key) === held.has(key)) continue;
          window.dispatchEvent(new KeyboardEvent(held.has(key) ? 'keyup' : 'keydown', { key }));
          if (!held.delete(key)) held.add(key);
        }
        if (action === 'roll') window.dispatchEvent(new KeyboardEvent('keydown', { key: ' ' }));
        if (action === 'strike') {
          const { clientX, clientY } = window.gameInstance.mousePosition;
          canvas.dispatchEvent(new MouseEvent('mousedown', { button: 0, clientX, clientY, bubbles: true }));
        }
      }, atMs);
    }
    setTimeout(resolve, 11_000);
  }));
  const frames = await alice.evaluate(() => window.frames);

  const speedOf = ({ dx, dy }) => Math.hypot(dx, dy);
  const jumps = frames.slice(1).map((frame, i) => {
    const last = frames[i];
    // A roll or a walk can have begun and ended between the two
    const ownPx = Math.max(speedOf(last), speedOf(frame)) * (frame.atMs - last.atMs) / 1000;
    return { jumpPx: Math.hypot(frame.x - last.x, frame.y - last.y) - ownPx, last, frame };
  }).sort((a, b) => b.jumpPx - a.jumpPx);
  expect(jumps[0].jumpPx, JSON.stringify(jumps.slice(0, 3))).toBeLessThanOrEqual(12);
  const end = frames.at(-1);
  expect(Math.hypot(end.x - end.server.x, end.y - end.server.y)).toBeLessThan(0.5);

  // She did all that, and was ahead of the server
  expect(frames.length).toBeGreaterThan(100);
  expect(new Set(frames.map(({ act }) => act))).toEqual(new Set(['', 'roll', 'recover']));
  expect(new Set(frames.map(({ sw }) => sw))).toEqual(new Set(['', 'windup', 'recovery']));
  // Walls stopped her: for some frames she held a key and did not walk that way
  const isBlocked = ({ act, sw, held, dx, dy }) => !act && !sw && held?.length > 0
    && ((dx === 0 && held.includes('A') !== held.includes('D')) || (dy === 0 && held.includes('W') !== held.includes('S')));
  expect(frames.filter((frame, i) => isBlocked(frame) && frames[i - 1]?.held.join() === frame.held.join()).length).toBeGreaterThan(5);
  const aheadPx = Math.max(...frames.map(({ x, y, server }) => Math.hypot(x - server.x, y - server.y)));
  expect(aheadPx).toBeGreaterThan(20);
});
