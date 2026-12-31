import {
  closeMenu, closeRoomSettings, createGame, expect, expectRolls, heroOf, menuOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { aimAtEnemy, aimBy, SKELETON, walkTo } from './quest.js';

const ENEMY = SKELETON;

test('AC2.1: in open ground a roll moves the hero, on the page of the other player too', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  // In the camp, out of sight of every enemy, with a free way to the east
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  await walkTo(alice, 'Alice', 'x', 140);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dx).toBe(0);
  const start = await heroOf(bob, 'Alice');
  // Without a key held she rolls away from the mouse
  await aimBy(alice, 'Alice', -50, 0);
  await expectRolls(alice, 'Alice', () => alice.keyboard.press('Space'), bob);
  for (const page of [bob, alice]) {
    await expect.poll(async () => (await heroOf(page, 'Alice')).act).toBe('');
    const end = await heroOf(page, 'Alice');
    expect(end.x - start.x).toBeGreaterThan(100);
    expect(end.x - start.x).toBeLessThan(115);
    expect(Math.abs(end.y - start.y)).toBeLessThan(5);
  }
  expect((await heroOf(alice, 'Alice')).h).toBe(100);
});

test('AC2.7: Space rolls and does not strike, and in a text field it does neither', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  // What the hero has done, seen in each frame from here on
  await alice.evaluate(() => {
    window.done = new Set();
    const look = () => {
      const { gameObjects, currentPlayerObjectId } = window.gameInstance.gameStateManager;
      const { act, sw } = gameObjects[currentPlayerObjectId]?.serverState ?? {};
      [act, sw].filter(Boolean).forEach(part => window.done.add(part));
      requestAnimationFrame(look);
    };
    look();
  });
  const done = () => alice.evaluate(() => [...window.done].sort());
  await openRoomSettings(alice);
  const field = roomSettings(alice).getByRole('textbox').first();
  await field.fill('a');
  await field.press('Space');
  await field.press('b');
  await expect(field).toHaveValue('a b');
  // Long enough for a roll or an attack that should not begin
  await alice.waitForTimeout(400);
  expect(await done()).toEqual([]);
  await closeRoomSettings(alice, 'Cancel');

  await alice.keyboard.press('Space');
  await expect.poll(done).toEqual(['recover', 'roll']);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).act).toBe('');
  expect(await done()).toEqual(['recover', 'roll']);
});

// Notes in the page, each frame from now on, each change of what matters of the hero, and each event of its guard.
// Returns a function that reads the notes
async function noteFight(page, name) {
  await page.evaluate((name) => {
    const { gameStateManager } = window.gameInstance;
    window.fight = { heroes: [], defended: [] };
    let seen = '';
    const handle = gameStateManager.handleActorDefended.bind(gameStateManager);
    gameStateManager.handleActorDefended = (data) => {
      const hero = gameStateManager.gameObjects[data.objectID]?.serverState;
      if (hero?.name === name) window.fight.defended.push({ how: data.how, attackerID: data.attackerID, h: hero.h, st: hero.st });
      handle(data);
    };
    const look = () => {
      const hero = Object.values(gameStateManager.gameObjects).map(({ serverState }) => serverState)
        .find(state => state.objectType === 'hero' && state.name === name);
      if (hero) {
        const { act, h, st } = hero;
        if (JSON.stringify([act, h, st]) !== seen) window.fight.heroes.push({ act, h, st });
        seen = JSON.stringify([act, h, st]);
      }
      requestAnimationFrame(look);
    };
    look();
  }, name);
  return () => page.evaluate(() => window.fight);
}

