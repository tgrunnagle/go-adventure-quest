import {
  addToCreate, clickCreateNewWorld, closeRoomSettings, continueButton, exitGame, expect, expectInGame, expectPlayerMoves, expectPlayers,
  heldObjects, heroOf, openRoomSettings, roomOf, roomSettings, submitJoinForm, test,
} from '../game.js';
import { BOW, holdKeys, keysTo, letGo, noteEnemies, walkToPlace, weaponOf } from '../quest.js';
import {
  addAccount, choosePassword, deleteAccount, endSessions, fillKeycloakForm, KEYCLOAK_URL, newAccount, signIn, signInButton,
  withTokenLife,
} from './keycloak.js';
import { expectReadable } from '../theme.js';

const LOST_AT_CLOSE = 4000;
const ENDED = 'Your login has ended. Sign in again';

// How long the access tokens of the tests live that wait for their end
const TOKEN_LIFE_S = 8;

const entries = (page) => page.getByRole('region', { name: 'Your Worlds' }).getByRole('listitem');

// Creates a world in the opened lobby, under the name of the account, and returns its code and password. With a
// mapType, which the lobby does not have, the world is on that map alone. Its enemies follow their script unless they
// are trained: the Bot Service has places for 10 worlds, each until 2 minutes after its test
async function createWorld(page, account, mapType, { trainedEnemies = false } = {}) {
  await addToCreate(page, { ...(mapType && { mapType }), ...(!trainedEnemies && { scriptedEnemies: true }) });
  await clickCreateNewWorld(page);
  await expect(page.getByLabel('Your Name')).toHaveCount(0);
  await page.getByLabel('World Name').fill('Browser test');
  await page.getByRole('button', { name: 'Start Game' }).click();
  await expectInGame(page, account.name);
  return roomOf(page);
}

async function joinWorld(page, account, { code, password }) {
  await page.getByRole('button', { name: 'Join Existing World' }).click();
  await expect(page.getByLabel('Your Name')).toHaveCount(0);
  await page.getByLabel('World Code').fill(code);
  await page.getByLabel('World Password').fill(password);
  await submitJoinForm(page);
  await expectInGame(page, account.name);
}

// Lets the test cut the connection of a page, which has to open its game after this, and keeps the access token of
// each RejoinGame. After forget() the next one is told that the server does not know the room
async function controlConnection(page) {
  const control = { tokens: [], connection: null, isForgotten: false };
  await page.routeWebSocket(/\/ws\?/, (client) => {
    const server = client.connectToServer();
    control.connection = { client, server };
    client.onMessage((message) => {
      const { type, payload } = JSON.parse(message);
      if (type === 'RejoinGame') control.tokens.push(payload.accessToken);
      if (type === 'RejoinGame' && control.isForgotten) {
        control.isForgotten = false;
        client.send(JSON.stringify({ type: 'RejoinGameResponse', payload: { success: false, error: 'Room not found' } }));
        return;
      }
      server.send(message);
    });
  });
  control.cut = () => Promise.all([control.connection.client.close({ code: LOST_AT_CLOSE }), control.connection.server.close()]);
  control.forget = () => {
    control.isForgotten = true;
    return control.cut();
  };
  // The server takes the player out of the world, as it does with one that is away for 60 s, and then the page loses its
  // connection
  control.losePlayer = () => {
    control.connection.server.send(JSON.stringify({ type: 'ExitGame', payload: {} }));
    return control.cut();
  };
  return control;
}

// Answers a request of the page as a server that refuses its access token
const refuseLogin = (route) => route.fulfill({
  status: 401,
  headers: { 'access-control-allow-origin': '*' },
  json: { success: false, error: 'Sign in to play', reason: 'login_required' },
});

async function rename(page, name) {
  await openRoomSettings(page);
  await roomSettings(page).getByLabel('World Name').fill(name);
  await closeRoomSettings(page, 'OK');
}

// When a token runs out, in ms
const endOf = (token) => 1000 * JSON.parse(Buffer.from(token.split('.')[1], 'base64url')).exp;

// Waits until an access token has run out, by the clock of the page and that of Keycloak
const waitForEnd = (token) => expect.poll(() => Date.now() - endOf(token), { timeout: 20_000 }).toBeGreaterThan(1000);

async function pickUpBow(page, name) {
  await walkToPlace(page, name, BOW);
  await page.keyboard.press('e');
  await expectBow(page, name);
}

