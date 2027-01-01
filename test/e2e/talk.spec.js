import { createGame, expect, expectShown, heldObjects, heroOf, joinGame, menuOf, test } from './game.js';
import { walkToPlace } from './quest.js';

const talkWindow = (page) => page.getByRole('dialog', { name: 'Maren' });
const npcOf = async (page, name) => (await heldObjects(page, 'npc')).find(npc => npc.name === name);

// AC2.1
test('a player talks to Maren with the keyboard until it walks away, and another player sees her and no window', async ({ newPlayerPage }) => {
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
  const second = await line.textContent();
  // Bob's page has the state of her hero, and shows nothing of it
  await expect.poll(async () => (await heroOf(bob, 'Alice'))?.talk).toContain('npc-maren');
  await expect(talkWindow(bob)).toHaveCount(0);
  expect(await bob.evaluate(() => window.gameInstance.talk)).toBeNull();

  await walkToPlace(alice, 'Alice', { x: x + 120, y });
  await expect(talkWindow(alice)).toHaveCount(0);
  await expect(menuOf(alice)).toBeHidden();

  // The same with the mouse
  await walkToPlace(alice, 'Alice', { x: x + 45, y });
  await alice.keyboard.press('e');
  await expect(line).toHaveText(first);
  await talkWindow(alice).getByRole('listitem').nth(1).getByRole('button').click();
  await expect(line).toHaveText(second);
  await talkWindow(alice).getByRole('button', { name: 'Leave (Esc)' }).click();
  await expect(talkWindow(alice)).toHaveCount(0);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).talk).toBe('');
});
