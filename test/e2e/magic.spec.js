import { createGame, expect, expectShown, heroOf, startTwoPlayerGame, test } from './game.js';
import {
  aimAtEnemy, ARCHER, button, GATE, heroWindow, killSkeleton, learn, part, row, shootArcher, SKELETON, skillButton, walkToPlace, weaponOf,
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

test('AC3.3 of Frost and Lightning: the window shows six trees, and what Frost Nova and Chain Lightning need', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await alice.keyboard.press('k');
  await expect(part(alice, 'Skills').getByRole('heading', { level: 4 })).toHaveText(['Blade', 'Bow', 'Endurance', 'Fire', 'Frost', 'Lightning']);
  for (const [name, first] of [['Frost Nova', 'Ice Bolt'], ['Chain Lightning', 'Lightning']]) {
    await expect(row(alice, 'Skills', name)).toContainText('Needs 20 Intelligence');
    await expect(row(alice, 'Skills', name)).toContainText(`Needs ${first}`);
    await expect(skillButton(alice, `${name} +1`)).toBeDisabled();
  }
});

// Notes in the page, each frame from now on, each health of an enemy, and how it looks and walks while it is slow and while it
// is not: the longest time of a slow in ms, how fast it walks at most, and how much more blue than red the page drew the
// middle of its body, on average. Also the skill of each bolt of a hero, by its ID. Returns a function that reads the notes
async function noteEnemy(page, id) {
  await page.evaluate(([id, BODY_HEIGHT_PX]) => {
    const notes = { healths: [], bolts: {}, slowMs: 0, speeds: { slow: 0, usual: 0 }, blues: { slow: [], usual: [] } };
    window.noted = notes;
    let slowSince = null;
    const look = (timestamp) => {
      requestAnimationFrame(look);
      const { ctx, gameStateManager } = window.gameInstance;
      const objects = Object.values(gameStateManager.gameObjects);
      for (const { serverState: { objectType, fac, id: bolt, atk } } of objects) if (objectType === 'bolt' && fac === 'heroes') notes.bolts[bolt] = atk;
      const enemy = objects.find(({ serverState }) => serverState.id === id);
      if (!enemy || enemy.serverState.dead) return;
      const { h, slow, dx, dy } = enemy.serverState;
      if (h !== notes.healths.at(-1)) notes.healths.push(h);
      const part = slow ? 'slow' : 'usual';
      slowSince = slow ? slowSince ?? timestamp : null;
      if (slow) notes.slowMs = Math.max(notes.slowMs, timestamp - slowSince);
      notes.speeds[part] = Math.max(notes.speeds[part], Math.hypot(dx, dy));
      // The game requested its callback for this frame first, so it has already drawn
      const { predictedX, predictedY } = enemy.interpPosition(timestamp);
      const { x, y } = gameStateManager.camera.toCanvas({ x: predictedX, y: predictedY });
      const middle = ctx.getTransform().transformPoint({ x, y: y - BODY_HEIGHT_PX });
      const { data } = ctx.getImageData(Math.floor(middle.x) - 5, Math.floor(middle.y) - 5, 11, 11);
      let blue = 0;
      for (let i = 0; i < data.length; i += 4) blue += data[i + 2] - data[i];
      notes.blues[part].push(blue / (data.length / 4));
    };
    requestAnimationFrame(look);
  }, [id, 18]);
  return () => page.evaluate(() => {
    const { blues, ...notes } = window.noted;
    const averageOf = (values) => values.reduce((sum, value) => sum + value, 0) / values.length;
    return { ...notes, blues: { slow: averageOf(blues.slow), usual: averageOf(blues.usual) } };
  });
}

// Alice gets to level 2 with the archer, learns a spell and hits the skeleton outside with it once, through the gate of the
// camp, where it does not see her. Returns what each page reads of it, first that of Alice
async function hitSkeletonWith(newPlayerPage, spell, id) {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await shootArcher(alice, 'Alice');
  await learn(alice, 'Alice', spell, id);
  await expectShown([alice], '1', spell);
  await walkToPlace(alice, 'Alice', { x: GATE.x, y: 200 });
  await walkToPlace(alice, 'Alice', { x: 330, y: 200 });
  await walkToPlace(bob, 'Bob', { x: 280, y: 200 });
  const notes = await Promise.all([alice, bob].map(page => noteEnemy(page, SKELETON)));
  // A bolt can miss while the skeleton walks
  await expect.poll(async () => {
    if ((await notes[0]()).healths.length > 1) return true;
    await aimAtEnemy(alice, SKELETON);
    await alice.keyboard.press('1');
    return false;
  }, { intervals: [200], timeout: 30_000 }).toBe(true);
  return notes;
}

// Longer than 15 s, as level 2 takes a kill
test('AC1.1 of Frost: a player hits a skeleton with Ice Bolt for 20 health, and both see it bluish and half as fast for 2 s', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const notes = await hitSkeletonWith(newPlayerPage, 'Ice Bolt', 'icebolt');
  for (const notesOf of notes) {
    // It comes for Alice, slowly at first
    await expect.poll(async () => (await notesOf()).speeds.usual).toBeGreaterThan(90);
    const { healths, bolts, slowMs, speeds, blues } = await notesOf();
    expect(healths.slice(0, 2)).toEqual([150, 130]);
    expect(new Set(Object.values(bolts))).toEqual(new Set(['icebolt']));
    // A page on a busy machine draws a slow for a little longer or shorter
    expect(slowMs).toBeGreaterThan(1700);
    expect(slowMs).toBeLessThan(2400);
    expect(speeds.slow).toBeGreaterThan(40);
    expect(speeds.slow).toBeLessThan(48);
    expect(blues.slow - blues.usual).toBeGreaterThan(40);
  }
});

// Longer than 15 s, as level 2 takes a kill
test('AC2.1 of Lightning: a player hits a skeleton with Lightning for 22 health, as the other player sees', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const notes = await hitSkeletonWith(newPlayerPage, 'Lightning', 'lightning');
  for (const notesOf of notes) {
    await expect.poll(async () => (await notesOf()).healths.slice(0, 2)).toEqual([150, 128]);
    const { bolts, slowMs } = await notesOf();
    expect(new Set(Object.values(bolts))).toEqual(new Set(['lightning']));
    expect(slowMs).toBe(0);
  }
});