const expectBow = (page, name) => expect.poll(async () => {
  const [hero, bow] = [await heroOf(page, name), (await heldObjects(page, 'item')).find(({ kind }) => kind === 'bow')];
  return Boolean(hero) && bow?.own === hero.id;
}).toBe(true);

async function takeBowInHand(page, name) {
  await pickUpBow(page, name);
  await page.keyboard.press('q');
  await expect.poll(() => weaponOf(page, name)).toBe('bow');
}

// The hero of a player is a new one: with the sword, and without an item
async function expectNewHero(page, name) {
  const { id, wpn } = await heroOf(page, name);
  expect(wpn).toBe('sword');
  expect((await heldObjects(page, 'item')).filter(({ own }) => own === id)).toEqual([]);
}

test('A player that leaves and joins again has its bow, and the hero of a second account does not', async ({ newPlayerPage }) => {
  const [ann, ben] = [await newAccount('ann'), await newAccount('ben')];
  const [annPage, benPage] = [await newPlayerPage(), await newPlayerPage()];
  await signIn(annPage, ann);
  const world = await createWorld(annPage, ann);
  await takeBowInHand(annPage, ann.name);
  const { id } = await heroOf(annPage, ann.name);
  await exitGame(annPage);

  await signIn(benPage, ben);
  await joinWorld(benPage, ben, world);
  await expectPlayers(benPage, [ben.name]);
  await expectNewHero(benPage, ben.name);
  await joinWorld(annPage, ann, world);
  for (const page of [annPage, benPage]) {
    await expectPlayers(page, [ann.name, ben.name].sort());
    await expectBow(page, ann.name);
    expect(await heroOf(page, ann.name)).toMatchObject({ wpn: 'bow' });
    expect((await heroOf(page, ann.name)).id).not.toBe(id);
    await expectNewHero(page, ben.name);
  }
});

test('A new account with the name of a deleted one gets a new hero, and not the items of the old one', async ({ newPlayerPage }) => {
  const [ann, ben] = [await newAccount('ann'), await newAccount('ben')];
  const [annPage, benPage, newPage] = [await newPlayerPage(), await newPlayerPage(), await newPlayerPage()];
  await signIn(annPage, ann);
  const world = await createWorld(annPage, ann);
  await signIn(benPage, ben);
  await joinWorld(benPage, ben, world);
  await takeBowInHand(annPage, ann.name);
  await expectBow(benPage, ann.name);
  await exitGame(annPage);
  await expectPlayers(benPage, [ben.name]);

  await deleteAccount(ann);
  const newAnn = await addAccount(ann.name);
  expect(newAnn.id).not.toBe(ann.id);
  await signIn(newPage, newAnn);
  await joinWorld(newPage, newAnn, world);
  for (const page of [newPage, benPage]) {
    await expectPlayers(page, [ann.name, ben.name].sort());
    await expectNewHero(page, ann.name);
  }
  await expectPlayerMoves(newPage, ann.name, benPage);
});

test('AC2.1: two players sign in at Keycloak and play in one world, each under the name of its account', async ({ newPlayerPage }) => {
  const [ann, ben] = [await newAccount('ann'), await newAccount('ben')];
  const [annPage, benPage] = [await newPlayerPage(), await newPlayerPage()];

  // Without a login the lobby offers nothing else
  await annPage.goto('/');
  await expect(signInButton(annPage)).toBeVisible();
  await expect(annPage.getByRole('button')).toHaveCount(1);

  await signIn(annPage, ann);
  const world = await createWorld(annPage, ann);
  await signIn(benPage, ben);
  await joinWorld(benPage, ben, world);
  await expectPlayers(annPage, [ann.name, ben.name].sort());
  await expectPlayers(benPage, [ann.name, ben.name].sort());
  await expectPlayerMoves(annPage, ann.name, benPage);
  await expectPlayerMoves(benPage, ben.name, annPage);
});

