import { randomBytes } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { expect } from '@playwright/test';

// The Keycloak of the deployment, over the API of its admin. `task fe:test:e2e:login` sets both
export const KEYCLOAK_URL = process.env.ADVENTURE_QUEST_KEYCLOAK_URL;
const PASSWORD_FILE = process.env.ADVENTURE_QUEST_KEYCLOAK_PASSWORD_FILE;
if (!KEYCLOAK_URL || !PASSWORD_FILE) throw new Error('Run `task fe:test:e2e:login`.');

async function send(url, options) {
  const response = await fetch(url, options);
  if (!response.ok) throw new Error(`${options.method} ${url} got ${response.status}`);
  return response;
}

// A request to the admin API of the realm. The admin's token lives for a minute, so each one gets its own
async function admin(method, path, body) {
  const login = await send(`${KEYCLOAK_URL}/realms/master/protocol/openid-connect/token`, {
    method: 'POST',
    body: new URLSearchParams({
      grant_type: 'password', client_id: 'admin-cli', username: 'admin', password: readFileSync(PASSWORD_FILE, 'utf8'),
    }),
  });
  const { access_token: token } = await login.json();
  return send(`${KEYCLOAK_URL}/admin/realms/quest${path}`, {
    method,
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    body: body && JSON.stringify(body),
  });
}

const newPassword = () => randomBytes(12).toString('hex');

// Adds an account whose name nobody else has
export const newAccount = (name, options) => addAccount(`${name}-${randomBytes(3).toString('hex')}`, options);

// Adds an account with exactly this name, and a random password. A temporary one has to be replaced at the first sign-in
export async function addAccount(name, { temporary = false } = {}) {
  const account = { name, password: newPassword() };
  const response = await admin('POST', '/users', {
    username: account.name, enabled: true, credentials: [{ type: 'password', value: account.password, temporary }],
  });
  return { ...account, id: response.headers.get('location').split('/').pop() };
}

// Ends every session that an account has at the provider
export const endSessions = (account) => admin('POST', `/users/${account.id}/logout`);

export const deleteAccount = (account) => admin('DELETE', `/users/${account.id}`);

// Runs act while the access tokens that Keycloak makes live for a few seconds
export async function withTokenLife(seconds, act) {
  const [client] = await (await admin('GET', '/clients?clientId=quest-page')).json();
  const setLife = (life) => admin('PUT', `/clients/${client.id}`, {
    ...client, attributes: { ...client.attributes, 'access.token.lifespan': life },
  });
  await setLife(String(seconds));
  try {
    await act();
  } finally {
    await setLife('');
  }
}

export const signInButton = (page) => page.getByRole('button', { name: 'Sign in', exact: true });

// Fills in Keycloak's own form, which the page must show
export async function fillKeycloakForm(page, account) {
  await expect(page).toHaveURL((url) => url.origin === KEYCLOAK_URL);
  await page.locator('#username').fill(account.name);
  await page.locator('#password').fill(account.password);
  await page.locator('#kc-login').click();
}

// Chooses an own password in Keycloak's form, which the page must show, and returns the account with it
export async function choosePassword(page, account) {
  await expect(page.locator('#password-new')).toBeVisible();
  const chosen = { ...account, password: newPassword() };
  await page.locator('#password-new').fill(chosen.password);
  await page.locator('#password-confirm').fill(chosen.password);
  await page.getByRole('button', { name: 'Submit' }).click();
  return chosen;
}

// Opens the lobby and signs in there
export async function signIn(page, account) {
  await page.goto('/');
  await signInButton(page).click();
  await fillKeycloakForm(page, account);
  await expect(page).toHaveURL('/');
  await expect(page.getByText(`Signed in as ${account.name}`)).toBeVisible();
}
