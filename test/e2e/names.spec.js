import {
  continueButton, createGame, exitGame, expect, expectInGame, expectPlayerMoves, expectPlayers, fillJoinForm, heroOf, joinGame, submitJoinForm, test,
} from './game.js';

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

test('AC2.3 of #89: a Continue that the server refuses, as the name is playing, says why, and works once it can', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expectPlayers(alice, ['Alice']);
  // The same browser, and so the same list
  const second = await alice.context().newPage();
  await second.goto('/');
  for (let i = 0; i < 2; i++) {
    const answer = second.waitForResponse(response => response.url().endsWith('/api/joinGame') && response.request().method() === 'POST');
    await continueButton(second).click();
    expect((await answer).status()).toBe(409);
    await expect(second.getByText('Alice is playing in this game')).toBeVisible();
    await expect(second).toHaveURL('/');
    await expect(continueButton(second)).toBeEnabled();
  }
  // At the button, and not at the world in the list, which stays there
  const list = second.getByRole('region', { name: 'Your Worlds' });
  await expect(list.getByRole('listitem')).toHaveCount(1);
  await expect(list).not.toContainText('is playing');

  await exitGame(alice);
  await continueButton(second).click();
  await expectInGame(second, 'Alice');
});
