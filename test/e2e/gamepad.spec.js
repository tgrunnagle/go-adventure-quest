import {
  aimAt, createGame, DRAW_MS, expect, expectOnGround, expectShown, heldPlayers, startTwoPlayerGame, test,
} from './game.js';
import { heldObjects, heroOf, QUEST_MAP, walkTo } from './quest.js';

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

const Y = 3;
const RIGHT_BUMPER = 5;
const RIGHT_TRIGGER = 7;

// Both pages have a controller, and only Alice's is used
const startGameWithPads = (newPlayerPage) => startTwoPlayerGame(async () => {
  const page = await newPlayerPage();
  await addPad(page);
  return page;
});

const aliceX = async (page) => (await heldPlayers(page)).find(({ name }) => name === 'Alice').x;

test('a player who holds the left stick moves in the other browser', async ({ newPlayerPage }) => {
  const { alice, bob } = await startGameWithPads(newPlayerPage);
  const startX = await aliceX(bob);
  const middleX = await bob.evaluate(() => window.gameInstance.canvasSizeX / 2);
  const direction = startX < middleX ? 1 : -1;

  await holdPad(alice, { axes: { 0: direction } });
  await expect.poll(async () => (await aliceX(bob) - startX) * direction).toBeGreaterThan(40);
  await holdPad(alice);
});

test('a player kills another with the right stick and the right trigger', async ({ newPlayerPage }) => {
  const { alice, bob } = await startGameWithPads(newPlayerPage);
  await expectOnGround(alice);

  const { angle } = await aimAt(alice, 'Alice', 'Bob');
  const axes = { 2: Math.cos(angle), 3: Math.sin(angle) };
  await holdPad(alice, { axes });
  await holdPad(alice, { axes, buttons: [RIGHT_TRIGGER] });
  await alice.waitForTimeout(DRAW_MS);
  await holdPad(alice, { axes });

  // The arrow between the names is only in the kill feed
  await expectShown([alice, bob], 'Alice', ' \u2192 ', 'Bob');
  for (const page of [alice, bob]) {
    expect((await heldPlayers(page)).map(({ name, dead }) => ({ name, dead })))
      .toEqual([{ name: 'Alice', dead: false }, { name: 'Bob', dead: true }]);
  }
});

test('the game page tells a player how to use an Xbox controller', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  // Shown without opening the controls: a controller does nothing until it is connected
  await expect(alice.getByText('press any button on it to connect it')).toBeVisible();

  const instructions = alice.locator('.instructions');
  await instructions.getByText('Controls', { exact: true }).click();
  for (const text of [
    'Left stick or D-pad to move, up to jump, and down to fall fast', 'A also jumps, LB or X to dash',
    'Right stick to aim, hold and release RT to shoot arrows', 'LT or B catches an arrow, or cancels a shot while drawing',
  ]) {
    await expect(instructions.getByText(text)).toBeVisible();
  }
});

test('AC3.2: Y picks up a weapon of the quest, and RB goes through the weapons', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await addPad(alice);
  await createGame(alice, 'Alice', QUEST_MAP);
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
