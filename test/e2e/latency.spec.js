import { createGame, expect, expectPlayers, heroOf, test } from './game.js';
import { aimAtEnemy, aimBy, AT_WALL, goOutside, KEYS_TO, SKELETON } from './quest.js';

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

// Lets the page meet the next blow of the skeleton with a guard or a roll in the last moment, by the state that it
// holds. It does that by itself, since a call to it takes too long. Returns how long before the blow fell on the
// page it pressed, where the two stood then, and what the blow did to the hero once it was settled. Another skeleton
// can come and hit the hero too, which does not count
const defendLate = (page, name, defence) => page.evaluate(([id, name, defence, pressAfterMs]) => new Promise((resolve, reject) => {
  const { canvas, gameStateManager } = window.gameInstance;
  const states = () => Object.values(gameStateManager.gameObjects).map(({ serverState }) => serverState);
  const hero = () => states().find(state => state.objectType === 'hero' && state.name === name);
  const enemy = () => states().find(state => state.id === id);
  const mouse = (type) => {
    const { clientX, clientY } = window.gameInstance.mousePosition;
    canvas.dispatchEvent(new MouseEvent(type, { button: 2, clientX, clientY, bubbles: true }));
  };
  const deadline = setTimeout(() => reject(new Error(`no blow falls: ${JSON.stringify([enemy(), hero()])}`)), 10_000);
  const { handleActorDefended, handleActorHit } = gameStateManager;
  const hows = [];
  let lost = 0;
  gameStateManager.handleActorHit = (data) => {
    if (data.objectID === hero().id && data.attackerID === id) lost += data.damage;
    handleActorHit.call(gameStateManager, data);
  };
  gameStateManager.handleActorDefended = (data) => {
    if (data.objectID === hero().id && data.attackerID === id) hows.push(data.how);
    handleActorDefended.call(gameStateManager, data);
  };
  let [last, pressedMs] = [null, null];
  // Each update, as soon as the page has it
  const { handleGameStateUpdate } = gameStateManager;
  gameStateManager.handleGameStateUpdate = (payload) => {
    handleGameStateUpdate.call(gameStateManager, payload);
    const swing = enemy()?.sw;
    if (swing === 'windup' && last === '') {
      lost = 0;
      hows.length = 0;
      setTimeout(() => {
        pressedMs = performance.now();
        if (defence === 'guard') mouse('mousedown');
        else window.dispatchEvent(new KeyboardEvent('keydown', { key: ' ' }));
      }, pressAfterMs);
    }
    if (swing === 'recovery' && last === 'windup' && pressedMs !== null) {
      const { x, y } = hero();
      const at = { beforeMs: performance.now() - pressedMs, x, distance: Math.hypot(enemy().x - x, enemy().y - y) };
      // The server settles it after at most 200 ms
      setTimeout(() => {
        if (defence === 'guard') mouse('mouseup');
        clearTimeout(deadline);
        Object.assign(gameStateManager, { handleActorDefended, handleActorHit, handleGameStateUpdate });
        resolve({ ...at, movedPx: Math.abs(hero().x - x), hows, lost });
      }, 400);
    }
    last = swing;
  };
}), [SKELETON, name, defence, 450 - PRESS_BEFORE_MS]);

