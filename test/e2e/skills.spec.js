import {
  closeRoomSettings, createGame, exitGame, expect, expectHeroGets, expectInGame, expectShown, heldObjects, heroOf, joinGame, openRoomSettings, shownTexts, startTwoPlayerGame, test,
} from './game.js';
import {
  aimAtEnemy, ARCHER, AT_WALL, BOW, button, enemyOf, fightUntil, GATE, goOutside, inHeroWindow, killSkeleton, learn, letGo, noteEnemies, noteSent, OUTSIDE, row, runAlong, runToHelp, shootArcher, SKELETON, skillButton, skillsOf, strike,
  STRIKE_FROM_PX, walkToPlace, weaponOf,
} from './quest.js';

// What a shot of the archer takes, as backend/pkg/quest/kinds.json has it
const ARCHER_DAMAGE = 15;

// Notes in the page, each frame from now on, each health of an enemy, the radius of each bolt of a
// hero, by its ID, and each text with the cooldowns of the hero, which changes with each use of a skill. Returns a
// function that reads the notes
async function noteHits(page, enemyId) {
  await page.evaluate((enemyId) => {
    window.hits = { healths: [], bolts: {}, uses: [] };
    const look = () => {
      const { gameObjects, currentPlayerObjectId } = window.gameInstance.gameStateManager;
      const h = gameObjects[enemyId]?.serverState.h;
      if (h !== undefined && h !== window.hits.healths.at(-1)) window.hits.healths.push(h);
      const cd = gameObjects[currentPlayerObjectId]?.serverState.cd;
      if (cd && !window.hits.uses.includes(cd)) window.hits.uses.push(cd);
      for (const { serverState: { objectType, fac, id, rad } } of Object.values(gameObjects)) {
        if (objectType === 'bolt' && fac === 'heroes') window.hits.bolts[id] = rad;
      }
      requestAnimationFrame(look);
    };
    look();
  }, enemyId);
  return () => page.evaluate(() => window.hits);
}

// Longer than 15 s, as level 2 takes a kill, and then both players walk to the next enemy
test('AC1.1: a player learns Bash and staggers a skeleton with it, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await shootArcher(alice, 'Alice');
  await learn(alice, 'Alice', 'Bash', 'bash');
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('sword');

  // Bob stands behind the wall, from where his page has the skeleton, but where it does not see him: it would fight him in
  // the gate and not come to Alice. So he goes down first, too
  await walkToPlace(bob, 'Bob', { x: 276, y: 280 });
  await walkToPlace(bob, 'Bob', { x: 380, y: 280 });
  await goOutside(alice, 'Alice', AT_WALL);
  const pages = [alice, bob];
  const hits = await Promise.all(pages.map(page => noteHits(page, SKELETON)));
  const staggered = await Promise.all(pages.map(page => noteEnemies(page, 'act')));
  await expect.poll(async () => {
    const [hero, skeleton] = [await heroOf(alice, 'Alice'), await enemyOf(alice, SKELETON)];
    if (Math.hypot(skeleton.x - hero.x, skeleton.y - hero.y) < STRIKE_FROM_PX + skeleton.rad) {
      await aimAtEnemy(alice, SKELETON);
      await alice.keyboard.press('1');
    }
    return (await hits[0]()).healths.length;
  }, { intervals: [50], timeout: 30_000 }).toBeGreaterThan(1);
  // Bash does 33 to 42 damage with a sword, and both pages see the same
  const [full, left] = (await hits[0]()).healths;
  expect(full).toBe(150);
  expect(full - left).toBeGreaterThanOrEqual(33);
  expect(full - left).toBeLessThanOrEqual(42);
  for (const i of [0, 1]) {
    await expect.poll(async () => (await hits[i]()).healths.slice(0, 2)).toEqual([full, left]);
    await expect.poll(staggered[i]).toContain(SKELETON);
  }
});

