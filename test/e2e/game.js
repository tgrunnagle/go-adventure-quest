import { test as base, expect } from '@playwright/test';

// The map of the archery: flat ground with nothing on it, and a spawn point at each end
export const MAP_TYPE = 'default';

// The server's arrow at full charge, in game pixels and seconds
const ARROW_SPEED = 800;
const ARROW_GRAVITY = 400;
const FULL_CHARGE_MS = 800;

// How long to draw for a shot at full charge, well before it breaks
export const DRAW_MS = FULL_CHARGE_MS + 200;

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

export const clickCreateNewGame = (page) => page.getByRole('button', { name: 'Create New Game' }).click();

export async function openCreateForm(page) {
  await page.goto('/');
  await clickCreateNewGame(page);
}

// Fills in the opened create form
export async function fillCreateForm(page, playerName, mapType = MAP_TYPE) {
  await page.getByLabel('Room Name').fill('Browser test');
  await page.getByLabel('Your Name').fill(playerName);
  await page.getByLabel('Select Map').selectOption(mapType);
}

// Submits the opened create form
export async function startGame(page, playerName, mapType) {
  await fillCreateForm(page, playerName, mapType);
  await page.getByRole('button', { name: 'Start Game' }).click();
  await expectInGame(page, playerName);
}

// Creates a game in the lobby and returns the room code and password it displays
export async function createGame(page, playerName, mapType) {
  await openCreateForm(page);
  await startGame(page, playerName, mapType);
  return {
    code: await page.locator('p', { hasText: 'Room Code:' }).locator('strong').innerText(),
    password: await page.locator('p', { hasText: 'Password:' }).locator('strong').innerText(),
  };
}

// Keeps the Bot Service from controlling the enemies of the games that the page creates, for a test that
// needs them to follow their script. The lobby has no such choice, so it changes the page's request
export const scriptEnemies = (page) => page.route('**/api/createGame', (route) => {
  const request = route.request();
  if (request.method() !== 'POST') return route.continue();
  return route.continue({ postData: { ...request.postDataJSON(), scriptedEnemies: true } });
});

export async function fillJoinForm(page, playerName, { code, password }) {
  await page.goto('/');
  await page.getByRole('button', { name: 'Join Existing Game' }).click();
  await page.getByLabel('Room Code').fill(code);
  await page.getByLabel('Room Password').fill(password);
  await page.getByLabel('Your Name').fill(playerName);
}

export const submitJoinForm = (page) => page.getByRole('button', { name: 'Join Game', exact: true }).click();

// The game page shows the player's name once the server has accepted its connection
export async function expectInGame(page, playerName) {
  await expect(page).toHaveURL(/\/game\?/);
  await expect(page.getByText(`Player Name: ${playerName}`)).toBeVisible();
}

// Alice creates a game and Bob joins it. She walks out from under the spawn points first: a player
// who spawns above another lands on its head and kills it, now or at a later respawn
export async function startTwoPlayerGame(newPlayerPage) {
  const alice = await newPlayerPage();
  const bob = await newPlayerPage();
  const room = await createGame(alice, 'Alice');
  await expectPlayerMoves(alice, 'Alice', alice, 100);
  await fillJoinForm(bob, 'Bob', room);
  await submitJoinForm(bob);
  await expectInGame(bob, 'Bob');
  await expectPlayers(alice, ['Alice', 'Bob']);
  await expectPlayers(bob, ['Alice', 'Bob']);
  return { alice, bob };
}

// The window of the room's settings on the game page. Also a hidden one: Escape hides the window
// before the page removes it, and getByRole finds it until then
export const roomSettings = (page) => page.getByRole('dialog', { name: 'Room settings', includeHidden: true });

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

// The players the game client in this page holds, as the server last sent them
export const heldPlayers = (page) => page.evaluate(() =>
  Object.values(window.gameInstance.gameStateManager.gameObjects)
    .map(object => object.serverState)
    .filter(state => state.objectType === 'player')
    .map(({ name, x, y, dead }) => ({ name, x, y, dead }))
    .sort((a, b) => a.name.localeCompare(b.name)));

export async function expectPlayers(page, names) {
  await expect.poll(async () => (await heldPlayers(page)).map(player => player.name)).toEqual(names);
}

const playerX = async (page, name) => (await heldPlayers(page)).find(player => player.name === name)?.x;

// The player in page moves more than distance px as it holds a key, seen in the page watcher
export async function expectPlayerMoves(page, name, watcher = page, distance = 40) {
  await expect.poll(() => playerX(watcher, name)).toBeDefined();
  const startX = await playerX(watcher, name);
  const middleX = await watcher.evaluate(() => window.gameInstance.canvasSizeX / 2);
  const [key, direction] = startX < middleX ? ['d', 1] : ['a', -1];

  await page.keyboard.down(key);
  await expect.poll(async () => (await playerX(watcher, name) - startX) * direction).toBeGreaterThan(distance);
  await page.keyboard.up(key);
}

// The players spawn in the air, and both stand alive on the ground. Alive too: a dead player lies on
// the ground but cannot shoot. It respawns 5 s after its death
export async function expectOnGround(page) {
  await expect.poll(async () => (await heldPlayers(page)).map(({ y, dead }) => ({ y: Math.round(y), dead })))
    .toEqual([{ y: 540, dead: false }, { y: 540, dead: false }]);
}