test('AC2.2: a page whose token ran out gets its connection back with a new one, without a click', async ({ newPlayerPage }) => {
  await withTokenLife(TOKEN_LIFE_S, async () => {
    const ann = await newAccount('ann');
    const page = await newPlayerPage();
    const control = await controlConnection(page);
    let isHeld = true;
    let renewals = 0;
    await page.route(`${KEYCLOAK_URL}/**/token`, (route) => {
      if (!(route.request().postData() ?? '').includes('grant_type=refresh_token')) return route.continue();
      if (isHeld) return route.abort();
      renewals += 1;
      return route.continue();
    });
    await signIn(page, ann);
    await createWorld(page, ann);
    await expect.poll(() => heroOf(page, ann.name)).toBeDefined();
    const { id } = await heroOf(page, ann.name);

    await waitForEnd(control.tokens[0]);
    // The open connection goes on
    await expectPlayerMoves(page, ann.name);
    expect(control.tokens).toHaveLength(1);
    expect(renewals).toBe(0);

    // While the provider cannot be reached the login goes on, and the page tries again
    await control.cut();
    await expect(page.getByText('The login provider cannot be reached, try again later')).toBeVisible();
    await expect(page.getByText(ENDED)).toHaveCount(0);
    await expect(signInButton(page)).toHaveCount(0);
    expect(control.tokens).toHaveLength(1);
    isHeld = false;
    await expect.poll(() => control.tokens.length).toBe(2);
    expect(endOf(control.tokens[1])).toBeGreaterThan(Date.now());
    expect(control.tokens[1]).not.toBe(control.tokens[0]);
    await expectInGame(page, ann.name);
    await expect(page.getByText('Connecting to server...')).toHaveCount(0);
    await expectPlayerMoves(page, ann.name);
    expect((await heroOf(page, ann.name)).id).toBe(id);
  });
});

test('The page renews its token before it runs out', async ({ newPlayerPage }) => {
  await withTokenLife(TOKEN_LIFE_S, async () => {
    const ann = await newAccount('ann');
    const page = await newPlayerPage();
    const renewed = page.waitForRequest((request) => (request.postData() ?? '').includes('grant_type=refresh_token'));
    await signIn(page, ann);
    const signedInAt = Date.now();
    await renewed;
    expect(Date.now() - signedInAt).toBeLessThan(TOKEN_LIFE_S * 1000);
  });
});

// Its player is gone from the world meanwhile, so the page joins it anew
test('AC2.3: after the end of its session a player signs in again and is back in the world', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  await withTokenLife(TOKEN_LIFE_S, async () => {
    const ann = await newAccount('ann');
    const page = await newPlayerPage();
    const control = await controlConnection(page);
    await signIn(page, ann);
    const { code } = await createWorld(page, ann);
    await pickUpBow(page, ann.name);
    const { id } = await heroOf(page, ann.name);

    await endSessions(ann);
    await waitForEnd(control.tokens[0]);
    // The page may have renewed it before the session ended
    await page.waitForTimeout(TOKEN_LIFE_S * 1000);
    await expectPlayerMoves(page, ann.name);
    await control.losePlayer();
    await expect(page.getByRole('status')).toContainText(ENDED);
    await expect(page).toHaveURL(/\/game\?/);

    await signInButton(page).click();
    await fillKeycloakForm(page, ann);
    await expectInGame(page, ann.name);
    expect((await roomOf(page)).code).toBe(code);
    await expectBow(page, ann.name);
    // The same account, as a new player
    await expectPlayers(page, [ann.name]);
    expect((await heroOf(page, ann.name)).id).not.toBe(id);
    await expectPlayerMoves(page, ann.name);
  });
});

test('A settings change after the end of the login says so and offers "Sign in", and the game goes on', async ({ newPlayerPage }) => {
  await withTokenLife(TOKEN_LIFE_S, async () => {
    const ann = await newAccount('ann');
    const page = await newPlayerPage();
    await signIn(page, ann);
    await createWorld(page, ann);
    await endSessions(ann);
    await page.waitForTimeout(TOKEN_LIFE_S * 1000 + 1000);

    await openRoomSettings(page);
    await roomSettings(page).getByLabel('World Name').fill('Renamed');
    await closeRoomSettings(page, 'OK');
    await expect(page.getByRole('status')).toContainText(ENDED);
    await expectPlayerMoves(page, ann.name);

    await signInButton(page).click();
    await fillKeycloakForm(page, ann);
    await expectInGame(page, ann.name);
    await expect(page.getByRole('status')).toHaveCount(0);
  });
});

test('A request whose token the server refuses is sent once more with a new one, and no more', async ({ newPlayerPage }) => {
  const ann = await newAccount('ann');
  const page = await newPlayerPage();
  await signIn(page, ann);
  await createWorld(page, ann);
  const sent = [];
  let isAlwaysRefused = false;
  await page.route('**/api/rooms/*/settings', (route) => {
    if (route.request().method() !== 'PUT') return route.continue();
    sent.push(route.request().headers().authorization);
    return isAlwaysRefused || sent.length === 1 ? refuseLogin(route) : route.continue();
  });
  await rename(page, 'Renamed');
  await expect(page.getByRole('heading', { name: 'World: Renamed' })).toBeVisible();
  expect(sent).toHaveLength(2);
  expect(sent[1]).toMatch(/^Bearer ./);
  expect(sent[1]).not.toBe(sent[0]);

  isAlwaysRefused = true;
  await rename(page, 'Again');
  await expect(page.getByRole('status')).toContainText(ENDED);
  await expect(signInButton(page)).toBeVisible();
  expect(sent).toHaveLength(4);
});

