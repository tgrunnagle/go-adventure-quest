import { createGame, expect, expectShown, test } from './game.js';
import { enemyOf, heldObjects, heroOf, joinQuest, QUEST_MAP, strike, walkTo } from './quest.js';

// In the Vale: a bow and a longsword in the camp at the start, the gate of the camp to the south, and an
// archer that stands alone in reach of it
const BOW = { x: 230, y: 270 };
const LONGSWORD = { x: 330, y: 270 };
const GATE = { x: 240, y: 342 };
const ARCHER = 'enemy-5-28';
const REACH = 40;

const inventoryWindow = (page) => page.getByRole('dialog', { name: 'Inventory' });
const entry = (page, weapon) => inventoryWindow(page).getByRole('listitem').filter({ hasText: weapon });
const weaponsListed = (page) => inventoryWindow(page).getByRole('listitem').locator('strong').allTextContents();

// The item of a kind that the page holds. Only one of each is near the start
const itemOf = async (page, kind) => (await heldObjects(page, 'item')).find(item => item.kind === kind);
const ownerOf = async (page, kind) => (await itemOf(page, kind))?.own;
const weaponOf = async (page, name) => (await heroOf(page, name))?.wpn;

async function enterVale(page, name) {
  const room = await createGame(page, name, QUEST_MAP);
  await expect.poll(() => heroOf(page, name)).toBeDefined();
  return room;
}

async function walkToPlace(page, name, { x, y }) {
  await walkTo(page, name, 'x', x);
  await walkTo(page, name, 'y', y);
}

// The payloads of the messages of a type that the page sends from now on. Call it before the page opens
// the game
function noteSent(page, type) {
  const sent = [];
  page.on('websocket', socket => socket.on('framesent', ({ payload }) => {
    const message = JSON.parse(payload);
    if (message.type === type) sent.push(message.payload);
  }));
  return sent;
}

test('AC2.1, AC2.2: a player kills an archer from afar with a bow, and drops it for another player', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const room = await enterVale(alice, 'Alice');
  const bob = await joinQuest(newPlayerPage, 'Bob', room);
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  const [aliceId, bobId] = [(await heroOf(alice, 'Alice')).id, (await heroOf(bob, 'Bob')).id];

  await walkToPlace(alice, 'Alice', BOW);
  await expectShown([alice], 'E: Bow', 'Weapon: Sword');
  await alice.keyboard.press('e');
  for (const page of [alice, bob]) await expect.poll(() => ownerOf(page, 'bow')).toBe(aliceId);
  await alice.keyboard.press('q');
  await expectShown([alice], 'Weapon: Bow');
  // In Bob's page the hero has the bow in its hands
  await expect.poll(() => weaponOf(bob, 'Alice')).toBe('bow');
  expect(await bob.evaluate((id) => window.gameInstance.gameStateManager.gameObjects[id].weaponPose('', 0).frame, aliceId)).toBe('heroBow0');

  // From here on Alice's page notes how near the archer comes, and Bob's the bolts of heroes that it holds
  await alice.evaluate(([heroId, archerId]) => {
    window.nearest = Infinity;
    setInterval(() => {
      const [hero, archer] = [heroId, archerId].map(id => window.gameInstance.gameStateManager.gameObjects[id]?.serverState);
      if (hero && archer && !archer.dead) window.nearest = Math.min(window.nearest, Math.hypot(hero.x - archer.x, hero.y - archer.y));
    }, 10);
  }, [aliceId, ARCHER]);
  await bob.evaluate(() => {
    window.boltsSeen = new Set();
    setInterval(() => Object.values(window.gameInstance.gameStateManager.gameObjects).forEach(({ serverState }) => {
      if (serverState.objectType === 'bolt' && serverState.fac === 'heroes') window.boltsSeen.add(serverState.id);
    }), 10);
  });
  await walkToPlace(alice, 'Alice', GATE);
  await expect.poll(async () => {
    await strike(alice, ARCHER);
    return (await enemyOf(alice, ARCHER)).dead;
  }, { intervals: [100], timeout: 25_000 }).toBe(true);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).kills).toBe(1);
  expect(await alice.evaluate(() => window.nearest)).toBeGreaterThan(100);
  expect(await bob.evaluate(() => window.boltsSeen.size)).toBeGreaterThanOrEqual(5);
  await expect.poll(async () => (await enemyOf(bob, ARCHER)).dead).toBe(true);

  await alice.keyboard.press('i');
  await entry(alice, 'Bow').getByRole('button', { name: 'Drop' }).click();
  for (const page of [alice, bob]) await expect.poll(() => ownerOf(page, 'bow')).toBe('');
  expect(await weaponOf(alice, 'Alice')).toBe('sword');
  const [{ x, y }, dropped] = [await heroOf(alice, 'Alice'), await itemOf(bob, 'bow')];
  expect([dropped.x, dropped.y]).toEqual([x, y]);

  await walkToPlace(bob, 'Bob', { x, y: y - REACH / 2 });
  await bob.keyboard.press('e');
  for (const page of [alice, bob]) await expect.poll(() => ownerOf(page, 'bow')).toBe(bobId);
  expect(await weaponsListed(alice)).toEqual(['Sword']);
  await bob.keyboard.press('i');
  expect(await weaponsListed(bob)).toEqual(['Sword', 'Bow']);
});

