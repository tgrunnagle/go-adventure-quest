import { test as base, expect } from '@playwright/test';

// The map where every world of the lobby starts: the players start in a walled camp, out of sight of every enemy
export const MAP_TYPE = 'vale';

export const test = base.extend({
  // Opens a page for another player, in a browser context of its own. Playwright
  // does not close such contexts, and an open one would keep its game running
  // during the next test.
  newPlayerPage: async ({ browser }, use) => {
    const contexts = [];
    await use(async () => {
      const context = await browser.newContext();
      contexts.push(context);
      return context.newPage();
    });
    await Promise.all(contexts.map(context => context.close()));
  },
});

export const clickCreateNewWorld = (page) => page.getByRole('button', { name: 'Create New World' }).click();

export async function openCreateForm(page) {
  await page.goto('/');
  await clickCreateNewWorld(page);
}

// Fills in the opened create form
export async function fillCreateForm(page, playerName) {
  await page.getByLabel('World Name').fill('Browser test');
  await page.getByLabel('Your Name').fill(playerName);
}

// Adds choices to the games that the page creates from now on, which the lobby does not have
const addToCreate = (page, choices) => page.route('**/api/createGame', (route) => {
  const request = route.request();
  if (request.method() !== 'POST') return route.continue();
  return route.continue({ postData: { ...request.postDataJSON(), ...choices } });
});

// Submits the opened create form. With a mapType the world is on that map alone, such as one that players never
// see, and else it starts in the Vale. The enemies of the game follow their script unless they are trained: then
// a model plays them, as for every player, and nothing may depend on what they do. The Bot Service has
// places for 10 such games
export async function startGame(page, playerName, mapType, { trainedEnemies = false } = {}) {
  await addToCreate(page, { ...(mapType && { mapType }), ...(!trainedEnemies && { scriptedEnemies: true }) });
  await fillCreateForm(page, playerName);
  await page.getByRole('button', { name: 'Start Game' }).click();
  await expectInGame(page, playerName);
}

// The game page shows the name of the zone that the player is in
export const expectZone = (page, name) => expect(page.getByText(`Zone: ${name}`)).toBeVisible();

// Creates a game in the lobby and returns the room code and password it displays
export async function createGame(page, playerName, mapType, options) {
  await openCreateForm(page);
  await startGame(page, playerName, mapType, options);
  return {
    code: await page.locator('p', { hasText: 'World Code:' }).locator('strong').innerText(),
    password: await page.locator('p', { hasText: 'Password:' }).locator('strong').innerText(),
  };
}

export async function fillJoinForm(page, playerName, { code, password }) {
  await page.goto('/');
  await page.getByRole('button', { name: 'Join Existing World' }).click();
  await page.getByLabel('World Code').fill(code);
  await page.getByLabel('World Password').fill(password);
  await page.getByLabel('Your Name').fill(playerName);
}

export const submitJoinForm = (page) => page.getByRole('button', { name: 'Join World', exact: true }).click();

// The game page shows the player's name once the server has accepted its connection
export async function expectInGame(page, playerName) {
  await expect(page).toHaveURL(/\/game\?/);
  await expect(page.getByText(`Player Name: ${playerName}`)).toBeVisible();
}

// Opens a page for another player of the room
export async function joinGame(newPlayerPage, name, room) {
  const page = await newPlayerPage();
  await fillJoinForm(page, name, room);
  await submitJoinForm(page);
  await expectInGame(page, name);
  return page;
}

// Alice creates a game and Bob joins it
export async function startTwoPlayerGame(newPlayerPage) {
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  await expectPlayers(alice, ['Alice', 'Bob']);
  await expectPlayers(bob, ['Alice', 'Bob']);
  return { alice, bob, room };
}

// The window of the room's settings on the game page. Also a hidden one: Escape hides the window
// before the page removes it, and getByRole finds it until then
export const roomSettings = (page) => page.getByRole('dialog', { name: 'World settings', includeHidden: true });

export async function openRoomSettings(page) {
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  await expect(roomSettings(page)).toBeVisible();
}

