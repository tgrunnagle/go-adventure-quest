# Login in the page

> **Covers**: Signing in and out, where tokens are kept, how they are renewed, and what the page shows when a login
> has ended.
>
> **Code**: [`frontend/src/login.js`](../../../frontend/src/login.js),
> [`frontend/src/pages/SignedInPage.js`](../../../frontend/src/pages/SignedInPage.js),
> [`frontend/src/components/SignInCard.js`](../../../frontend/src/components/SignInCard.js),
> [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js)
>
> **Related**: [Login](../backend/login.md) on the server, [React application](react-app.md), [API client and WebSocket
> communication](protocol.md)

## Settings

`config.js` names the provider in `OIDC_ISSUER_URL` and the page's client in `OIDC_CLIENT_ID`. Without them login is off
(`isLoginOn`), and players choose their names in the lobby.

## Signing in

[login.js](../../../frontend/src/login.js) signs in with `oidc-client-ts`: the authorization code flow with PKCE. The
components follow the login with `useLogin()`, as `{isLoading, account, reason}`.

- **Without a login the lobby shows only the title and "Sign in"** ([SignInCard](../../../frontend/src/components/SignInCard.js)), with
  the reason if a sign-in failed or the login has ended. With one it shows the account's name and "Sign out" in a corner, and its
  menu, whose forms ask for no name and whose Continue and list have the worlds of that account and those [from before
  login](react-app.md#the-list-of-worlds).
- **Only a click signs in** (`signIn()`), so no refusal can become a loop.
- **The provider returns to `/signed-in`** ([SignedInPage](../../../frontend/src/pages/SignedInPage.js)), which goes on to
  where the player was (`finishSignIn()`). That place stays in `sessionStorage`: the address of a game holds the player
  token, which the provider must not see. The page writes its own text for a refusal, not that of the address.
- **Where the browser allows none**, on `http` with another name than `localhost`, the button is disabled and the page
  says why (`canSignIn()`): PKCE needs `crypto.subtle`.
- **"Sign out"** leaves the open game, forgets the tokens and sends a form to the provider, which ends its session too. A
  form, as a link would put the ID token into an address.

The tokens are in `sessionStorage`, so each tab signs in by itself, without a password while the provider's session lasts.

## Renewing the token

- **Before it runs out**, after three quarters of its life if the provider gave a refresh token, and before a request
  or a rejoin that finds it run out (`freshToken()`). All who need a new one at the same time share one renewal
  (`renew()`).
- **When the server refuses it** (`login_required`), once: for a request in [Api.js](../../../frontend/src/Api.js), and for a
  connection in `handleLoginRefused()`.
- **Without a refresh token** the login ends once a request needs a token and the last one has run out, or is refused.
- **An open connection** is not touched when a token runs out.
- **If the provider refuses**, as after the end of its session, the login has ended (`endLogin()`). On the game page the
  error of the rejoin, the settings or the bots then has "Sign in", which leads back to the same address and so into the
  world. After 60 s [the way back](react-app.md#the-way-back) joins it again.
- **If the provider cannot be reached**, or the server answers `login_unavailable`, the login goes on. The game tries again
  on a new connection after 2, 4, 8, 16 and then every 30 s (`LOGIN_RETRY_DELAYS_MS`, `retryLogin()`).

`GameModule.js` is no module of the React app, so it takes `freshToken()`, `renew()` and `endLogin()` from
`window.gameLogin`, which is there only with login.
