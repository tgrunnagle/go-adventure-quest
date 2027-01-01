import { createGame, expect, expectHeroGets, expectRolls, expectStrikes, heldObjects, heroOf, openMenu, startTwoPlayerGame, test } from './game.js';
import { enemyOf, noteSent, onScreen, shootArcher, skillButton, walkTo, weaponOf } from './quest.js';

// Gives the page a controller that a test holds with holdPad(). It stands in for the
// browser's, which Playwright cannot press.
const addPad = (page) => page.addInitScript(() => {
  const pad = {
    index: 0, connected: true, mapping: 'standard',
    axes: [0, 0, 0, 0], buttons: Array.from({ length: 17 }, () => ({ pressed: false, value: 0 })),
  };
  window.testPad = pad;
  navigator.getGamepads = () => [pad];
});

// Holds these axes and buttons and nothing else, until the game has read them
const holdPad = (page, { axes = {}, buttons = [] } = {}) => page.evaluate((held) => new Promise((resolve) => {
  window.testPad.axes = window.testPad.axes.map((_, i) => held.axes[i] ?? 0);
  window.testPad.buttons = window.testPad.buttons.map((_, i) => ({
    pressed: held.buttons.includes(i), value: Number(held.buttons.includes(i)),
  }));
  requestAnimationFrame(() => requestAnimationFrame(resolve));
}), { axes, buttons });

const A = 0;
const B = 1;
const Y = 3;
const RIGHT_BUMPER = 5;
const LEFT_TRIGGER = 6;
const RIGHT_TRIGGER = 7;

// Outside the gate of the camp, near the enemy that stands there
const OUTSIDE_X = 480;
const ENEMY = 'enemy-30-9';

// Both pages have a controller, and only Alice's is used
const startGameWithPads = (newPlayerPage) => startTwoPlayerGame(async () => {
  const page = await newPlayerPage();
  await addPad(page);
  return page;
});

const aliceX = async (page) => (await heroOf(page, 'Alice')).x;

test('a player who holds the left stick moves in the other browser', async ({ newPlayerPage }) => {
  const { alice, bob } = await startGameWithPads(newPlayerPage);
  const startX = await aliceX(bob);
  await holdPad(alice, { axes: { 0: 1 } });
  await expect.poll(async () => await aliceX(bob) - startX, { intervals: [30] }).toBeGreaterThan(40);
  await holdPad(alice);
});

test('a player aims with the right stick and strikes an enemy with the right trigger', async ({ newPlayerPage }) => {
  const { alice, bob } = await startGameWithPads(newPlayerPage);
  await walkTo(alice, 'Alice', 'x', OUTSIDE_X);
  const { mh } = await enemyOf(alice, ENEMY);
  // It comes to her. Each blow goes where the enemy is by then
  await expect.poll(async () => {
    const [hero, enemy] = [await heroOf(alice, 'Alice'), await enemyOf(alice, ENEMY)];
    const { x, y } = onScreen({ x: enemy.x - hero.x, y: enemy.y - hero.y });
    const axes = { 2: x / Math.hypot(x, y), 3: y / Math.hypot(x, y) };
    await holdPad(alice, { axes, buttons: [RIGHT_TRIGGER] });
    await holdPad(alice, { axes });
    return (await enemyOf(bob, ENEMY)).h;
  }, { intervals: [50], timeout: 15_000 }).toBeLessThan(mh);
});

test('AC2.7: B rolls and does not strike, A does nothing, and RT strikes', async ({ newPlayerPage }) => {
  const { alice, bob } = await startGameWithPads(newPlayerPage);
  const start = await heroOf(alice, 'Alice');
  // Its type, or that of an action
  const sent = [];
  await alice.exposeFunction('noteSent', (type) => { sent.push(type); });
  await alice.evaluate(() => {
    const game = window.gameInstance;
    const send = game.sendMessage.bind(game);
    game.sendMessage = (type, payload) => {
      window.noteSent(type === 'Action' ? payload.type : type);
      return send(type, payload);
    };
  });
  await holdPad(alice);
  await holdPad(alice, { buttons: [A] });
  await holdPad(alice);
  // Long enough for a message that should not come, and for what it would do
  await alice.waitForTimeout(300);
  expect(sent.filter(type => type !== 'ClientState')).toEqual([]);
  expect(await heroOf(bob, 'Alice')).toMatchObject({ x: start.x, y: start.y, sw: '' });

  await expectStrikes(alice, 'Alice', async () => {
    await holdPad(alice, { buttons: [RIGHT_TRIGGER] });
    await holdPad(alice);
  }, bob);
  expect(sent).toContain('Click');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).sw).toBe('');

  // Without a stick, away from where she looks, which is down as she starts
  sent.length = 0;
  let strikes = 0;
  await alice.exposeFunction('noteStrike', () => { strikes++; });
  await alice.evaluate(() => {
    const look = () => {
      const { gameObjects } = window.gameInstance.gameStateManager;
      if (Object.values(gameObjects).some(({ serverState }) => serverState.name === 'Alice' && serverState.sw)) window.noteStrike();
      requestAnimationFrame(look);
    };
    look();
  });
  await expectRolls(alice, 'Alice', async () => {
    await holdPad(alice, { buttons: [B] });
    await holdPad(alice);
  }, bob);
  await expect.poll(async () => (await heroOf(bob, 'Alice')).act).toBe('');
  expect(sent.filter(type => type !== 'ClientState')).toEqual(['dodge']);
  expect(strikes).toBe(0);
  const end = await heroOf(bob, 'Alice');
  expect(Math.hypot(end.x - start.x, end.y - start.y)).toBeGreaterThan(80);
});