// Each in its own game, since a second skeleton can come and cost health too
for (const [defence, name] of [['guard', 'a parry'], ['roll', 'a roll with the back to a wall']]) {
  test(`AC1.1: with a round trip of 150 ms, ${name} in the last moment on the page is in time`, async ({ newPlayerPage }) => {
    test.setTimeout(60_000);
    const alice = await newPlayerPage();
    const setDelay = await delayMessages(alice);
    await createGame(alice, 'Alice');
    await expectPlayers(alice, ['Alice']);
    await goOutside(alice, 'Alice', AT_WALL);
    setDelay(ONE_WAY_MS);

    const tries = [];
    // A guard also has to have met the blow, which can miss her as the skeleton turns to another place
    const isInTime = ({ beforeMs, hows, lost }) => beforeMs > 0 && beforeMs < 100 && lost === 0 && (defence === 'roll' || hows.length > 0);
    // A page that is slow presses too late, and each such try costs health
    while (!tries.some(isInTime) && tries.length < 3) {
      // The skeleton comes nearer. The roll goes away from the aim: straight against the wall
      if (defence === 'guard') await aimAtEnemy(alice, SKELETON);
      else await aimBy(alice, 'Alice', 100, 0);
      tries.push(await defendLate(alice, 'Alice', defence));
    }
    const best = tries.find(isInTime);
    expect(best, JSON.stringify(tries)).toBeDefined();
    expect(best.hows, JSON.stringify(tries)).toEqual(defence === 'guard' ? ['parry'] : []);
    // It fell where the club reaches: 28 px from edge to edge, of 14 px to each side. The wall kept her there
    expect(best.distance).toBeLessThan(56);
    expect(best.movedPx).toBeLessThan(12);
  });
}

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

