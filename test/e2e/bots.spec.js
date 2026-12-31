import {
  addButton, botsSection, createGame, difficultyChoice, expect, expectInGame, expectListed, expectPlayerMoves, expectRolls,
  fillJoinForm, heroOf, openMenu, removeButton, submitJoinForm, test,
} from './game.js';

// No game has bot players for now, so the answers about a room's bots are staged here. The rest, as who
// is the game master, comes from the real server.

const MARKS = { easy: '(E)', medium: '(M)', hard: '(H)' };

// The bots of a room as the server would keep them, for the pages that ask `serve`. `requests` has every
// add and removal that they sent
class StagedBots {
  bots = [];
  requests = [];
  // Answers instead of an add, as { status, error }
  refuseAdd = null;

  async serve(...pages) {
    for (const page of pages) await page.route(/\/api\/rooms\/[^/]+\/bots(\/[^/]+)?$/, route => this.answer(route));
  }

  answer(route) {
    const request = route.request();
    const method = request.method();
    if (method === 'GET') return this.fulfill(route, { success: true, bots: this.bots });
    const token = request.headers()['x-player-token'];
    if (method === 'POST') {
      const { difficulty, playerName } = request.postDataJSON();
      this.requests.push({ method, token, difficulty, playerName });
      if (this.refuseAdd) {
        const { status, error } = this.refuseAdd;
        return this.fulfill(route, { success: false, error }, status);
      }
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
  const room = await createGame(alice, 'Alice');
  await openMenu(alice);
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

  // Bob, who is not the game master, sees the bot, and has no button and no choice (AC3.2 of #94)
  const bob = await newPlayerPage();
  await staged.serve(bob);
  await fillJoinForm(bob, 'Bob', room);
  await submitJoinForm(bob);
  await expectInGame(bob, 'Bob');
  await openMenu(bob);
  await expectListed(bob, ['Bot 1 (H)']);
  await expect(difficultyChoice(bob)).toHaveCount(0);
  await expect(botsSection(bob).getByRole('button')).toHaveCount(0);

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

test('after a click on Add bot, Space rolls and adds no second bot', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  await staged.serve(alice);
  await createGame(alice, 'Alice');
  await openMenu(alice);
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await addButton(alice).click();
  await expectListed(alice, ['Bot 1 (M)']);
  await expect(addButton(alice)).not.toBeFocused();
  expect(staged.requests).toHaveLength(1);

  await expectRolls(alice, 'Alice', () => alice.keyboard.press('Space'));

  // The roll came from the server after the key was released, so a second add would have been sent by now
  expect(staged.requests).toHaveLength(1);
  await expectListed(alice, ['Bot 1 (M)']);
});

test('a refused add shows the server\'s error, and the game goes on', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  const staged = new StagedBots();
  await staged.serve(alice);
  await createGame(alice, 'Alice');
  await openMenu(alice);
  await addButton(alice).click();
  await expectListed(alice, ['Bot 1 (M)']);

  staged.refuseAdd = { status: 409, error: 'This game has the most bots it can have' };
  await addButton(alice).click();
  await expect(botsSection(alice).getByRole('alert')).toHaveText('This game has the most bots it can have');
  await expectListed(alice, ['Bot 1 (M)']);
  await expect(addButton(alice)).toBeEnabled();
  await expectPlayerMoves(alice, 'Alice');
});
