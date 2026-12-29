import {
  createGame, expect, expectInGame, expectPlayerMoves, expectPlayers, fillJoinForm, heroOf, joinGame, startTwoPlayerGame,
  submitJoinForm, test,
} from './game.js';
import { itemById, takeWeapons, walkTo, walkToPlace, weaponOf } from './quest.js';

// The fire in the camp of the Vale, and how far from it a hero comes to life at most
const CHECKPOINT = { id: 'checkpoint-8-8', x: 170, y: 170 };
const SPAWN_PX = 60;

const distanceToCheckpoint = ({ x, y }) => Math.hypot(x - CHECKPOINT.x, y - CHECKPOINT.y);

test('AC1.1: a player that left joins again with its name in another case, and has its items, its weapon and its checkpoint', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob, room } = await startTwoPlayerGame(newPlayerPage);
  const items = await takeWeapons(alice, 'Alice');
  await walkTo(alice, 'Alice', 'y', CHECKPOINT.y + 20);
  await walkTo(alice, 'Alice', 'x', CHECKPOINT.x + 20);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).cp).toBe(CHECKPOINT.id);
  // She leaves from another place than the one where she comes back
  await walkTo(alice, 'Alice', 'x', 320);
  const { id, h, x, y } = await heroOf(alice, 'Alice');
  for (const item of items) await expect.poll(async () => (await itemById(bob, item))?.own).toBe(id);

  await alice.getByRole('button', { name: 'Exit Game' }).click();
  await expectPlayers(bob, ['Bob']);
  for (const item of items) await expect.poll(() => itemById(bob, item)).toBeUndefined();
  // He plays on, and finds nothing where she left
  await walkToPlace(bob, 'Bob', { x, y });
  await bob.keyboard.press('e');
  await expectPlayerMoves(bob, 'Bob');
  expect(await weaponOf(bob, 'Bob')).toBe('sword');
  for (const item of items) expect(await itemById(bob, item)).toBeUndefined();

  await fillJoinForm(alice, 'aLICE', room);
  await submitJoinForm(alice);
  await expectInGame(alice, 'aLICE');
  for (const page of [alice, bob]) {
    await expectPlayers(page, ['Bob', 'aLICE']);
    const hero = await heroOf(page, 'aLICE');
    expect(hero).toMatchObject({ wpn: 'bow', cp: CHECKPOINT.id, dead: false, h });
    expect(hero.id).not.toBe(id);
    expect(distanceToCheckpoint(hero)).toBeLessThan(SPAWN_PX);
    for (const item of items) await expect.poll(async () => (await itemById(page, item))?.own).toBe(hero.id);
  }
});

test('AC1.2: a name that is playing cannot join again, the lobby says so, and its hero plays on. Once its page is gone it can', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  const { id } = await heroOf(alice, 'Alice');

  const other = await newPlayerPage();
  await fillJoinForm(other, 'ALICE', room);
  const answer = other.waitForResponse('**/api/joinGame');
  await submitJoinForm(other);
  expect((await answer).status()).toBe(409);
  await expect(other.getByText('Alice is playing in this game')).toBeVisible();
  await expect(other).toHaveURL('/');

  await expectPlayers(alice, ['Alice']);
  await expectPlayerMoves(alice, 'Alice');
  expect((await heroOf(alice, 'Alice')).id).toBe(id);

  // Closing the page sends no exit
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(bob, ['Alice', 'Bob']);
  await alice.close();
  await expect(async () => {
    await submitJoinForm(other);
    await expectInGame(other, 'ALICE');
  }).toPass({ timeout: 15_000 });
  await expectPlayers(bob, ['ALICE', 'Bob']);
});