// Longer than 15 s, as level 2 takes a kill, and then the hero walks back for the bow and can miss the archer
test('AC1.2: a player moves the point to Heavy Shot and hits an archer with one bolt', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await killSkeleton(alice, 'Alice');
  await learn(alice, 'Alice', 'Bash', 'bash');
  await inHeroWindow(alice, async () => {
    await expect(skillButton(alice, 'Heavy Shot +1')).toBeDisabled();
    await skillButton(alice, 'Bash \u22121').click();
    await skillButton(alice, 'Heavy Shot +1').click();
    await expect.poll(() => skillsOf(alice, 'Alice')).toBe('heavy:1');
  });
  // In the slot that Bash has left free
  await expect.poll(async () => (await heroOf(alice, 'Alice')).bar).toBe('heavy,,,');

  // Back through the gate
  await walkToPlace(alice, 'Alice', { x: 480, y: 200 });
  await walkToPlace(alice, 'Alice', { x: 330, y: 200 });
  await walkToPlace(alice, 'Alice', BOW);
  await alice.keyboard.press('e');
  await expect.poll(async () => (await heldObjects(alice, 'item')).find(({ kind }) => kind === 'bow').own).not.toBe('');
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('bow');
  await walkToPlace(alice, 'Alice', GATE);
  const hits = await noteHits(alice, ARCHER);
  // A shot can miss while the archer walks
  await expect.poll(async () => {
    if ((await hits()).healths.length > 1) return true;
    await aimAtEnemy(alice, ARCHER);
    await alice.keyboard.press('1');
    return false;
  }, { intervals: [200], timeout: 40_000 }).toBe(true);
  // Heavy Shot does 24 to 36 damage
  const [full, left] = (await hits()).healths;
  expect(full).toBe(75);
  expect(full - left).toBeGreaterThanOrEqual(24);
  expect(full - left).toBeLessThanOrEqual(36);
  // Each use is one large bolt, also one that has just begun
  await expect.poll(async () => {
    const { bolts, uses } = await hits();
    return [uses.length > 0, Object.keys(bolts).length - uses.length];
  }).toEqual([true, 0]);
  expect(Object.values((await hits()).bolts).every(rad => rad === 8)).toBe(true);
});

test('AC2.1: each key uses its skill with its weapon, once for a press, and again when the seconds in the bar are over', async ({ newPlayerPage }) => {
  // Longer than 15 s: level 3 takes the experience of all three enemies, and Bash then has to cool down
  test.setTimeout(180_000);
  const alice = await newPlayerPage();
  const actions = noteSent(alice, 'Action');
  const used = () => actions.filter(({ type }) => type === 'skill').map(({ target }) => target);
  const room = await createGame(alice, 'Alice', 'arena');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expect.poll(() => heroOf(alice, 'Bob')).toBeDefined();
  // The bow lies near the start
  const bow = (await heldObjects(alice, 'item')).find(({ kind }) => kind === 'bow');
  await walkToPlace(alice, 'Alice', bow);
  await alice.keyboard.press('e');
  await expect.poll(async () => (await heldObjects(alice, 'item')).find(({ kind }) => kind === 'bow').own).not.toBe('');
  const isDone = async () => (await heroOf(alice, 'Alice')).lvl >= 3;
  await Promise.all([[alice, 'Alice'], [bob, 'Bob']].map(([page, name]) => fightUntil(page, name, isDone, { timeoutMs: 120_000 })));
  // From here on nobody has to live
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dead).toBe(false);
  await learn(alice, 'Alice', 'Bash', 'bash');
  await learn(alice, 'Alice', 'Heavy Shot', 'heavy');
  expect(await weaponOf(alice, 'Alice')).toBe('sword');
  await expectShown([alice], '1', 'Bash', '2', 'Heavy Shot', '3', '4');
  // The fight can take all of her stamina, and a press waits only for a moment
  await expect.poll(async () => (await heroOf(alice, 'Alice')).st).toBeGreaterThan(50);
  actions.length = 0;

  await alice.keyboard.press('2');
  await expectHeroGets('atk', alice, 'Alice', async () => {
    // The second one is a repeat, as of a key that is held down
    await alice.keyboard.down('1');
    await alice.keyboard.down('1');
  }, bob);
  await alice.keyboard.up('1');
  // The exact seconds are for quest.test.mjs, as a slow page can come to look later
  await expect.poll(async () => (await shownTexts(alice)).some(text => /^[1-4] s$/.test(text))).toBe(true);
  expect(used()).toEqual(['bash']);
  expect((await heroOf(bob, 'Alice')).cd).toMatch(/^bash:\d+$/);

  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('bow');
  await alice.keyboard.press('1');
  await expectHeroGets('atk', alice, 'Alice', () => alice.keyboard.press('2'), bob);
  expect(used()).toEqual(['bash', 'heavy']);
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('sword');

  // She stands still until the seconds are gone. No update says so
  await expect.poll(async () => (await shownTexts(alice)).filter(text => /^\d+ s$/.test(text)), { intervals: [50] }).toEqual([]);
  await expectHeroGets('atk', alice, 'Alice', () => alice.keyboard.press('1'), bob);

  actions.length = 0;
  await openRoomSettings(alice);
  await alice.getByLabel('World Name').fill('');
  await alice.getByLabel('World Name').pressSequentially('1234');
  await expect(alice.getByLabel('World Name')).toHaveValue('1234');
  await closeRoomSettings(alice, 'Cancel');
  expect(actions).toEqual([]);
});