test('AC1.1: a guard towards a skeleton costs stamina and no health until it breaks, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await walkTo(alice, 'Alice', 'x', 400);
  await aimBy(alice, 'Alice', 100, 0);
  const [fight, bobsFight] = [await noteFight(alice, 'Alice'), await noteFight(bob, 'Alice')];
  // Long before the first blow, so that it is not parried
  await alice.mouse.down({ button: 'right' });
  await expect.poll(async () => (await heroOf(bob, 'Alice')).act).toBe('guard');

  await expect.poll(async () => {
    await aimAtEnemy(alice, ENEMY);
    return (await fight()).defended.map(({ how }) => how);
  }, { intervals: [50], timeout: 30_000 }).toEqual(['block', 'block', 'block', 'break']);
  await alice.mouse.up({ button: 'right' });

  for (const read of [fight, bobsFight]) {
    await expect.poll(async () => (await read()).heroes.some(({ act }) => act === 'stagger')).toBe(true);
    const { defended, heroes } = await read();
    // Stamina comes back at once after the break, so a little of it may be there by the first update
    const broken = defended.at(-1);
    expect(broken.st).toBeLessThan(10);
    expect(defended).toEqual([
      { how: 'block', attackerID: ENEMY, h: 100, st: 70 },
      { how: 'block', attackerID: ENEMY, h: 100, st: 40 },
      { how: 'block', attackerID: ENEMY, h: 100, st: 10 },
      { how: 'break', attackerID: ENEMY, h: 86, st: broken.st },
    ]);
    const breakAt = heroes.findIndex(({ act }) => act === 'stagger');
    const raisedAt = heroes.findIndex(({ act }) => act === 'guard');
    for (const { act, h } of heroes.slice(raisedAt, breakAt)) expect({ act, h }).toEqual({ act: 'guard', h: 100 });
    expect(heroes[breakAt]).toMatchObject({ h: 86 });
  }
});

test('AC1.7: letting go of the button anywhere lowers the guard, and so does a loss of focus', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  // Whether the menu of the browser was kept closed, each time that it was asked for
  await alice.evaluate(() => {
    window.menusBlocked = [];
    window.addEventListener('contextmenu', (e) => window.menusBlocked.push(e.defaultPrevented));
  });
  const act = async () => (await heroOf(bob, 'Alice')).act;
  const canvas = await alice.locator('canvas').boundingBox();
  const middle = [canvas.x + canvas.width / 2, canvas.y + canvas.height / 2];
  const raise = async () => {
    await alice.mouse.move(...middle);
    await alice.mouse.down({ button: 'right' });
    await expect.poll(act).toBe('guard');
  };

  // Over the menu that has opened meanwhile (AC4.2 of #87)
  await raise();
  await alice.keyboard.press('Escape');
  const title = await menuOf(alice).getByRole('heading', { name: 'Menu' }).boundingBox();
  await alice.mouse.move(title.x + 5, title.y + 5);
  await alice.mouse.up({ button: 'right' });
  await expect.poll(act).toBe('');
  const menus = await alice.evaluate(() => window.menusBlocked);
  expect(menus.length).toBeGreaterThan(0);
  expect(menus.every(Boolean)).toBe(true);

  // A right press on the menu raises no guard
  await alice.mouse.down({ button: 'right' });
  await alice.waitForTimeout(300);
  expect(await act()).toBe('');
  await alice.mouse.up({ button: 'right' });
  await closeMenu(alice);

  // The same with the inventory
  await raise();
  await alice.keyboard.press('i');
  const inventory = alice.getByRole('dialog', { name: 'Inventory' });
  await expect(inventory).toBeVisible();
  const box = await inventory.boundingBox();
  await alice.mouse.move(box.x + box.width / 2, box.y + 10);
  await alice.mouse.up({ button: 'right' });
  await expect.poll(act).toBe('');
  await alice.mouse.down({ button: 'right' });
  // Long enough for a guard that should not come up
  await alice.waitForTimeout(300);
  expect(await act()).toBe('');
  await alice.mouse.up({ button: 'right' });
  await alice.keyboard.press('i');
  await expect(inventory).toBeHidden();

  // The browser tells the page only that another window has the focus, not of the release there
  await raise();
  await alice.evaluate(() => window.dispatchEvent(new Event('blur')));
  await expect.poll(act).toBe('');
  await alice.mouse.up({ button: 'right' });
});