// Presses a button of the window that closes it: OK, which saves the name, Cancel, which drops it, or
// Close, the one button for a player that is not the game master
export async function closeRoomSettings(page, button) {
  await roomSettings(page).getByRole('button', { name: button, exact: true }).click();
  await expect(roomSettings(page)).toHaveCount(0);
}

// The room's settings as the game client in this page holds them
export const heldSettings = (page) => page.evaluate(() => window.gameInstance.gameStateManager.settings);

// The states of the objects that the game client in this page holds, as the server last sent them
export const heldObjects = (page, objectType) => page.evaluate((objectType) =>
  Object.values(window.gameInstance.gameStateManager.gameObjects)
    .map(object => object.serverState).filter(state => state.objectType === objectType), objectType);

export const heroOf = async (page, name) => (await heldObjects(page, 'hero')).find(hero => hero.name === name);

export const expectPlayers = (page, names) =>
  expect.poll(async () => (await heldObjects(page, 'hero')).map(({ name }) => name).sort()).toEqual(names);

// From here to the east a hero in the camp of the Vale may be seen through its gate
const CAMP_EAST_X = 330;

// The player in page moves more than distance px as it holds a key, seen in the page watcher. In the Vale it
// stays in the camp
export async function expectPlayerMoves(page, name, watcher = page, distance = 40) {
  await expect.poll(() => heroOf(watcher, name)).toBeDefined();
  const { x: startX } = await heroOf(watcher, name);
  const [key, direction] = startX + 2 * distance < CAMP_EAST_X ? ['d', 1] : ['a', -1];

  await page.keyboard.down(key);
  await expect.poll(async () => ((await heroOf(watcher, name)).x - startX) * direction, { intervals: [30] })
    .toBeGreaterThan(distance);
  await page.keyboard.up(key);
}

// The state key of the hero of the player in page gets a value when it does act, such as a key press, seen in
// the page watcher
async function expectHeroGets(key, page, name, act, watcher) {
  // Looks at each frame, since a check from here can miss a short attack or roll
  const seen = watcher.waitForFunction(([name, key]) => Object.values(window.gameInstance.gameStateManager.gameObjects)
    .some(({ serverState }) => serverState.objectType === 'hero' && serverState.name === name && serverState[key]), [name, key]);
  await Promise.all([seen, act()]);
}

export const expectStrikes = (page, name, act, watcher = page) => expectHeroGets('sw', page, name, act, watcher);
export const expectRolls = (page, name, act, watcher = page) => expectHeroGets('act', page, name, act, watcher);

// The texts the game draws in one frame
export const shownTexts = (page) => page.evaluate(() => new Promise((resolve) => {
  const { ctx } = window.gameInstance;
  const texts = [];
  // The game has requested its callback for this frame and the next one before these run
  requestAnimationFrame(() => {
    ctx.fillText = function (text, ...args) {
      texts.push(text);
      CanvasRenderingContext2D.prototype.fillText.call(this, text, ...args);
    };
    requestAnimationFrame(() => {
      delete ctx.fillText;
      resolve(texts);
    });
  });
}));

// Both pages show the texts. They are checked at once, since the kill feed
// shows a kill for 4 s only
export const expectShown = (pages, ...texts) => Promise.all(pages.map(page =>
  expect.poll(() => shownTexts(page), { intervals: [100] }).toEqual(expect.arrayContaining(texts))));

// Opens a page for a spectator of the room
export async function joinAsSpectator(newPlayerPage, name, room) {
  const page = await newPlayerPage();
  await fillJoinForm(page, name, room);
  await page.getByLabel('Join as spectator').check();
  await submitJoinForm(page);
  await expect(page.getByText('You are spectating')).toBeVisible();
  return page;
}

// The "Bots" section of the game page, which only a game with bot players shows
export const botsSection = (page) => page.getByRole('region', { name: 'Bots' });
export const addButton = (page) => page.getByRole('button', { name: 'Add bot' });
export const difficultyChoice = (page) => page.getByRole('combobox', { name: 'Difficulty' });
export const removeButton = (page, name) => page.getByRole('button', { name: `Remove ${name}` });

// The names the "Bots" section lists
export const listedBots = (page) => botsSection(page).getByRole('listitem').locator('strong');

export async function expectListed(page, names, options) {
  await expect(listedBots(page)).toHaveText(names, options);
}

export { expect };