test('AC2.3: the window shows what Bash does with 13 Strength, and that it needs a melee weapon', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await shootArcher(alice, 'Alice');
  await alice.keyboard.press('k');
  await button(alice, 'Strength +5').click();
  await skillButton(alice, 'Bash +1').click();
  const bash = row(alice, 'Skills', 'Bash');
  await expect(bash).toContainText('Bash 1 / 5');
  await expect(bash).toContainText('Needs a melee weapon');
  await expect(bash).not.toContainText('damage');
  await alice.keyboard.press('q');
  await expect(bash).toContainText('34\u201343 damage, next 40\u201350');
  await expect(bash).toContainText('25 stamina, 3.94 s cooldown');
  await expect(bash).not.toContainText('Needs');
});

// Notes in the page, each frame from now on, the health of each of these heroes whenever one of them changes. Returns a
// function that reads the notes
async function noteHealths(page, names) {
  await page.evaluate((names) => {
    window.notedHealths = [];
    const look = () => {
      const states = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState);
      const now = names.map(name => states.find(({ objectType, name: its }) => objectType === 'hero' && its === name)?.h);
      if (String(now) !== String(window.notedHealths.at(-1))) window.notedHealths.push(now);
      requestAnimationFrame(look);
    };
    look();
  }, names);
  return () => page.evaluate(() => window.notedHealths);
}