test('The way back into a world waits for the provider, and offers "Sign in" once the login has ended', async ({ newPlayerPage }) => {
  const ann = await newAccount('ann');
  const page = await newPlayerPage();
  const control = await controlConnection(page);
  await signIn(page, ann);
  const { code } = await createWorld(page, ann);
  await expectPlayerMoves(page, ann.name);
  // The server refuses the token of the first try for good, so only a renewed one leads back
  let refused;
  await page.route('**/api/joinGame', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { authorization } = route.request().headers();
    refused ??= authorization;
    return authorization === refused ? refuseLogin(route) : route.continue();
  });
  let isHeld = true;
  await page.route(`${KEYCLOAK_URL}/**/token`, (route) => (isHeld ? route.abort() : route.continue()));

  await control.forget();
  await expect(page.getByRole('status')).toContainText('The login provider cannot be reached, try again later. Trying again in 2 s...');
  await expect(signInButton(page)).toHaveCount(0);
  await expect(page.getByRole('status')).toContainText('The login provider cannot be reached, try again later. Trying again in 4 s...');
  expect(refused).toMatch(/^Bearer /);
  isHeld = false;
  await expect(page.getByRole('status')).toHaveCount(0);
  await expectInGame(page, ann.name);
  expect((await roomOf(page)).code).toBe(code);
  await expectPlayerMoves(page, ann.name);

  await endSessions(ann);
  await page.route('**/api/joinGame', refuseLogin);
  await control.forget();
  await expect(page.getByRole('status')).toContainText(ENDED);
  await page.unroute('**/api/joinGame');
  await signInButton(page).click();
  await fillKeycloakForm(page, ann);
  await expectInGame(page, ann.name);
  expect((await roomOf(page)).code).toBe(code);
});

test('Without a refresh token the login goes on until the token has run out', async ({ newPlayerPage }) => {
  await withTokenLife(TOKEN_LIFE_S, async () => {
    const ann = await newAccount('ann');
    const page = await newPlayerPage();
    // As a provider that gives a browser none
    await page.route(`${KEYCLOAK_URL}/**/token`, async (route) => {
      const response = await route.fetch();
      const { refresh_token: _, ...tokens } = await response.json();
      await route.fulfill({ response, json: tokens });
    });
    await signIn(page, ann);
    await clickCreateNewWorld(page);
    // Longer than the page waits before it renews a token
    await page.waitForTimeout(TOKEN_LIFE_S * 1000 * 0.85);
    await expect(page.getByText(`Signed in as ${ann.name}`)).toBeVisible();
    await page.waitForTimeout(TOKEN_LIFE_S * 1000 * 0.3);
    await expect(page.getByText(`Signed in as ${ann.name}`)).toBeVisible();
    await page.getByLabel('World Name').fill('Too late');
    await page.getByRole('button', { name: 'Start Game' }).click();
    await expect(page.getByText(ENDED)).toBeVisible();
    await expect(signInButton(page)).toBeVisible();
  });
});

test('A sign-in from the game page that cannot begin says why', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  await page.route(`${KEYCLOAK_URL}/**`, (route) => route.abort());
  await page.goto('/game?roomId=a&playerId=b&playerToken=c&canvasSizeX=800&canvasSizeY=600');
  await expect(page.getByRole('status')).toContainText('Sign in to play');
  await signInButton(page).click();
  await expect(page.getByRole('status')).toContainText('The login provider cannot be reached, try again later');
});

test('AC3.1: a player with a temporary password chooses its own at the first sign-in, and signs in with it', async ({ newPlayerPage }) => {
  const added = await newAccount('ann', { temporary: true });
  const page = await newPlayerPage();
  await page.goto('/');
  await signInButton(page).click();
  await fillKeycloakForm(page, added);
  const ann = await choosePassword(page, added);
  await expect(page.getByText(`Signed in as ${ann.name}`)).toBeVisible();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(signInButton(page)).toBeVisible();
  await signIn(page, ann);
});

