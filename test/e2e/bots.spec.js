import {
  addButton, botsSection, createGame, dashCooldownOf, difficultyChoice, expect, expectInGame, expectListed, expectPlayerMoves,
  joinAsSpectator, removeButton, startTwoPlayerGame, test,
} from './game.js';

// No game has bot players for now, so the answers about a room's bots are staged here. The rest, as who
// is the game master, comes from the real server.

// The page asks for the list of bots every 10 s
const LIST_INTERVAL_MS = 10_000;

const MARKS = { easy: '(E)', medium: '(M)', hard: '(H)' };

// The bots of a room as the server would keep them, for the pages that ask `serve`. `requests` has every
// add and removal that they sent
class StagedBots {
  bots = [];
  requests = [];
  lists = 0;
  // Answers instead of the list, or of an add, as { status, error }
  refuseList = null;
  refuseAdd = null;

  async serve(...pages) {
    for (const page of pages) await page.route(/\/api\/rooms\/[^/]+\/bots(\/[^/]+)?$/, route => this.answer(route));
  }

  answer(route) {
    const request = route.request();
    const method = request.method();
    const refuse = ({ status, error }) => this.fulfill(route, { success: false, error }, status);
    if (method === 'GET') {
      this.lists++;
      return this.refuseList ? refuse(this.refuseList) : this.fulfill(route, { success: true, bots: this.bots });
    }
    const token = request.headers()['x-player-token'];
    if (method === 'POST') {
      const { difficulty, playerName } = request.postDataJSON();
      this.requests.push({ method, token, difficulty, playerName });
      if (this.refuseAdd) return refuse(this.refuseAdd);
      const botId = `bot_${this.requests.length}`;
      this.bots = [...this.bots, { botId, playerName: `${playerName} ${MARKS[difficulty]}` }];
      return this.fulfill(route, { success: true, botId });
    }
    const botId = new URL(request.url()).pathname.split('/').pop();
    this.requests.push({ method, token, botId });
    this.bots = this.bots.filter(bot => bot.botId !== botId);
    return this.fulfill(route, { success: true });
  }

  fulfill(route, json, status = 200) {
    return route.fulfill({ status, json, headers: { 'Access-Control-Allow-Origin': '*' } });
  }
}

const tokenOf = (page) => new URL(page.url()).searchParams.get('playerToken');

test('the game master adds a bot of a picked difficulty, sees it in the list, and removes it', async ({ newPlayerPage }) => {
  // AC1.3 of #27, and AC1.1 and AC1.2 of #490
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  await staged.serve(alice);
  await createGame(alice, 'Alice');
  await expect(botsSection(alice)).toBeVisible();
  await expectListed(alice, []);
  await expect(difficultyChoice(alice)).toHaveValue('medium');
  await expect(difficultyChoice(alice).locator('option')).toHaveText(['Easy', 'Medium', 'Hard']);

  // selectOption gives no focus by itself, as a click or a key of a player does
  await difficultyChoice(alice).focus();
  await expect(difficultyChoice(alice)).toBeFocused();
  await difficultyChoice(alice).selectOption('Hard');
  await expect(difficultyChoice(alice)).not.toBeFocused();
  await addButton(alice).click();
  await expectListed(alice, ['Bot 1 (H)']);

  // The choice keeps its value after an add, and the next number counts the marked name
  await expect(difficultyChoice(alice)).toHaveValue('hard');
  await difficultyChoice(alice).selectOption('Easy');
  await addButton(alice).click();
  await expectListed(alice, ['Bot 1 (H)', 'Bot 2 (E)']);

  await removeButton(alice, 'Bot 1 (H)').click();
  await expectListed(alice, ['Bot 2 (E)']);
  const token = tokenOf(alice);
  expect(staged.requests).toEqual([
    { method: 'POST', token, difficulty: 'hard', playerName: 'Bot 1' },
    { method: 'POST', token, difficulty: 'easy', playerName: 'Bot 2' },
    { method: 'DELETE', token, botId: 'bot_1' },
  ]);
});

test('after a click on Add bot, Space dashes and adds no second bot', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  await staged.serve(alice);
  await createGame(alice, 'Alice');
  await addButton(alice).click();
  await expectListed(alice, ['Bot 1 (M)']);
  await expect(addButton(alice)).not.toBeFocused();
  expect(staged.requests).toHaveLength(1);

  const before = await dashCooldownOf(alice, 'Alice');
  await alice.keyboard.press('Space');
  await expect.poll(() => dashCooldownOf(alice, 'Alice')).toBeGreaterThan(before);

  // The dash came from the server after the key was released, so a second add would have been sent by now
  expect(staged.requests).toHaveLength(1);
  await expectListed(alice, ['Bot 1 (M)']);
});