// Longer than 15 s, as level 2 takes a kill, and then both players walk to the next enemy. What has to happen in time, while
// an enemy strikes, happens in the pages, and the test itself does something only while nobody is in danger
test('AC1.1 of Challenge: Bob uses it, is healed by 20 and takes the archer from Alice, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  // Alice waits in the camp, where no enemy comes to see her
  await walkToPlace(alice, 'Alice', { x: 150, y: 280 });
  // Bob kills the skeleton alone. That takes 6 or 7 blows, in which it strikes him at least once, so that all of the heal counts
  await fightUntil(bob, 'Bob', async () => (await heroOf(bob, 'Bob')).lvl >= 2, { id: SKELETON, way: [{ x: 360, y: 200 }, OUTSIDE] });
  await learn(bob, 'Bob', 'Challenge', 'challenge');
  // In the camp, where the archer does not see him
  await runAlong(bob, 'Bob', [{ x: 480, y: 200 }, { x: 330, y: 200 }, { x: 330, y: 270 }]);
  expect((await heroOf(bob, 'Bob')).h).toBeLessThanOrEqual(80);
  expect((await heroOf(alice, 'Alice')).h).toBe(100);

  // The archer shoots at Alice. It stays with a hero that lives and that it sees, so only the taunt can turn it to Bob
  const healths = await Promise.all([alice, bob].map(page => noteHealths(page, ['Bob', 'Alice'])));
  await runToHelp(bob, 'Bob', 'Alice', [{ x: 240, y: 280 }, { x: 240, y: 390 }], '1',
    () => runAlong(alice, 'Alice', [{ x: 240, y: 280 }, { x: 240, y: 400 }, { x: 150, y: 420 }]));
  for (const healthsOf of healths) {
    // His health before the heal, with it, and after the next shot, each with that of Alice. A shot at Alice can hit him on
    // his way to her, so the heal does not have to come first
    const fromHeal = async () => {
      const noted = (await healthsOf()).filter(([h], i, all) => h !== all[i - 1]?.[0]);
      const healed = noted.findIndex(([h], i) => h > noted[i - 1]?.[0]);
      return healed < 0 ? [] : noted.slice(healed - 1, healed + 2);
    };
    await expect.poll(async () => (await fromHeal()).length, { timeout: 15_000 }).toBe(3);
    const [[before], [healed, aliceThen], [shot, aliceNow]] = await fromHeal();
    expect([healed - before, shot - healed]).toEqual([20, -ARCHER_DAMAGE]);
    // Until then Alice lives, and a taunt does not stop the shot that the archer has begun, but it begins no other at her
    expect(aliceThen).toBeLessThan(100);
    expect(aliceNow).toBeGreaterThan(0);
    expect(aliceNow).toBeGreaterThanOrEqual(aliceThen - ARCHER_DAMAGE);
  }
});

// Longer than 15 s, as level 2 takes a kill
test('AC2.1, AC2.2 of the slots: a player moves Bash to slot 3 and uses it there, and has it there after taking its point back and after playing again', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  const actions = noteSent(alice, 'Action');
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  // shown is what the bar draws, slot by slot, without the seconds of a cooldown
  const expectBar = async (bar, shown) => {
    await expect.poll(async () => (await heroOf(alice, 'Alice')).bar).toBe(bar);
    await expect.poll(async () => (await shownTexts(alice)).filter(text => !/^\d+ s$/.test(text)).join(' ')).toContain(shown);
  };
  const slot = (n) => skillButton(alice, `Bash in slot ${n}`);
  await shootArcher(alice, 'Alice');
  await alice.keyboard.press('q');
  await expect.poll(() => weaponOf(alice, 'Alice')).toBe('sword');
  await learn(alice, 'Alice', 'Bash', 'bash');
  await expectBar('bash,,,', '1 Bash 2 3 4');
  await inHeroWindow(alice, async () => {
    await expect(slot(1)).toHaveAttribute('aria-pressed', 'true');
    await slot(3).click();
    await expect(slot(3)).toHaveAttribute('aria-pressed', 'true');
    await expect(slot(1)).toHaveAttribute('aria-pressed', 'false');
  });
  await expectBar(',,bash,', '1 2 3 Bash 4');

  actions.length = 0;
  await alice.keyboard.press('1');
  await expectHeroGets('atk', alice, 'Alice', () => alice.keyboard.press('3'), alice);
  expect(actions).toMatchObject([{ type: 'skill', target: 'bash' }]);

  await inHeroWindow(alice, () => button(alice, 'Take back all points', 'Skills').click());
  await expectBar(',,,', '1 2 3 4');
  await learn(alice, 'Alice', 'Bash', 'bash');
  await expectBar(',,bash,', '1 2 3 Bash 4');

  await exitGame(alice);
  await alice.getByRole('button', { name: 'Play Browser test', exact: true }).click();
  await expectInGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await expectBar(',,bash,', '1 2 3 Bash 4');
});