// Where shooter stands, and the angle at which its arrow at full charge hits target:
// as high above it as the arrow falls on its way. Both stand on the ground.
export async function aimAt(page, shooter, target) {
  const held = await heldPlayers(page);
  const [from, to] = [shooter, target].map(name => held.find(player => player.name === name));
  const distance = Math.abs(to.x - from.x);
  const elevation = Math.asin(distance * ARROW_GRAVITY / ARROW_SPEED ** 2) / 2;
  return { from, angle: Math.atan2(-Math.sin(elevation), Math.sign(to.x - from.x) * Math.cos(elevation)) };
}

// Points the mouse of shooter, the player of page, at target and shoots at full charge. Both
// stand on the ground.
export async function shoot(page, shooter, target) {
  const { from, angle } = await aimAt(page, shooter, target);
  // The mouse has to stay on the canvas: a click beside it does not shoot
  const width = await page.evaluate(() => window.gameInstance.canvasSizeX);
  const reach = Math.min(300, (Math.cos(angle) < 0 ? from.x : width - from.x) - 10);
  const mouse = await page.evaluate(({ x, y }) => {
    const { canvas, canvasSizeX, canvasSizeY } = window.gameInstance;
    const rect = canvas.getBoundingClientRect();
    return {
      x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
      y: rect.top + canvas.clientTop + y * canvas.clientHeight / canvasSizeY,
    };
  }, { x: from.x + reach * Math.cos(angle), y: from.y + reach * Math.sin(angle) });

  await page.mouse.move(mouse.x, mouse.y);
  await page.mouse.down();
  await page.waitForTimeout(DRAW_MS);
  await page.mouse.up();
}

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

// The "Bots" section of the game page
export const botsSection = (page) => page.getByRole('region', { name: 'Bots' });
export const addButton = (page) => page.getByRole('button', { name: 'Add bot' });
export const difficultyChoice = (page) => page.getByRole('combobox', { name: 'Difficulty' });
export const removeButton = (page, name) => page.getByRole('button', { name: `Remove ${name}` });

// The names the "Bots" section lists
export const listedBots = (page) => botsSection(page).getByRole('listitem').locator('strong');

export async function expectListed(page, names, options) {
  await expect(listedBots(page)).toHaveText(names, options);
}

// Clicks "Add bot" and waits until the bot is listed and in the game. name has the mark of the chosen
// difficulty, which is (M) until another is picked
export async function addBotWithButton(page, name, players) {
  await addButton(page).click();
  await expect(listedBots(page).filter({ hasText: name })).toHaveCount(1);
  await expectPlayers(page, players);
}

// Waits until each player has walked, as the game client of the page holds it. Bots that fight each
// other die, stand and respawn often, so where they are at two moments says little: this
// adds up how far each walks. A fall from a spawn point is straight down and changes no x, and a
// step too long for a walk is a respawn
export async function expectWalk(page, names) {
  await page.evaluate(() => {
    const last = {};
    window.walked = {};
    setInterval(() => {
      for (const { serverState } of Object.values(window.gameInstance.gameStateManager.gameObjects)) {
        if (serverState.objectType !== 'player') continue;
        const { name, x } = serverState;
        const step = Math.abs(x - (last[name] ?? x));
        if (step < 60) window.walked[name] = (window.walked[name] ?? 0) + step;
        last[name] = x;
      }
    }, 20);
  });
  for (const name of names) {
    await expect.poll(() => page.evaluate((name) => window.walked[name] ?? 0, name), { timeout: 30_000 }).toBeGreaterThan(20);
  }
}

// The end of the dash cooldown of a player, in sim ms, which a dash moves on
export const dashCooldownOf = (page, name) => page.evaluate((name) =>
  Object.values(window.gameInstance.gameStateManager.gameObjects)
    .map(object => object.serverState)
    .find(state => state.objectType === 'player' && state.name === name)?.dcd ?? 0, name);

export { expect };

// The states of the objects that the game client in this page holds, as the server last sent them
export const heldObjects = (page, objectType) => page.evaluate((objectType) =>
  Object.values(window.gameInstance.gameStateManager.gameObjects)
    .map(object => object.serverState).filter(state => state.objectType === objectType), objectType);

// A hero of the quest
export const heroOf = async (page, name) => (await heldObjects(page, 'hero')).find(hero => hero.name === name);

// Walks along one axis until the hero has passed a place on it
export async function walkTo(page, name, axis, place) {
  const start = (await heroOf(page, name))[axis];
  const isForward = place > start;
  const key = axis === 'x' ? (isForward ? 'd' : 'a') : (isForward ? 's' : 'w');
  await page.keyboard.down(key);
  await expect.poll(async () => {
    const at = (await heroOf(page, name))[axis];
    return isForward ? at >= place : at <= place;
  }, { intervals: [20], timeout: 15_000 }).toBe(true);
  await page.keyboard.up(key);
}

// Clicks on an enemy, where the page shows it
export async function strike(page, id) {
  const point = await page.evaluate((id) => {
    const { canvas, canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
    const state = gameStateManager.gameObjects[id]?.serverState;
    if (!state) return null;
    const { x, y } = gameStateManager.camera.toCanvas(state);
    const rect = canvas.getBoundingClientRect();
    return {
      x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
      y: rect.top + canvas.clientTop + y * canvas.clientHeight / canvasSizeY,
    };
  }, id);
  if (point) await page.mouse.click(point.x, point.y);
}