test('the bots after a reload, for the other player and a spectator, and for the next game master', async ({ newPlayerPage }) => {
  // AC1.3 of #490 too: the others see the difficulty mark in the list, and no choice
  test.setTimeout(90_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  const room = {
    code: await alice.locator('p', { hasText: 'Room Code:' }).locator('strong').innerText(),
    password: await alice.locator('p', { hasText: 'Password:' }).locator('strong').innerText(),
  };
  const carol = await joinAsSpectator(newPlayerPage, 'Carol', room);
  // The pages have heard from the server that there are no bots, and ask again after a reload only
  const staged = new StagedBots();
  await staged.serve(alice, bob, carol);
  for (const [page, name] of [[alice, 'Alice'], [bob, 'Bob'], [carol, 'Carol']]) {
    await page.reload();
    await expectInGame(page, name);
  }

  // Others see no section while there is no bot
  await expect(addButton(alice)).toBeVisible();
  await expect.poll(() => staged.lists).toBeGreaterThanOrEqual(3);
  await expect(botsSection(bob)).toBeHidden();
  await expect(botsSection(carol)).toBeHidden();

  for (const names of [['Bot 1 (M)'], ['Bot 1 (M)', 'Bot 2 (M)']]) {
    await addButton(alice).click();
    await expectListed(alice, names);
  }

  // The others ask for the list every 10 s, and have no buttons
  for (const page of [bob, carol]) {
    await expectListed(page, ['Bot 1 (M)', 'Bot 2 (M)'], { timeout: LIST_INTERVAL_MS + 2_000 });
    await expect(difficultyChoice(page)).toHaveCount(0);
    await expect(botsSection(page).getByRole('button')).toHaveCount(0);
  }

  await alice.reload();
  await expectInGame(alice, 'Alice');
  await expectListed(alice, ['Bot 1 (M)', 'Bot 2 (M)']);
  await removeButton(alice, 'Bot 1 (M)').click();
  await expectListed(alice, ['Bot 2 (M)']);

  // Bob is the only candidate for the role
  await alice.getByRole('button', { name: 'Exit Game' }).click();
  await expect(bob.getByText('Game master: you')).toBeVisible();
  await expect(addButton(bob)).toBeVisible();
  await expect(difficultyChoice(bob)).toBeVisible();
  await expect(removeButton(bob, 'Bot 2 (M)')).toBeVisible();
  await expectListed(bob, ['Bot 2 (M)'], { timeout: LIST_INTERVAL_MS + 2_000 });
  await expect(botsSection(carol).getByRole('button')).toHaveCount(0);
});

test('without the list of bots there is no Bots section, and the game goes on', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  staged.refuseList = { status: 503, error: 'Bot Service unavailable' };
  await staged.serve(alice);
  await createGame(alice, 'Alice');

  await expect.poll(() => staged.lists).toBeGreaterThan(0);
  await expect(botsSection(alice)).toBeHidden();
  await expectPlayerMoves(alice, 'Alice');

  // It comes back with the list
  staged.refuseList = null;
  await expect(botsSection(alice)).toBeVisible({ timeout: LIST_INTERVAL_MS + 2_000 });
});

test('the page of a game without bot players asks for its bots once', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  staged.refuseList = { status: 409, error: 'This game has no bot players' };
  await staged.serve(alice);
  await createGame(alice, 'Alice');
  await expect.poll(() => staged.lists).toBeGreaterThan(0);

  // Long enough for a request that should not come
  await alice.waitForTimeout(LIST_INTERVAL_MS + 1_000);
  expect(staged.lists).toBe(1);
  await expect(botsSection(alice)).toHaveCount(0);
});

test('a refused add shows the server\'s error, and the game goes on', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  await staged.serve(alice);
  await createGame(alice, 'Alice');
  await addButton(alice).click();
  await expectListed(alice, ['Bot 1 (M)']);

  staged.refuseAdd = { status: 409, error: 'This game has the most bots it can have' };
  await addButton(alice).click();
  await expect(botsSection(alice).getByRole('alert')).toHaveText('This game has the most bots it can have');
  await expectListed(alice, ['Bot 1 (M)']);
  await expect(addButton(alice)).toBeEnabled();
  await expectPlayerMoves(alice, 'Alice');
});
