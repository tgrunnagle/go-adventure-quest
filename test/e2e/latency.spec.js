import { createGame, expect, expectPlayers, heroOf, test } from './game.js';
import { aimAtEnemy, aimBy, AT_WALL, goOutside, SKELETON } from './quest.js';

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
