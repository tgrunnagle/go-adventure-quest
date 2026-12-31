import {
  expect, expectInGame, expectPlayers, expectZone, fillCreateForm, joinGame, openCreateForm, test,
} from './game.js';

const roomOf = async (page) => ({
  code: await page.locator('p', { hasText: 'World Code:' }).locator('strong').innerText(),
  password: await page.locator('p', { hasText: 'Password:' }).locator('strong').innerText(),
});

test('AC1.9 of #64: the lobby shows no map, and a new world starts in the Vale for who creates it and who joins', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const asked = [];
  alice.on('request', request => asked.push(new URL(request.url()).pathname));
  await openCreateForm(alice);
  const form = alice.locator('form');
  await expect(form.getByRole('textbox')).toHaveCount(2);
  await expect(form.getByRole('combobox')).toHaveCount(0);
  await expect(form.getByRole('checkbox')).toHaveCount(0);
  await expect(form.getByRole('button')).toHaveText(['Start Game']);
  await expect(alice.getByRole('img')).toHaveCount(0);
  await expect(alice.locator('body')).not.toContainText(/\b(map|vale|moor|arena|ruins)\b/i);

  await fillCreateForm(alice, 'Alice');
  const request = alice.waitForRequest(request => request.method() === 'POST' && request.url().endsWith('/api/createGame'));
  await alice.getByRole('button', { name: 'Start Game' }).click();
  expect((await request).postDataJSON()).toEqual({ playerName: 'Alice', roomName: 'Browser test' });
  await expectInGame(alice, 'Alice');
  expect(asked.filter(path => path.startsWith('/api/'))).toEqual(expect.not.arrayContaining(['/api/maps']));

  const bob = await joinGame(newPlayerPage, 'Bob', await roomOf(alice));
  for (const page of [alice, bob]) {
    await expectZone(page, 'The Vale');
    await expectPlayers(page, ['Alice', 'Bob']);
  }
});