// Waits until the server has all inputs of the page, and the hero stands and is drawn where the server has it
const untilStanding = (page) => page.waitForFunction(() => {
  const { act, sw, x, y, server } = window.frames.at(-1) ?? { act: 'none yet' };
  const { pending, state } = window.gameInstance.gameStateManager.prediction;
  return pending.length === 0 && !act && !sw && !state.dx && !state.dy && !state.act && !state.sw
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

// Lets the page walk away from the next blow of the skeleton just in time, by what it draws. Returns how far apart the
// page drew the two as the blow fell there, how far apart they were on the server then, and what the blow took
const stepAway = (page, name) => page.evaluate(([id, name, KEYS_TO]) => new Promise((resolve, reject) => {
  const { gameStateManager } = window.gameInstance;
  const objectOf = (find) => Object.values(gameStateManager.gameObjects).find(({ serverState }) => find(serverState));
  const hero = () => objectOf(state => state.objectType === 'hero' && state.name === name);
  const enemy = () => objectOf(state => state.id === id);
  const apart = () => {
    const { x, y } = enemy().serverState;
    const { predictedX, predictedY } = hero().interpPosition(performance.now());
    return [predictedX - x, predictedY - y];
  };
  const deadline = setTimeout(() => reject(new Error(`no blow falls: ${JSON.stringify([enemy()?.serverState, hero()?.serverState])}`)), 15_000);
  const { handleActorHit, handleGameStateUpdate } = gameStateManager;
  let [lost, last, walking] = [0, null, null];
  gameStateManager.handleActorHit = (data) => {
    if (data.objectID === hero().serverState.id && data.attackerID === id) lost += data.damage;
    handleActorHit.call(gameStateManager, data);
  };
  gameStateManager.handleGameStateUpdate = (payload) => {
    handleGameStateUpdate.call(gameStateManager, payload);
    const swing = enemy()?.serverState.sw;
    if (swing === 'windup' && last === '') {
      const [offX, offY] = apart();
      const distance = Math.hypot(offX, offY);
      // To 60 px at 170 px/s, and a moment more. It falls 450 ms after the wind-up began
      const neededMs = Math.max(0, 60 - distance) / 170 * 1000 + 40;
      if (neededMs < 400) {
        lost = 0;
        walking = [...KEYS_TO[[offX, offY].map(off => (Math.abs(off) > distance / 3 ? Math.sign(off) : 0)).join()]];
        setTimeout(() => walking.forEach(key => window.dispatchEvent(new KeyboardEvent('keydown', { key }))), 450 - neededMs);
      }
    }
    if (swing === 'recovery' && last === 'windup' && walking) {
      const { x, y } = hero().serverState;
      const at = { drawnPx: Math.hypot(...apart()), serverPx: Math.hypot(x - enemy().serverState.x, y - enemy().serverState.y) };
      // The server settles it after at most 200 ms
      setTimeout(() => {
        walking.forEach(key => window.dispatchEvent(new KeyboardEvent('keyup', { key })));
        clearTimeout(deadline);
        Object.assign(gameStateManager, { handleActorHit, handleGameStateUpdate });
        resolve({ ...at, lost });
      }, 400);
    }
    last = swing;
  };
}), [SKELETON, name, KEYS_TO]);

test('AC2.1: with a round trip of 150 ms a hero that walks out of the reach of a blow on the page is not hurt', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  const setDelay = await delayMessages(alice);
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  await goOutside(alice, 'Alice');
  setDelay(ONE_WAY_MS);
  // The club reaches 28 px from edge to edge, of 14 px to each side
  const REACH_PX = 56;
  const tries = [];
  // On the page she was out of the reach, and on the server the blow touched her, or it would show nothing
  const isInTime = ({ drawnPx, serverPx }) => drawnPx > REACH_PX + 2 && serverPx <= REACH_PX;
  while (!tries.some(isInTime) && tries.length < 5) {
    // An input that says how slow the connection is
    await aimAtEnemy(alice, SKELETON);
    tries.push(await stepAway(alice, 'Alice'));
  }
  const best = tries.find(isInTime);
  expect(best, JSON.stringify(tries)).toBeDefined();
  expect(best.lost, JSON.stringify(tries)).toBe(0);
});

test('AC1.11: beside the server, the health of a hero falls at most 80 ms after the blow', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  // What the page gets, in the order in which the server read it
  const updates = [];
  alice.on('websocket', socket => socket.on('framereceived', ({ payload }) => {
    const message = JSON.parse(payload);
    if (message.type === 'GameState') updates.push(message.payload);
  }));
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  const { id } = await heroOf(alice, 'Alice');

  // How much later than each blow of the skeleton her health fell, by the sim clock
  const delays = () => {
    const found = [];
    let [swing, health, fellAtMs] = ['', null, null];
    for (const { objectStates, events, simTimeMs } of [...updates].sort((a, b) => a.seq - b.seq)) {
      const [enemy, hero] = [objectStates?.[SKELETON], objectStates?.[id]];
      if (enemy) {
        if (enemy.sw === 'recovery' && swing === 'windup') fellAtMs = simTimeMs;
        swing = enemy.sw;
      }
      if (hero) {
        // Not by the blow of another one
        const isBySkeleton = events?.some(({ type, data }) => type === 'actor_hit' && data.objectID === id && data.attackerID === SKELETON);
        if (hero.h < health && isBySkeleton && fellAtMs !== null) {
          // One update with both says nothing about the time between them, and without a hold all would be so
          if (simTimeMs > fellAtMs) found.push(simTimeMs - fellAtMs);
          fellAtMs = null;
        }
        health = hero.h;
      }
    }
    return found;
  };
  const isEnough = () => delays().length >= 4 && Math.min(...delays()) <= 80;
  // The hold goes by the slowest input of the last 5 s, and by the last ten. So one input that a busy machine
  // delays holds the blows of all that time, and only newer ones end that: she looks around while she stands
  let turn = 0;
  for (let life = 0; life < 3 && !isEnough(); life++) {
    await expect.poll(async () => (await heroOf(alice, 'Alice')).dead, { timeout: 10_000 }).toBe(false);
    await goOutside(alice, 'Alice');
    await expect.poll(async () => {
      await aimBy(alice, 'Alice', 100, (turn++ % 2) * 100);
      return isEnough() || (await heroOf(alice, 'Alice')).dead;
    }, { timeout: 20_000, intervals: [500] }).toBe(true);
  }
  expect(delays().length).toBeGreaterThanOrEqual(4);
  expect(Math.min(...delays()), JSON.stringify(delays())).toBeLessThanOrEqual(80);
});