// The other controls are in frontend/tests/gamepad.test.mjs
test('AC2.2 of the active skills, AC2.7 of the slots: A uses the skill in slot 1, whatever it is, where the right stick aims, and does not strike', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const sent = [];
  let isAlice = true;
  const { alice, bob } = await startTwoPlayerGame(async () => {
    const page = await newPlayerPage();
    await addPad(page);
    if (isAlice) sent.push(noteSent(page, 'Action'), noteSent(page, 'Click'), noteSent(page, 'Key'));
    isAlice = false;
    return page;
  });
  const [actions, clicks, keys] = sent;
  await shootArcher(alice, 'Alice');
  await alice.keyboard.press('k');
  await skillButton(alice, 'Bash +1').click();
  await alice.keyboard.press('k');
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('sword');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).skills).toBe('bash:1');

  await holdPad(alice);
  for (const list of sent) list.length = 0;
  await expectHeroGets('atk', alice, 'Alice', async () => {
    await holdPad(alice, { axes: { 2: -1 }, buttons: [A] });
    // The left of the screen is south-west on the ground
    await expect.poll(async () => Math.cos((await heroOf(bob, 'Alice')).dir - 3 * Math.PI / 4)).toBeGreaterThan(0.99);
    await holdPad(alice);
  }, bob);
  expect(actions).toMatchObject([{ type: 'skill', target: 'bash' }]);
  expect([...clicks, ...keys]).toEqual([]);

  // The point goes into another skill, which takes the slot that is free again
  await alice.keyboard.press('k');
  await skillButton(alice, 'Bash \u22121').click();
  await skillButton(alice, 'Challenge +1').click();
  await alice.keyboard.press('k');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).bar).toBe('challenge,,,');
  for (const list of sent) list.length = 0;
  await expectHeroGets('atk', alice, 'Alice', async () => {
    await holdPad(alice, { buttons: [A] });
    await holdPad(alice);
  }, bob);
  expect(actions).toMatchObject([{ type: 'skill', target: 'challenge' }]);
});

test('AC1.7: LT and the right mouse button hold the guard, and it stays up while either is held', async ({ newPlayerPage }) => {
  const { alice, bob } = await startGameWithPads(newPlayerPage);
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  const act = async () => (await heroOf(bob, 'Alice')).act;
  await alice.locator('canvas').hover();
  await holdPad(alice);
  const devices = {
    mouse: { press: () => alice.mouse.down({ button: 'right' }), letGo: () => alice.mouse.up({ button: 'right' }) },
    pad: { press: () => holdPad(alice, { buttons: [LEFT_TRIGGER] }), letGo: () => holdPad(alice) },
  };
  for (const [first, second] of [[devices.mouse, devices.pad], [devices.pad, devices.mouse]]) {
    await first.press();
    await expect.poll(act).toBe('guard');
    await second.press();
    await first.letGo();
    // Long enough for a release that should not come
    await alice.waitForTimeout(300);
    expect(await act()).toBe('guard');
    await second.letGo();
    await expect.poll(act).toBe('');
  }
});

test('the game page tells a player how to use an Xbox controller', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await openMenu(alice);
  // Shown without opening the controls: a controller does nothing until it is connected
  await expect(alice.getByText('press any button on it to connect it')).toBeVisible();

  const instructions = alice.locator('.instructions');
  await instructions.getByText('Controls', { exact: true }).click();
  for (const text of [
    'Left stick or D-pad to walk', 'Right stick to aim, RT or X to strike, B to roll, hold LT to guard',
    'A, LB and a press of the left or the right stick to use the skills in slots 1 to 4', 'Y to pick up a weapon or to talk, RB for your next weapon',
    'In a conversation, up and down on the D-pad to choose an answer and A to give it',
  ]) {
    await expect(instructions.getByText(text)).toBeVisible();
  }
});

test('AC3.2: Y picks up a weapon, and RB goes through the weapons', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await addPad(alice);
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const { id } = await heroOf(alice, 'Alice');
  await holdPad(alice);
  const press = async (button) => {
    await holdPad(alice, { buttons: [button] });
    await holdPad(alice);
  };
  const owners = async () => Object.fromEntries((await heldObjects(alice, 'item')).map(({ kind, own }) => [kind, own]));
  const weapon = async () => (await heroOf(alice, 'Alice')).wpn;

  // The bow and the longsword in the camp
  await walkTo(alice, 'Alice', 'y', 265);
  await walkTo(alice, 'Alice', 'x', 235);
  await press(Y);
  await expect.poll(owners).toEqual({ bow: id, longsword: '' });
  await walkTo(alice, 'Alice', 'x', 325);
  await press(Y);
  await expect.poll(owners).toEqual({ bow: id, longsword: id });
  expect(await weapon()).toBe('sword');
  for (const next of ['longsword', 'bow', 'sword', 'longsword']) {
    await press(RIGHT_BUMPER);
    await expect.poll(weapon).toBe(next);
  }
});
