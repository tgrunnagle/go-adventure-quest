import { createGame, expect, expectShown, heldObjects, heroOf, joinGame, menuOf, test } from './game.js';
import { killSkeleton, runAlong, walkToPlace } from './quest.js';

const talkWindow = (page, name = 'Maren') => page.getByRole('dialog', { name });
const npcOf = async (page, name) => (await heldObjects(page, 'npc')).find(npc => npc.name === name);

// AC2.1
test('a player talks to Maren with the keyboard and the mouse, and another player sees her and no window', async ({ newPlayerPage }) => {
  // It walks three ways
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await expect.poll(() => npcOf(bob, 'Maren')).toBeDefined();
  const { x, y } = await npcOf(alice, 'Maren');

  await walkToPlace(alice, 'Alice', { x: x + 45, y });
  await expectShown([alice], 'Maren', 'E to talk');
  await alice.keyboard.press('e');
  await expect(talkWindow(alice)).toBeVisible();
  const line = talkWindow(alice).getByRole('paragraph');
  const first = await line.textContent();
  await expect(talkWindow(alice).getByRole('listitem').nth(1)).toHaveText(/^2 /);

  await alice.keyboard.press('2');
  await expect(line).not.toHaveText(first);
  await expect(line).not.toBeEmpty();
  // Bob's page has the state of her hero, and shows nothing of it
  await expect.poll(async () => (await heroOf(bob, 'Alice'))?.talk).toContain('npc-maren');
  await expect(talkWindow(bob)).toHaveCount(0);
  expect(await bob.evaluate(() => window.gameInstance.talk)).toBeNull();

  await walkToPlace(alice, 'Alice', { x: x + 120, y });
  await expect(talkWindow(alice)).toHaveCount(0);
  await expect(menuOf(alice)).toBeHidden();

  // The same with the mouse. Maren remembers her
  await walkToPlace(alice, 'Alice', { x: x + 45, y });
  await alice.keyboard.press('e');
  await expect(line).toHaveText(/^You again/);
  await talkWindow(alice).getByRole('listitem').nth(1).getByRole('button').click();
  await expect(line).toHaveText(/^Ask, then/);
  await talkWindow(alice).getByRole('button', { name: 'Leave (Esc)' }).click();
  await expect(talkWindow(alice)).toHaveCount(0);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).talk).toBe('');
});

// AC2.1 of the facts and rewards
test('a player finds the cart on the Moor, and gets a longsword from the Peddler for it, once', async ({ newPlayerPage }) => {
  // It walks for about 7 s
  test.setTimeout(60_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice', 'moor');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const say = (name, text) => talkWindow(alice, name).getByRole('button', { name: text }).click();
  const inventory = alice.getByRole('dialog', { name: 'Inventory' });

  // Out of sight of every enemy, around the wall below the start and into the dead end
  await runAlong(alice, 'Alice', [{ x: 2200, y: 1000 }, { x: 2155, y: 1010 }, { x: 2145, y: 1120 }, { x: 2140, y: 1380 }]);
  await walkToPlace(alice, 'Alice', { x: 2215, y: 1380 });
  await expectShown([alice], 'A Broken Cart', 'E to talk');
  await alice.keyboard.press('e');
  await say('A Broken Cart', 'Look under the cloth.');
  await expect(talkWindow(alice, 'A Broken Cart')).toContainText('Pots, all of them cracked');
  await say('A Broken Cart', 'Leave it.');
  await expect(talkWindow(alice, 'A Broken Cart')).toHaveCount(0);

  const peddler = 'The Peddler with No Cart';
  await runAlong(alice, 'Alice', [{ x: 2140, y: 1380 }, { x: 2145, y: 1200 }]);
  await walkToPlace(alice, 'Alice', { x: 2200, y: 1170 });
  await alice.keyboard.press('e');
  await say(peddler, 'What happened to your cart?');
  await expect(talkWindow(alice, peddler)).toContainText('You got: 20 experience');
  await say(peddler, 'I have found your cart.');
  await expect(talkWindow(alice, peddler)).toContainText('You got: 150 experience, Longsword');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).xp).toBe(170);
  await say(peddler, 'Thank you.');
  await expect(talkWindow(alice, peddler)).toHaveCount(0);

  await alice.keyboard.press('e');
  await expect(talkWindow(alice, peddler)).toContainText('No more swords');
  await expect(talkWindow(alice, peddler)).not.toContainText('You got');
  await say(peddler, 'Goodbye.');
  await alice.keyboard.press('i');
  // The sword that every hero has, and one longsword
  await expect(inventory.getByRole('listitem')).toHaveCount(2);
  await expect(inventory.getByRole('listitem').filter({ hasText: 'Longsword' })).toHaveCount(1);
  expect((await heroOf(alice, 'Alice')).xp).toBe(170);
});

// AC1.1 of Lastlight and its stories
test('a player finds the first hiding place of Pell in the Vale, gets experience for it, and Pell knows', async ({ newPlayerPage }) => {
  // She fights the skeleton outside the camp, which would follow her, and then runs there and back for about 15 s
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const say = (name, text) => talkWindow(alice, name).getByRole('button', { name: text }).click();

  await walkToPlace(alice, 'Alice', { x: 130, y: 90 });
  await alice.keyboard.press('e');
  await say('Pell', 'Do you want to play a game?');
  await say('Pell', 'Where is the one in the Vale?');
  await expect(talkWindow(alice, 'Pell')).toContainText('along the top of the Vale');
  await say('Pell', "I'll find him.");
  await expect(talkWindow(alice, 'Pell')).toHaveCount(0);

  await walkToPlace(alice, 'Alice', { x: 250, y: 200 });
  await killSkeleton(alice, 'Alice');
  const { xp } = await heroOf(alice, 'Alice');

  // Along the northern edge into the dead end
  await runAlong(alice, 'Alice', [{ x: 480, y: 220 }, { x: 500, y: 50 }, { x: 960, y: 50 }]);
  await walkToPlace(alice, 'Alice', { x: 1010, y: 50 });
  await expectShown([alice], 'A Wooden Horse', 'E to talk');
  await alice.keyboard.press('e');
  await say('A Wooden Horse', 'Found you.');
  await expect(talkWindow(alice, 'A Wooden Horse')).toContainText('You got: 20 experience');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).xp).toBe(xp + 20);
  await say('A Wooden Horse', 'Put it back.');
  await expect(talkWindow(alice, 'A Wooden Horse')).toHaveCount(0);

  await runAlong(alice, 'Alice', [{ x: 960, y: 50 }, { x: 500, y: 50 }, { x: 480, y: 200 }, { x: 250, y: 200 }]);
  await walkToPlace(alice, 'Alice', { x: 130, y: 90 });
  await alice.keyboard.press('e');
  await expect(talkWindow(alice, 'Pell')).toContainText('You found my horse!');
  await expect(talkWindow(alice, 'Pell')).not.toContainText('You got');
  await say('Pell', 'Tell me about the others.');
  await expect(talkWindow(alice, 'Pell').getByRole('button', { name: 'Where is the one on the Moor?' })).toBeVisible();
  await expect(talkWindow(alice, 'Pell').getByRole('button', { name: 'Where is the one in the Vale?' })).toHaveCount(0);
  expect((await heroOf(alice, 'Alice')).xp).toBe(xp + 20);
});
