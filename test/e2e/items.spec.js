import {
  closeRoomSettings, createGame, expect, expectShown, heldObjects, heroOf, joinGame, openRoomSettings, test,
} from './game.js';
import { aimBy, AT_WALL, BOW, enemyOf, goOutside, lastFigure, LONGSWORD, noteFigures, noteSent, SKELETON, strike, strikeInReach, walkToPlace, weaponOf } from './quest.js';

// In the Vale: the gate of the camp at the start, to its south, and an archer that stands alone in reach of it
const GATE = { x: 240, y: 342 };
const ARCHER = 'enemy-5-28';
const REACH = 40;

const inventoryWindow = (page) => page.getByRole('dialog', { name: 'Inventory' });
const entry = (page, weapon) => inventoryWindow(page).getByRole('listitem').filter({ hasText: weapon });
const weaponsListed = (page) => inventoryWindow(page).getByRole('listitem').locator('strong').allTextContents();

// The item of a kind that the page holds. Only one of each is near the start
const itemOf = async (page, kind) => (await heldObjects(page, 'item')).find(item => item.kind === kind);
const ownerOf = async (page, kind) => (await itemOf(page, kind))?.own;

async function enterVale(page, name) {
  const room = await createGame(page, name);
  await expect.poll(() => heroOf(page, name)).toBeDefined();
  return room;
}

// Issue 108
test('AC2.1: a player goes from the sword to the bow and to the longsword, and another player sees each of them in its hand', async ({ newPlayerPage }) => {
  // It takes longer than 15 s on a busy machine: two walks with two pages open
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const room = await enterVale(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  for (const page of [alice, bob]) await noteFigures(page, 'Alice');
  // What is drawn with the body: each layer, if it is in the same frame as the body and at the same place, and the order of the parts is right
  const held = async (page) => {
    const figure = await lastFigure(page, 'Alice');
    if (!figure) return null;
    const { layers } = figure;
    const body = layers.find(({ layer }) => layer === 'hero');
    const isFitting = layers.every(shown => ['clip', 'direction', 'frame', 'x', 'y'].every(key => shown[key] === body[key]));
    const order = ['behind', 'body', 'front'];
    const isOrdered = layers.every(({ part }, i) => i === 0 || order.indexOf(layers[i - 1].part) < order.indexOf(part));
    return { clip: body.clip, others: [...new Set(layers.map(({ layer }) => layer))].filter(layer => layer !== 'hero'), isFitting, isOrdered };
  };
  const expectHeld = async (layer) => {
    for (const page of [alice, bob]) {
      await expect.poll(() => held(page)).toEqual({ clip: 'stand', others: [layer], isFitting: true, isOrdered: true });
    }
  };
  // Towards the viewer, where no body hides what a hand holds
  await aimBy(alice, 'Alice', 100, 100);
  await expectHeld('sword');
  for (const [kind, place, presses] of [['bow', BOW, 1], ['longsword', LONGSWORD, 2]]) {
    await walkToPlace(alice, 'Alice', place);
    await alice.keyboard.press('e');
    await expect.poll(() => ownerOf(alice, kind)).not.toBe('');
    for (let i = 0; i < presses; i++) {
      const before = await weaponOf(alice, 'Alice');
      await alice.keyboard.press('q');
      await expect.poll(() => weaponOf(alice, 'Alice')).not.toBe(before);
    }
    await expect.poll(() => weaponOf(bob, 'Alice')).toBe(kind);
    await aimBy(alice, 'Alice', 100, 100);
    await expectHeld(kind);
  }
});

test('AC2.1, AC2.2: a player kills an archer from afar with a bow, and drops it for another player', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const room = await enterVale(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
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
  await expect(entry(alice, 'Sword')).toHaveText(/22\u201328 damage, melee, 0\.4 s, reach 34\s*Equipped$/);
  await expect(entry(alice, 'Sword').getByRole('button')).toHaveCount(0);
  clicks.length = 0;

  // It stays open while the hero walks and picks up
  await walkToPlace(alice, 'Alice', BOW);
  await alice.keyboard.press('e');
  await expect.poll(() => weaponsListed(alice)).toEqual(['Sword', 'Bow']);
  await expect(entry(alice, 'Bow')).toContainText('12\u201318 damage, ranged, 0.6 s, range 360');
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

// Notes in the page from now on the damage of each hit that an enemy takes from a hero
const noteHits = (page, enemyId, heroId) => page.evaluate(([enemyId, heroId]) => {
  const { gameStateManager } = window.gameInstance;
  window.notedHits = [];
  const handle = gameStateManager.handleActorHit.bind(gameStateManager);
  gameStateManager.handleActorHit = (data) => {
    if (data.objectID === enemyId && data.attackerID === heroId) window.notedHits.push(data.damage);
    handle(data);
  };
}, [enemyId, heroId]);
const hitsOf = (page) => page.evaluate(() => window.notedHits);

// Longer than 15 s, as the player walks for the longsword and then to the skeleton
test('AC3.1 of the weapons: a player reads what a longsword does, and strikes a skeleton with it for 34 to 56 health, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const room = await enterVale(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();

  await walkToPlace(alice, 'Alice', LONGSWORD);
  await alice.keyboard.press('e');
  await alice.keyboard.press('i');
  await expect(entry(alice, 'Longsword')).toContainText('34\u201356 damage, melee, 0.7 s, reach 46');
  await expect(entry(alice, 'Sword').first()).toContainText('22\u201328 damage, melee, 0.4 s, reach 34');
  await entry(alice, 'Longsword').getByRole('button', { name: 'Equip' }).click();
  for (const page of [alice, bob]) await expect.poll(() => weaponOf(page, 'Alice')).toBe('longsword');
  await alice.keyboard.press('i');

  // Both pages hold the skeleton from the camp
  for (const page of [alice, bob]) await expect.poll(() => enemyOf(page, SKELETON)).toBeDefined();
  const { id } = await heroOf(alice, 'Alice');
  for (const page of [alice, bob]) await noteHits(page, SKELETON, id);
  const before = await enemyOf(alice, SKELETON);
  expect(before.h).toBe(before.mh);
  await walkToPlace(alice, 'Alice', { x: 330, y: 200 }); // Before the gate
  await goOutside(alice, 'Alice', AT_WALL);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SKELETON);
    return (await hitsOf(alice)).length;
  }, { intervals: [50], timeout: 25_000 }).toBeGreaterThan(0);
  const [lost] = await hitsOf(alice);
  expect(lost).toBeGreaterThanOrEqual(34);
  expect(lost).toBeLessThanOrEqual(56);
  await expect.poll(async () => (await hitsOf(bob))[0]).toBe(lost);
  // What the skeleton has left is the same in both pages, and that is less by what the blows did
  for (const page of [alice, bob]) {
    await expect.poll(async () => {
      const hits = await hitsOf(page);
      return (await enemyOf(page, SKELETON)).h === Math.max(0, before.mh - hits.reduce((sum, damage) => sum + damage, 0));
    }).toBe(true);
  }
});

test('AC3.2: Q goes through the weapons, two further when pressed twice in an attack, and does nothing in a text field', async ({ newPlayerPage }) => {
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
  await alice.locator('canvas').click();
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
  await openRoomSettings(alice);
  await alice.getByLabel('World Name').fill('');
  await alice.getByLabel('World Name').pressSequentially('quiet');
  await expect(alice.getByLabel('World Name')).toHaveValue('quiet');
  await closeRoomSettings(alice, 'Cancel');
  expect(actions).toEqual([]);
  await expect(inventoryWindow(alice)).toHaveCount(0);
});