test('An entry from before login belongs to the account that plays it', async ({ newPlayerPage }) => {
  const [ann, ben, cleo] = [await newAccount('ann'), await newAccount('ben'), await newAccount('cleo')];
  const [page, cleoPage] = [await newPlayerPage(), await newPlayerPage()];
  await signIn(cleoPage, cleo);
  const world = await createWorld(cleoPage, cleo);
  await page.goto('/');
  const old = { ...world, name: 'Old world', playerName: 'Al', players: [], playedAt: 1000 };
  await page.evaluate((entry) => window.localStorage.setItem('adventure-quest.worlds', JSON.stringify([entry])), old);

  await signIn(page, ann);
  await page.getByRole('button', { name: 'Play Old world' }).click();
  await expectInGame(page, ann.name);
  await exitGame(page);
  await expect(entries(page)).toHaveCount(1);
  await page.getByRole('button', { name: 'Sign out' }).click();
  await signIn(page, ben);
  await expect(page.getByRole('button', { name: 'Create New World' })).toBeVisible();
  await expect(entries(page)).toHaveCount(0);
});

test('AC2.4: the address of a game does not give its player to another account', async ({ newPlayerPage }) => {
  const [ann, ben] = [await newAccount('ann'), await newAccount('ben')];
  const [annPage, benPage] = [await newPlayerPage(), await newPlayerPage()];
  await signIn(annPage, ann);
  await createWorld(annPage, ann);
  await expect.poll(() => heroOf(annPage, ann.name)).toBeDefined();
  const { id } = await heroOf(annPage, ann.name);

  // Without a login the address leads to a sign-in, and that back to it
  await benPage.goto(annPage.url());
  await expect(benPage.getByRole('status')).toContainText('Sign in to play');
  await signInButton(benPage).click();
  await fillKeycloakForm(benPage, ben);
  await expect(benPage).toHaveURL(annPage.url());
  await expect(benPage.getByText('Error: Invalid player token')).toBeVisible();
  expect(await heldObjects(benPage, 'hero')).toEqual([]);
  await benPage.reload();
  await expect(benPage.getByText('Error: Invalid player token')).toBeVisible();

  await expectPlayers(annPage, [ann.name]);
  await expectPlayerMoves(annPage, ann.name);
  expect((await heroOf(annPage, ann.name)).id).toBe(id);
});

test('AC2.5: after a sign-out Keycloak asks for the password again, and the next account sees only its own worlds', async ({ newPlayerPage }) => {
  const [ann, ben] = [await newAccount('ann'), await newAccount('ben')];
  const [page, benPage] = [await newPlayerPage(), await newPlayerPage()];
  await page.goto('/');
  // From before login
  const old = { code: 'OLD1', name: 'Old world', password: 'PASSWORD', playerName: 'Al', players: [], playedAt: 1000 };
  await page.evaluate((world) => window.localStorage.setItem('adventure-quest.worlds', JSON.stringify([world])), old);

  await signIn(page, ann);
  const world = await createWorld(page, ann);
  await signIn(benPage, ben);
  await joinWorld(benPage, ben, world);
  await expectPlayers(benPage, [ann.name, ben.name].sort());
  // The Back button leaves the game open, and the sign-out ends it
  await page.goBack();
  await expect(entries(page)).toHaveCount(2);
  const idTokens = [];
  page.on('request', (request) => { if (request.url().includes('id_token')) idTokens.push(request.url()); });
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(signInButton(page)).toBeVisible();
  await expect(page).toHaveURL('/');
  await expect(page.getByRole('button')).toHaveCount(1);
  await expectPlayers(benPage, [ben.name]);
  expect(idTokens).toEqual([]);

  await signIn(page, ben);
  await expect(entries(page).locator('strong')).toHaveText(['Old world']);
  await page.getByRole('button', { name: 'Sign out' }).click();
  await signIn(page, ann);
  await expect(entries(page).locator('strong')).toHaveText(['Browser test', 'Old world']);
  await expect(entries(page).first()).toContainText(`As ${ann.name}`);
  await page.getByRole('button', { name: 'Play Browser test' }).click();
  await expectInGame(page, ann.name);
});

