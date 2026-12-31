import {
  closeRoomSettings, createGame, exitGame, expect, expectInGame, expectShown, heldObjects, heroOf, menuOf, openRoomSettings, startTwoPlayerGame, test,
} from './game.js';
import { BOW, enemyOf, noteSent, strike, walkToPlace, weaponOf } from './quest.js';

// In the Vale: the gate of the camp at the start, to its south, and an archer that stands alone in reach of a bow from it.
// It gives 40 experience, with which level 2 begins
const GATE = { x: 240, y: 342 };
const ARCHER = 'enemy-5-28';

const levelOf = async (page, name) => {
  const hero = await heroOf(page, name);
  return hero && { lvl: hero.lvl, xp: hero.xp, kills: hero.kills };
};

const heroWindow = (page) => page.getByRole('dialog', { name: 'Hero' });
const inventoryWindow = (page) => page.getByRole('dialog', { name: 'Inventory' });
const button = (page, name) => heroWindow(page).getByRole('button', { name, exact: true });
const attribute = (page, name) => heroWindow(page).getByRole('listitem').filter({ hasText: name });
const ADD_BUTTONS = ['Strength', 'Dexterity', 'Constitution'].flatMap(name => [`${name} +1`, `${name} +5`]);

// What the page knows of the numbers of a hero that its attributes change
const fullOf = async (page, name) => {
  const hero = await heroOf(page, name);
  return hero && { mh: hero.mh, mst: hero.mst, attrs: hero.attrs };
};

// The player of a new hero fetches the bow of the camp and shoots the archer with it
async function shootArcher(page, name) {
  await walkToPlace(page, name, BOW);
  await page.keyboard.press('e');
  await expect.poll(async () => (await heldObjects(page, 'item')).find(({ kind }) => kind === 'bow')?.own).toBe((await heroOf(page, name)).id);
  await page.keyboard.press('q');
  await expect.poll(() => weaponOf(page, name)).toBe('bow');
  await walkToPlace(page, name, GATE);
  await expect.poll(async () => {
    await strike(page, ARCHER);
    return (await enemyOf(page, ARCHER)).dead;
  }, { intervals: [100], timeout: 25_000 }).toBe(true);
}

test('AC1.1: a kill gives its experience to every hero of the zone, and both players see their new level', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expectShown([alice, bob], 'Level 1');
  const { x, y } = await heroOf(bob, 'Bob');

  await shootArcher(alice, 'Alice');
  for (const page of [alice, bob]) {
    await expect.poll(() => levelOf(page, 'Alice')).toEqual({ lvl: 2, xp: 40, kills: 1 });
    await expect.poll(() => levelOf(page, 'Bob')).toEqual({ lvl: 2, xp: 40, kills: 0 });
  }
  await expectShown([alice, bob], 'Level 2');
  // Bob stood at the start all the while
  const hero = await heroOf(bob, 'Bob');
  expect([hero.x, hero.y]).toEqual([x, y]);
});

test('AC2.1: a player that has nothing but its level leaves, plays the world again from the lobby, and has it still', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await shootArcher(alice, 'Alice');
  await expect.poll(() => levelOf(alice, 'Alice')).toEqual({ lvl: 2, xp: 40, kills: 1 });
  await alice.keyboard.press('i');
  await alice.getByRole('dialog', { name: 'Inventory' }).getByRole('listitem').filter({ hasText: 'Bow' })
    .getByRole('button', { name: 'Drop' }).click();
  const nothing = async () => {
    const [hero, items] = [await heroOf(alice, 'Alice'), await heldObjects(alice, 'item')];
    return hero && { checkpoint: hero.cp, items: items.filter(({ own }) => own === hero.id).length };
  };
  await expect.poll(nothing).toEqual({ checkpoint: '', items: 0 });

  await exitGame(alice);
  await alice.getByRole('button', { name: 'Play Browser test', exact: true }).click();
  await expectInGame(alice, 'Alice');
  // The kills are those of this visit
  await expect.poll(() => levelOf(alice, 'Alice')).toEqual({ lvl: 2, xp: 40, kills: 0 });
  await expectShown([alice], 'Level 2');
  expect(await nothing()).toEqual({ checkpoint: '', items: 0 });
});

test('AC1.1 of the attributes: a player puts its points into Constitution, takes them back, and puts them into Strength, and both players see it', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await shootArcher(alice, 'Alice');
  await expect.poll(() => levelOf(alice, 'Alice')).toEqual({ lvl: 2, xp: 40, kills: 1 });
  const bothSee = async (want) => {
    for (const page of [alice, bob]) await expect.poll(() => fullOf(page, 'Alice')).toEqual(want);
  };
  await bothSee({ mh: 100, mst: 100, attrs: '' });

  await alice.keyboard.press('k');
  for (let i = 0; i < 3; i++) await button(alice, 'Constitution +1').click();
  await bothSee({ mh: 106, mst: 103, attrs: 'con:3' });
  await expect(attribute(alice, 'Constitution')).toContainText('Constitution 13+6 health, +3 stamina');
  await button(alice, 'Constitution \u22121').click();
  await bothSee({ mh: 104, mst: 102, attrs: 'con:2' });
  await button(alice, 'Take back all points').click();
  await bothSee({ mh: 100, mst: 100, attrs: '' });
  await button(alice, 'Strength +5').click();
  await bothSee({ mh: 100, mst: 100, attrs: 'str:3' });
  // Bob got the experience too, and his points are his own
  expect(await fullOf(bob, 'Bob')).toEqual({ mh: 100, mst: 100, attrs: '' });
  await expect(bob.getByRole('button', { name: 'Hero (K): 3', exact: true })).toBeVisible();
});

