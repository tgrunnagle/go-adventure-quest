import {
  closeRoomSettings, createGame, exitGame, expect, expectHeroGets, expectInGame, expectShown, heldObjects, heroOf, joinGame, openRoomSettings, shownTexts, startTwoPlayerGame, test,
} from './game.js';
import {
  aimAtEnemy, ARCHER, AT_WALL, BOW, button, enemyOf, GATE, goOutside, headFor, killArcher, letGo, noteEnemies, noteSent, row, runAlong, shootArcher, SKELETON, skillButton, strike, takeBowToGate,
  STRIKE_FROM_PX, strikeInReach, walkTo, walkToPlace, weaponOf,
} from './quest.js';

const skillsOf = async (page, name) => (await heroOf(page, name)).skills;

// Does this in the window of the hero, which it opens and closes
async function inHeroWindow(page, act) {
  await page.keyboard.press('k');
  await act();
  await page.keyboard.press('k');
}

const learn = (page, name, skill, id) => inHeroWindow(page, async () => {
  await skillButton(page, `${skill} +1`).click();
  await expect.poll(() => skillsOf(page, name)).toContain(`${id}:1`);
});

// Notes in the page, each frame from now on, each health of an enemy or a hero, by its ID, the radius of each bolt of a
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

// The hero strikes the skeleton outside the camp, which comes to it, until it is dead. That gives level 2
async function killSkeleton(page, name) {
  await goOutside(page, name, AT_WALL);
  await expect.poll(async () => {
    const skeleton = await enemyOf(page, SKELETON);
    if (skeleton && !skeleton.dead) await strikeInReach(page, name, SKELETON);
    return (await heroOf(page, name)).lvl;
  }, { intervals: [50], timeout: 40_000 }).toBe(2);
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
  for (const i of [0, 1]) {
    await expect.poll(async () => (await hits[i]()).healths.slice(0, 2)).toEqual([150, 112]);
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
  expect((await hits()).healths.slice(0, 2)).toEqual([75, 45]);
  // Each use is one large bolt, also one that has just begun
  await expect.poll(async () => {
    const { bolts, uses } = await hits();
    return [uses.length > 0, Object.keys(bolts).length - uses.length];
  }).toEqual([true, 0]);
  expect(Object.values((await hits()).bolts).every(rad => rad === 8)).toBe(true);
});

// The hero fights whichever enemy of the Arena is nearest until isDone. One that dies comes back by itself
async function fightAll(page, name, isDone) {
  await expect.poll(async () => {
    if (await isDone()) return true;
    const hero = await heroOf(page, name);
    const distance = ({ x, y }) => Math.hypot(x - hero.x, y - hero.y);
    const [enemy] = (await heldObjects(page, 'enemy')).filter(({ dead }) => !dead).sort((a, b) => distance(a) - distance(b));
    if (!enemy || hero.dead) return false;
    if (distance(enemy) < STRIKE_FROM_PX + enemy.rad) {
      await letGo(page);
      await strike(page, enemy.id);
    } else {
      await headFor(page, hero, enemy);
    }
    return false;
  }, { intervals: [40], timeout: 120_000 }).toBe(true);
  await letGo(page);
}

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
  await Promise.all([fightAll(alice, 'Alice', isDone), fightAll(bob, 'Bob', isDone)]);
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
  await expect(bash).toContainText('39 damage, next 45');
  await expect(bash).toContainText('25 stamina, 3.94 s cooldown');
  await expect(bash).not.toContainText('Needs');
});

// Longer than 15 s, as level 2 takes a kill, and then both players walk to the next enemy
test('AC1.1 of Challenge: Bob uses it, is healed by 20 and takes the skeleton from Alice, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(120_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  // In front of the gate the archer sees Bob, and no other enemy does. Alice kills it once it has hit him twice, so
  // that all of the heal counts, and he is back
  await takeBowToGate(alice, 'Alice');
  await walkToPlace(bob, 'Bob', GATE);
  await walkTo(bob, 'Bob', 'y', 400);
  await expect.poll(async () => (await heroOf(bob, 'Bob')).h, { intervals: [50], timeout: 15_000 }).toBeLessThanOrEqual(80);
  await walkTo(bob, 'Bob', 'y', 280);
  await killArcher(alice);
  await learn(bob, 'Bob', 'Challenge', 'challenge');

  // Behind the wall, where the skeleton does not see him, until it has hit Alice
  await walkToPlace(bob, 'Bob', { x: 380, y: 280 });
  const { id: bobId, h: hurt } = await heroOf(bob, 'Bob');
  expect(hurt).toBeLessThanOrEqual(80);
  const { h: unhurt } = await heroOf(alice, 'Alice');
  const healths = await Promise.all([alice, bob].map(page => noteHits(page, bobId)));
  await goOutside(alice, 'Alice', AT_WALL);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).h, { intervals: [50], timeout: 15_000 }).toBeLessThan(unhurt);
  await runAlong(bob, 'Bob', [{ x: 380, y: 200 }, { x: 460, y: 200 }]);
  expect((await enemyOf(bob, SKELETON)).eng).toBe(true);
  await bob.keyboard.press('1');
  for (const healthsOf of healths) {
    await expect.poll(async () => (await healthsOf()).healths.slice(0, 3), { timeout: 15_000 }).toEqual([hurt, hurt + 20, hurt]);
  }
  // It strikes at him again, and not at Alice, who stands as near
  const { h } = await heroOf(alice, 'Alice');
  await expect.poll(async () => (await heroOf(bob, 'Bob')).h, { timeout: 15_000 }).toBeLessThan(hurt);
  expect((await heroOf(alice, 'Alice')).h).toBe(h);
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
