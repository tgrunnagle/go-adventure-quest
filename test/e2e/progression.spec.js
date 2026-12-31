import { createGame, expect, expectInGame, expectShown, heldObjects, heroOf, startTwoPlayerGame, test } from './game.js';
import { BOW, enemyOf, strike, walkToPlace, weaponOf } from './quest.js';

// In the Vale: the gate of the camp at the start, to its south, and an archer that stands alone in reach of a bow from it.
// It gives 40 experience, with which level 2 begins
const GATE = { x: 240, y: 342 };
const ARCHER = 'enemy-5-28';

const levelOf = async (page, name) => {
  const hero = await heroOf(page, name);
  return hero && { lvl: hero.lvl, xp: hero.xp, kills: hero.kills };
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

  await alice.getByRole('button', { name: 'Exit Game' }).click();
  await expect(alice).toHaveURL('/');
  await alice.getByRole('button', { name: 'Play Browser test', exact: true }).click();
  await expectInGame(alice, 'Alice');
  // The kills are those of this visit
  await expect.poll(() => levelOf(alice, 'Alice')).toEqual({ lvl: 2, xp: 40, kills: 0 });
  await expectShown([alice], 'Level 2');
  expect(await nothing()).toEqual({ checkpoint: '', items: 0 });
});