test('AC3.1 of the attributes: K and the button open and close the window, one window is open at a time, and no click in it is an attack', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const [clicks, actions] = [noteSent(alice, 'Click'), noteSent(alice, 'Action')];
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const openButton = alice.getByRole('button', { name: 'Hero (K)', exact: true });

  await expect(heroWindow(alice)).toHaveCount(0);
  await alice.keyboard.press('k');
  await expect(heroWindow(alice)).toBeVisible();
  await alice.keyboard.press('k');
  await expect(heroWindow(alice)).toHaveCount(0);
  await openButton.click();
  await expect(heroWindow(alice)).toBeVisible();
  await openButton.click();
  await expect(heroWindow(alice)).toHaveCount(0);

  await alice.keyboard.press('k');
  await alice.keyboard.press('i');
  await expect(inventoryWindow(alice)).toBeVisible();
  await expect(heroWindow(alice)).toHaveCount(0);
  await openButton.click();
  await expect(heroWindow(alice)).toBeVisible();
  await expect(inventoryWindow(alice)).toHaveCount(0);

  await heroWindow(alice).getByRole('heading').click();
  await attribute(alice, 'Strength').locator('strong').click();
  await alice.waitForTimeout(200);
  expect(clicks).toEqual([]);
  expect((await heroOf(alice, 'Alice')).sw).toBe('');
  // The canvas beside it still takes them
  await alice.locator('canvas').click({ position: { x: 60, y: 400 } });
  await expect.poll(() => clicks.length).toBeGreaterThan(0);
  await button(alice, 'Close').click();
  await expect(heroWindow(alice)).toHaveCount(0);

  // The menu opens in its place too, and it in place of the menu
  await alice.keyboard.press('k');
  await alice.keyboard.press('Escape');
  await expect(menuOf(alice)).toBeVisible();
  await expect(heroWindow(alice)).toHaveCount(0);
  await alice.keyboard.press('k');
  await expect(heroWindow(alice)).toBeVisible();
  await expect(menuOf(alice)).toBeHidden();

  await openRoomSettings(alice);
  await alice.getByLabel('World Name').fill('');
  await alice.getByLabel('World Name').pressSequentially('kraken');
  await expect(alice.getByLabel('World Name')).toHaveValue('kraken');
  await closeRoomSettings(alice, 'Cancel');
  await expect(heroWindow(alice)).toHaveCount(0);
  expect(actions).toEqual([]);
});

test('AC3.2, AC3.3 of the attributes: points can be spent from level 2 on, and the inventory shows the damage with them', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await alice.keyboard.press('k');
  await expect(heroWindow(alice)).toContainText('Level 1, 0 free points');
  for (const name of ADD_BUTTONS) await expect(button(alice, name)).toBeDisabled();
  await alice.keyboard.press('k');

  await shootArcher(alice, 'Alice');
  await alice.getByRole('button', { name: 'Hero (K): 3', exact: true }).click();
  await expect(heroWindow(alice)).toContainText('Level 2, 3 free points');
  for (const name of ADD_BUTTONS) await expect(button(alice, name)).toBeEnabled();
  await button(alice, 'Strength +5').click();
  await expect(attribute(alice, 'Strength')).toContainText('Strength 13+3% melee damage');
  for (const name of ADD_BUTTONS) await expect(button(alice, name)).toBeDisabled();
  await expect(button(alice, 'Dexterity \u22121')).toBeDisabled();
  await expect(alice.getByRole('button', { name: 'Hero (K)', exact: true })).toBeVisible();

  await alice.keyboard.press('i');
  await expect(inventoryWindow(alice).getByRole('listitem').filter({ hasText: 'Sword' })).toContainText('26 damage, melee');
  await expect(inventoryWindow(alice).getByRole('listitem').filter({ hasText: 'Bow' })).toContainText('15 damage, ranged');
});

test('AC4.1 of the attributes: a player with 13 Constitution leaves, plays the world again from the lobby, and has it still', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await shootArcher(alice, 'Alice');
  await alice.keyboard.press('k');
  await button(alice, 'Constitution +5').click();
  const want = { mh: 106, mst: 103, attrs: 'con:3' };
  await expect.poll(() => fullOf(alice, 'Alice')).toEqual(want);

  await exitGame(alice);
  await alice.getByRole('button', { name: 'Play Browser test', exact: true }).click();
  await expectInGame(alice, 'Alice');
  await expect.poll(() => fullOf(alice, 'Alice')).toEqual(want);
  await alice.keyboard.press('k');
  await expect(attribute(alice, 'Constitution')).toContainText('Constitution 13');
});
