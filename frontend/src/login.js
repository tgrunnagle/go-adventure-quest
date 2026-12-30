import { useSyncExternalStore } from 'react';
import { ErrorResponse, UserManager, WebStorageStateStore } from 'oidc-client-ts';

// Who plays, on a server that requires login: the sign-in with an OpenID Connect provider, and the access token of
// each request (see docs/architecture/frontend/login.md). Without the provider's address in config.js login is off,
// and nobody has an account.
const issuer = window.APP_CONFIG?.OIDC_ISSUER_URL;
const clientId = window.APP_CONFIG?.OIDC_CLIENT_ID;

export const isLoginOn = Boolean(issuer && clientId);

// The one address that the provider returns to, after a sign-in and after a sign-out
export const SIGNED_IN_PATH = '/signed-in';

// The access token is renewed after this part of its life
const RENEW_AFTER = 0.75;

// Less than the server lets a connection wait for its player (NOBODY_TIMEOUT in backend/pkg/engine/server/login.go)
const PROVIDER_TIMEOUT_S = 5;

const SIGN_IN_TEXT = 'Sign in to play';
const ENDED_TEXT = 'Your login has ended. Sign in again';
const UNREACHABLE_TEXT = 'The login provider cannot be reached, try again later';

// A request has no access token. It is temporary while the provider cannot be reached, and otherwise only the player
// can help, who has to sign in
export class LoginError extends Error {
  constructor(message, isTemporary) {
    super(message);
    this.isTemporary = isTemporary;
  }
}

// In sessionStorage, so that a tab has its login for as long as it is open
const sessionStore = () => new WebStorageStateStore({ store: window.sessionStorage });

const manager = isLoginOn ? new UserManager({
  authority: issuer,
  client_id: clientId,
  redirect_uri: window.location.origin + SIGNED_IN_PATH,
  scope: 'openid profile',
  userStore: sessionStore(),
  stateStore: sessionStore(),
  automaticSilentRenew: false,
  requestTimeoutInSeconds: PROVIDER_TIMEOUT_S,
}) : null;

// What the components show: whether the login is still being read, the account as { id, name } or null, and why there
// is none, or ''. Replaced on each change
let state = { isLoading: isLoginOn, account: null, reason: '' };
// The provider's answer for the account, with its tokens, or null
let user = null;
let renewTimer = null;
const listeners = new Set();

const setUser = (newUser, reason = '') => {
  user = newUser;
  state = {
    isLoading: false,
    account: user && { id: user.profile.sub, name: user.profile.preferred_username ?? '' },
    reason,
  };
  clearTimeout(renewTimer);
  // Without a refresh token the login goes on until the token has run out
  if (user?.refresh_token && !user.expired) renewTimer = setTimeout(() => renew().catch(() => {}), user.expires_in * 1000 * RENEW_AFTER);
  listeners.forEach(listener => listener());
};

const loaded = manager?.getUser().catch(() => null).then((stored) => {
  // A sign-in that has just come back is newer
  if (state.isLoading) setUser(stored);
});

// Ends the login in this tab, as the server or the provider takes it no more. Returns the error for whoever needed it
export const endLogin = async () => {
  await manager.removeUser();
  setUser(null, ENDED_TEXT);
  return new LoginError(ENDED_TEXT, false);
};

// The renewal that is under way, or null. Whoever needs a token meanwhile waits for it
let renewing = null;

// Gets a new access token without the player, and returns it. Rejects with a LoginError
export const renew = () => {
  renewing ??= (async () => {
    try {
      const renewed = user?.refresh_token ? await manager.signinSilent() : null;
      if (!renewed) throw await endLogin();
      setUser(renewed);
      return renewed.access_token;
    } catch (error) {
      if (error instanceof LoginError) throw error;
      // The provider's own refusal, as when its session has ended. Any other error says nothing of the login
      if (error instanceof ErrorResponse) throw await endLogin();
      throw new LoginError(UNREACHABLE_TEXT, true);
    }
  })().finally(() => { renewing = null; });
  return renewing;
};

// An access token that has not run out, renewed if need be. Rejects with a LoginError
export const freshToken = async () => {
  await loaded;
  if (!user) throw new LoginError(state.reason || SIGN_IN_TEXT, false);
  return user.expired ? renew() : user.access_token;
};

// The game client in public/ takes its tokens from here
if (isLoginOn) window.gameLogin = { freshToken, renew, endLogin };

// What the page shows where canSignIn() is false
export const INSECURE_TEXT = 'The browser allows no sign-in here, because the page is on http and not on localhost. Open it on https';

// Whether the browser lets a page sign in here: PKCE needs crypto.subtle, which only a secure context has
export const canSignIn = () => window.isSecureContext;

const setReason = (reason) => {
  state = { ...state, reason };
  listeners.forEach(listener => listener());
};

// Leaves the page for the provider, which comes back to SIGNED_IN_PATH. The page goes on at returnTo, which stays in
// this browser: the address of a game holds the player token. Only a click of the player may call it, so that no
// refusal can loop
export const signIn = async (returnTo = '/') => {
  setReason('');
  try {
    await manager.signinRedirect({ state: { returnTo } });
  } catch (error) {
    console.error('Error signing in:', error);
    setReason(UNREACHABLE_TEXT);
  }
};

let finishing = null;

// Ends a sign-in or a sign-out with what the provider added to the address, and returns where the page goes on. An
// address can be used once, so another call gets the same answer
export const finishSignIn = () => {
  finishing ??= (async () => {
    await loaded;
    const params = new URLSearchParams(window.location.search);
    if (!params.has('code') && !params.has('error')) return '/';
    try {
      const signedIn = await manager.signinRedirectCallback();
      setUser(signedIn);
      return signedIn.state?.returnTo ?? '/';
    } catch (error) {
      console.error('Error signing in:', error);
      // Not the text of the address, which anybody can write
      setReason(params.get('error') === 'access_denied' ? 'The sign-in was cancelled or refused' : 'The sign-in failed, try again');
      return '/';
    }
  })().finally(() => { finishing = null; });
  return finishing;
};

// Leaves the open game, forgets the login and leaves the page for the provider, which ends its session too
export const signOut = async () => {
  await window.gameInstance?.exitGame();
  await renewing?.catch(() => {});
  const idToken = user?.id_token;
  await manager.removeUser();
  setUser(null);
  try {
    const url = await manager.metadataService.getEndSessionEndpoint();
    if (!url) return;
    // A form, as a link would put the token into an address
    const form = document.createElement('form');
    form.method = 'post';
    form.action = url;
    const fields = { client_id: clientId, post_logout_redirect_uri: window.location.origin + SIGNED_IN_PATH, id_token_hint: idToken };
    Object.entries(fields).filter(([, value]) => value).forEach(([name, value]) => {
      form.append(Object.assign(document.createElement('input'), { type: 'hidden', name, value }));
    });
    document.body.append(form);
    form.submit();
  } catch (error) {
    console.error('Error signing out:', error);
    setReason('Signed out here, but the login provider cannot be reached: it may sign you in again without a password');
  }
};

const subscribe = (listener) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

// The login as { isLoading, account, reason }, which follows its changes
export const useLogin = () => useSyncExternalStore(subscribe, () => state);

export const currentAccount = () => state.account;
