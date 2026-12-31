import {
  closeRoomSettings, exitGame, expect, expectInGame, expectPlayerMoves, expectPlayers, inMenu, joinGame, MAP_TYPE, menuOf,
  openRoomSettings, roomSettings, test,
} from './game.js';

// Asks the server for something, as somebody without a page does
async function post(page, path, data) {
  const api = await page.evaluate(() => window.APP_CONFIG.BACKEND_API_URL);
  return page.request.post(`${api}${path}`, { data });
}

// The address of the game page made by hand from the answer to a join, as docs/architecture/frontend/protocol.md says
const watchAddress = (joined) => `/game?${new URLSearchParams({
  roomId: joined.roomId,
  playerId: joined.playerId,
  playerToken: joined.playerToken,
  roomCode: joined.roomCode,
  canvasSizeX: joined.canvasSizeX,
  canvasSizeY: joined.canvasSizeY,
  isSpectator: joined.isSpectator,
  trainingMode: joined.trainingMode,
  tickMultiplier: joined.tickMultiplier,
})}`;

test('AC3.1 of #68, AC3.5 of #87: who joins a training room by a request watches it at the address, and it is in no list of worlds', async ({ newPlayerPage }) => {
  const carol = await newPlayerPage();
  await carol.goto('/');
  const created = await (await post(carol, '/api/createGame', {
    playerName: 'Trainee', roomName: 'Training', mapType: MAP_TYPE, trainingMode: true,
  })).json();
  const room = { code: created.roomCode, password: created.roomPassword };
  const trainer = await joinGame(newPlayerPage, 'Trainer', room);

  const answer = await post(carol, '/api/joinGame', {
    playerName: 'Carol', roomCode: room.code, roomPassword: room.password, isSpectator: true,
  });
  expect(answer.status()).toBe(200);
  await carol.goto(watchAddress(await answer.json()));
  await expectInGame(carol, 'Carol');
  await expectPlayers(carol, ['Trainee', 'Trainer']);
  await expectPlayerMoves(trainer, 'Trainer', carol);
  // AC3.5 of #87: that it spectates and the speed are there without the menu, which has no controls
  await expect(menuOf(carol)).toBeHidden();
  await expect(carol.getByText('You are spectating')).toBeVisible();
  await expect(carol.getByText('Training Mode - 1x Speed')).toBeVisible();
  await expect(carol.getByRole('button', { name: 'Inventory (I)' })).toHaveCount(0);
  await inMenu(carol, async (menu) => {
    for (const name of ['Settings', 'Exit Game']) await expect(menu.getByRole('button', { name, exact: true })).toBeVisible();
    await expect(menu.getByText('Controls')).toHaveCount(0);
    await expect(menu.getByText('controller')).toHaveCount(0);
  });
  await carol.keyboard.press('i');
  await expect(carol.getByRole('dialog')).toHaveCount(0);
  for (const role of ['Spectate', 'Play']) {
    await expect(carol.getByRole('button', { name: role, exact: true })).toHaveCount(0);
  }

  // AC2.2 of #65: the settings are the switch of the sound alone. And there is no map
  await openRoomSettings(carol);
  const sound = roomSettings(carol).getByRole('switch', { name: 'Sound' });
  await expect(roomSettings(carol).locator('input')).toHaveCount(1);
  await expect(roomSettings(carol).getByText(/name/i)).toHaveCount(0);
  await sound.click();
  await expect(sound).not.toBeChecked();
  expect(await carol.evaluate(() => window.gameInstance.isMuted())).toBe(true);
  await closeRoomSettings(carol, 'Close');
  await carol.keyboard.press('m');
  await expect(carol.getByRole('dialog')).toHaveCount(0);
  await expect(carol.getByRole('button', { name: 'Map (M)' })).toHaveCount(0);

  await exitGame(carol);
  await expect(carol.getByRole('button', { name: 'Join Existing World' })).toBeVisible();
  await expect(carol.getByRole('region', { name: 'Your Worlds' })).toHaveCount(0);
});
