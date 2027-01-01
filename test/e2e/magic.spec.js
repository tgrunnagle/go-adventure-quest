import { createGame, expect, expectShown, heroOf, startTwoPlayerGame, test } from './game.js';
import {
  aimAtEnemy, ARCHER, button, GATE, heroWindow, killSkeleton, learn, row, shootArcher, skillButton, walkToPlace, weaponOf,
} from './quest.js';

const manaOf = async (page, name) => {
  const { mp, mmp } = await heroOf(page, name);
  return { mp, mmp };
};

// Notes in the page, each frame from now on, each health of an enemy, by its ID, the mana of the hero of a player each
// time that it is another, and the skill of each bolt of a hero, by its ID. Returns a function that reads the notes
async function noteMagic(page, name, enemyId) {
  await page.evaluate(([name, enemyId]) => {
    window.magic = { healths: [], manas: [], bolts: {} };
    const { healths, manas, bolts } = window.magic;
    const look = () => {
      const states = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState);
      const h = states.find(({ id }) => id === enemyId)?.h;
      if (h !== undefined && h !== healths.at(-1)) healths.push(h);
      const mp = states.find(({ objectType, name: its }) => objectType === 'hero' && its === name)?.mp;
      if (mp !== undefined && mp !== manas.at(-1)) manas.push(mp);
      for (const { objectType, fac, id, atk } of states) if (objectType === 'bolt' && fac === 'heroes') bolts[id] = atk;
      requestAnimationFrame(look);
    };
    look();
  }, [name, enemyId]);
  return () => page.evaluate(() => window.magic);
}

// Longer than 15 s, as level 2 takes a kill
test('AC1.1: a player puts three points into Intelligence, and some seconds later both players see 106 of 106 mana', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await shootArcher(alice, 'Alice');
  expect(await manaOf(alice, 'Alice')).toEqual({ mp: 100, mmp: 100 });
  const notes = await noteMagic(alice, 'Alice', ARCHER);
  await alice.keyboard.press('k');
  await button(alice, 'Intelligence +5').click();
  await expect(row(alice, 'Attributes', 'Intelligence')).toContainText('Intelligence 13+6 mana');
  for (const page of [alice, bob]) await expect.poll(() => manaOf(page, 'Alice')).toEqual({ mp: 106, mmp: 106 });
  // It came back point by point, and not at once
  const { manas } = await notes();
  expect([manas[0], manas.at(-1)]).toEqual([100, 106]);
  expect(manas.length).toBeGreaterThan(3);
});

test('AC2.6: the window shows what Fireball needs, and what Firebolt does with 13 Intelligence', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await shootArcher(alice, 'Alice');
  await alice.keyboard.press('k');
  const [firebolt, fireball] = ['Firebolt', 'Fireball'].map(name => row(alice, 'Skills', name));
  await expect(heroWindow(alice)).toContainText('Fire');
  await expect(fireball).toContainText('Needs 20 Intelligence');
  await expect(fireball).toContainText('Needs Firebolt');
  await expect(skillButton(alice, 'Fireball +1')).toBeDisabled();
  await button(alice, 'Intelligence +5').click();
  await skillButton(alice, 'Firebolt +1').click();
  // With the bow in hand, as a spell works with any weapon
  await expect(firebolt).toContainText('31 damage, next 39');
  await expect(firebolt).toContainText('11.9 mana, 1.48 s cooldown');
  await expect(fireball).toContainText('Needs 20 Intelligence');
  await expect(fireball).not.toContainText('Needs Firebolt');
});

// Longer than 15 s, as level 2 takes a kill, and then the player walks to the next enemy
test('AC2.1: with a sword in hand a player hits an archer with Firebolt for 30 health and 12 mana, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await killSkeleton(alice, 'Alice');
  await learn(alice, 'Alice', 'Firebolt', 'firebolt');
  await expectShown([alice], '1', 'Firebolt');
  // Back through the gate of the camp, and to the one in its south. Bob stands behind her
  await walkToPlace(alice, 'Alice', { x: 480, y: 200 });
  await walkToPlace(alice, 'Alice', { x: 330, y: 200 });
  await walkToPlace(alice, 'Alice', { x: GATE.x, y: 200 });
  await walkToPlace(alice, 'Alice', GATE);
  await walkToPlace(bob, 'Bob', { x: GATE.x, y: 280 });
  expect(await weaponOf(alice, 'Alice')).toBe('sword');
  await expect.poll(() => manaOf(alice, 'Alice')).toEqual({ mp: 100, mmp: 100 });

  const notes = await Promise.all([alice, bob].map(page => noteMagic(page, 'Alice', ARCHER)));
  // A bolt can miss while the archer walks
  await expect.poll(async () => {
    if ((await notes[0]()).healths.length > 1) return true;
    await aimAtEnemy(alice, ARCHER);
    await alice.keyboard.press('1');
    return false;
  }, { intervals: [200], timeout: 30_000 }).toBe(true);
  for (const notesOf of notes) {
    await expect.poll(async () => (await notesOf()).healths.slice(0, 2)).toEqual([75, 45]);
    const { manas, bolts } = await notesOf();
    expect(manas.slice(0, 2)).toEqual([100, 88]);
    expect(Object.keys(bolts).length).toBeGreaterThan(0);
    expect(Object.values(bolts).every(atk => atk === 'firebolt')).toBe(true);
  }
});