test('AC2.5 of #89: Continue opens the world of the account that signed in, and not that of another one in the same browser', async ({ newPlayerPage }) => {
  const [ann, ben] = [await newAccount('ann'), await newAccount('ben')];
  const page = await newPlayerPage();
  await page.goto('/');
  await expect(signInButton(page)).toBeVisible();
  await expect(page.getByRole('button')).toHaveCount(1);

  const codes = {};
  for (const account of [ann, ben]) {
    await signIn(page, account);
    // Ben sees nothing of the world of Ann
    await expect(page.getByRole('button', { name: 'Create New World' })).toBeVisible();
    await expect(continueButton(page)).toHaveCount(0);
    codes[account.name] = (await createWorld(page, account)).code;
    await exitGame(page);
    await page.getByRole('button', { name: 'Sign out' }).click();
    await expect(signInButton(page)).toBeVisible();
    await expect(page.getByRole('button')).toHaveCount(1);
  }
  // The world of Ben was played last in this browser
  await signIn(page, ann);
  await continueButton(page).click();
  await expectInGame(page, ann.name);
  expect((await roomOf(page)).code).toBe(codes[ann.name]);
});

test('every text can be read of the card to sign in, and of the bar that names the account', async ({ newPlayerPage }) => {
  const ann = await newAccount('ann');
  const page = await newPlayerPage();
  await page.goto('/');
  await expectReadable(page, page.getByRole('region', { name: 'Sign in' }), 'Sign in');
  await signIn(page, ann);
  await expectReadable(page, page.locator('.account'), 'Signed in as', ann.name, 'Sign out');
});

test('AC2.6: the lobby shows once why a sign-in failed, and Keycloak never gets the player token', async ({ newPlayerPage }) => {
  const ann = await newAccount('ann');
  const page = await newPlayerPage();
  const refusal = page.getByText('The sign-in was cancelled or refused');
  // A refusal of the provider, with the state that the page gave it
  await page.route(`${KEYCLOAK_URL}/**/auth?**`, (route) => {
    const asked = new URL(route.request().url()).searchParams;
    const answer = new URLSearchParams({ error: 'access_denied', state: asked.get('state') });
    return route.fulfill({ status: 302, headers: { location: `${asked.get('redirect_uri')}?${answer}` } });
  }, { times: 1 });
  await page.goto('/');
  await signInButton(page).click();
  await expect(refusal).toBeVisible();
  await expect(page).toHaveURL('/');
  await page.reload();
  await expect(signInButton(page)).toBeVisible();
  await expect(refusal).toHaveCount(0);

  await page.goto('/signed-in?error=access_denied');
  await expect(refusal).toBeVisible();
  await expect(page).toHaveURL('/');

  const sent = [];
  page.on('request', (request) => {
    if (request.url().startsWith(KEYCLOAK_URL)) sent.push(JSON.stringify([request.url(), request.postData(), request.headers()]));
  });
  await signIn(page, ann);
  await createWorld(page, ann);
  const address = page.url();
  const token = new URL(address).searchParams.get('playerToken');
  expect(token).toBeTruthy();
  // The page of the game signs in too, and keeps the address in the browser
  await page.evaluate(() => window.sessionStorage.clear());
  await page.reload();
  await signInButton(page).click();
  await expect(page).toHaveURL(address);
  await expectInGame(page, ann.name);
  await exitGame(page);
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(signInButton(page)).toBeVisible();

  expect(sent.length).toBeGreaterThan(4);
  expect(sent.filter(request => request.includes(token))).toEqual([]);
});

test('The page says why it cannot sign in where the browser does not allow it', async ({ newPlayerPage }) => {
  const page = await newPlayerPage();
  // As on http with another name than localhost
  await page.addInitScript(() => Object.defineProperty(window, 'isSecureContext', { value: false }));
  await page.goto('/');
  await expect(page.getByText('the page is on http and not on localhost')).toBeVisible();
  await expect(signInButton(page)).toBeDisabled();
  await page.goto('/game?roomId=a&playerId=b&playerToken=c&canvasSizeX=800&canvasSizeY=600');
  await expect(page.getByRole('status')).toContainText('the page is on http and not on localhost');
  await expect(signInButton(page)).toBeDisabled();
});

test('AC3.2: a trained model controls an enemy that has seen a player, with login', async ({ newPlayerPage }) => {
  const ann = await newAccount('ann');
  const page = await newPlayerPage();
  await signIn(page, ann);
  await createWorld(page, ann, 'arena', { trainedEnemies: true });
  const controlled = await noteEnemies(page, 'ctl');
  // To the east, where the skeleton is
  await holdKeys(page, keysTo(1, 0));
  await expect.poll(controlled, { intervals: [50], timeout: 20_000 }).not.toEqual([]);
  await letGo(page);
});