test('AC3.1: the window of the inventory follows pickups, equips and drops, and a click in it is no attack', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const clicks = noteSent(alice, 'Click');
  await enterVale(alice, 'Alice');
  await expect(inventoryWindow(alice)).toHaveCount(0);
  await alice.getByRole('button', { name: 'Inventory (I)' }).click();
  await expect(entry(alice, 'Sword')).toHaveText(/25 damage, melee\s*Equipped$/);
  await expect(entry(alice, 'Sword').getByRole('button')).toHaveCount(0);
  clicks.length = 0;

  // It stays open while the hero walks and picks up
  await walkToPlace(alice, 'Alice', BOW);
  await alice.keyboard.press('e');
  await expect.poll(() => weaponsListed(alice)).toEqual(['Sword', 'Bow']);
  await expect(entry(alice, 'Bow')).toContainText('15 damage, ranged');
  await walkToPlace(alice, 'Alice', LONGSWORD);
  await alice.keyboard.press('e');
  await expect.poll(() => weaponsListed(alice)).toEqual(['Sword', 'Longsword', 'Bow']);

  const longsword = entry(alice, 'Longsword');
  await longsword.getByRole('button', { name: 'Equip' }).click();
  await expect(longsword).toContainText('Equipped');
  await expect(longsword.getByRole('button', { name: 'Equip' })).toHaveCount(0);
  expect(await weaponOf(alice, 'Alice')).toBe('longsword');
  await longsword.getByRole('button', { name: 'Drop' }).click();
  await expect.poll(() => weaponsListed(alice)).toEqual(['Sword', 'Bow']);
  await expect(entry(alice, 'Sword').first()).toContainText('Equipped');
  await expect.poll(() => ownerOf(alice, 'longsword')).toBe('');

  // None of these clicks, nor one on the window itself, was sent as one in the room
  await inventoryWindow(alice).getByRole('heading').click();
  await alice.waitForTimeout(200);
  expect(clicks).toEqual([]);
  expect((await heroOf(alice, 'Alice')).sw).toBe('');
  // The canvas is under the window's left side and beside it
  await alice.locator('canvas').click({ position: { x: 60, y: 60 } });
  await expect.poll(async () => (await heroOf(alice, 'Alice')).sw, { intervals: [20] }).not.toBe('');
  expect(clicks.length).toBeGreaterThan(0);

  await alice.keyboard.press('i');
  await expect(inventoryWindow(alice)).toHaveCount(0);
  await alice.keyboard.press('i');
  await inventoryWindow(alice).getByRole('button', { name: 'Close' }).click();
  await expect(inventoryWindow(alice)).toHaveCount(0);
});

test('AC3.2: Q goes through the weapons, two further when pressed twice in an attack, and does nothing in a text field or for a spectator', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const actions = noteSent(alice, 'Action');
  await enterVale(alice, 'Alice');
  await walkToPlace(alice, 'Alice', BOW);
  await alice.keyboard.press('e');
  await expect.poll(() => ownerOf(alice, 'bow')).not.toBe('');
  await walkToPlace(alice, 'Alice', LONGSWORD);
  await alice.keyboard.press('e');
  await expect.poll(() => ownerOf(alice, 'longsword')).not.toBe('');

  for (const next of ['longsword', 'bow', 'sword']) {
    await alice.keyboard.press('q');
    await expect.poll(() => weaponOf(alice, 'Alice')).toBe(next);
  }

  // Notes each weapon that the hero has from here on
  await alice.evaluate(() => {
    const { gameStateManager } = window.gameInstance;
    window.weaponsSeen = new Set();
    setInterval(() => window.weaponsSeen.add(gameStateManager.gameObjects[gameStateManager.currentPlayerObjectId]?.serverState.wpn), 5);
  });
  await alice.keyboard.press(' ');
  // Only once the attack runs: an action that arrives before it is done before it
  await alice.waitForFunction(() => {
    const { gameStateManager } = window.gameInstance;
    return gameStateManager.gameObjects[gameStateManager.currentPlayerObjectId].serverState.sw !== '';
  });
  await alice.keyboard.press('q');
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('bow');
  expect(await alice.evaluate(() => [...window.weaponsSeen])).toEqual(['sword', 'bow']);

  actions.length = 0;
  await alice.getByRole('button', { name: 'Settings', exact: true }).click();
  await alice.getByLabel('Room Name').fill('');
  await alice.getByLabel('Room Name').pressSequentially('quiet');
  await expect(alice.getByLabel('Room Name')).toHaveValue('quiet');
  await alice.getByRole('button', { name: 'Cancel' }).click();
  expect(actions).toEqual([]);
  await expect(inventoryWindow(alice)).toHaveCount(0);

  await alice.keyboard.press('i');
  await expect(inventoryWindow(alice)).toBeVisible();
  await alice.getByRole('button', { name: 'Spectate' }).click();
  await expect(alice.getByText('You are spectating')).toBeVisible();
  await expect(inventoryWindow(alice)).toHaveCount(0);
  await expect(alice.getByRole('button', { name: 'Inventory (I)' })).toHaveCount(0);
  // What the hero held lies where it was
  await expect.poll(() => ownerOf(alice, 'longsword')).toBe('');
  for (const key of ['e', 'q', 'i']) await alice.keyboard.press(key);
  await alice.waitForTimeout(200);
  expect(actions).toEqual([]);
  await expect(inventoryWindow(alice)).toHaveCount(0);
});
