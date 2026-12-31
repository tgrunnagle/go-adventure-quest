# Login

> **Covers**: Who may play: access tokens, accounts, what is checked where, and what happens when a token runs
> out or the login provider does not answer.
>
> **Code**: [`backend/pkg/login/`](../../../backend/pkg/login/),
> [`backend/pkg/engine/login.go`](../../../backend/pkg/engine/login.go),
> [`backend/pkg/engine/server/login.go`](../../../backend/pkg/engine/server/login.go),
> [`backend/main.go`](../../../backend/main.go), [`keycloak/quest-realm.json`](../../../keycloak/quest-realm.json)
>
> **Related**: [HTTP API](http-api.md), [WebSocket protocol](websocket.md), [SIEM events and client
> limits](siem-and-limits.md), [Login in the page](../frontend/login.md)

## Login

Players sign in with an OpenID Connect provider, and the server checks the tokens that it signs. The server never
sees a password, and has no list of players. Nothing in the code is specific to a provider;
[compose](#keycloak-in-compose) runs Keycloak.

- **Account**: who somebody is at the provider: the `sub` of its tokens, which never changes, with the
  `preferred_username` as its name (`engine.Account`).
- **Access token**: what the provider signs to say which account sends a request. It lives for minutes.
- **Player token**: what the server gives a player of a room at a create or a join. It says which player somebody
  is, and is no proof of an account.

## Settings

The server starts only with a login or with an explicit choice for none (`login.FromEnvironment()`):

| Variable | Meaning |
|---|---|
| `OIDC_ISSUER_URL` | The provider, exactly as its tokens name it in `iss`: an `https` URL, or `http` on `localhost` |
| `OIDC_AUDIENCE` | What `aud` of a token must hold, so that a token for another application of the provider does not count. Not the ID of the page's client: the server would then take ID tokens too |
| `OIDC_KEYS_URL` | Optional: where the provider's keys are, if the server reaches them at another address than the issuer's. Without it the server asks the provider's discovery document, which must name an `https` address if the issuer is one. It follows no redirect from `https` to `http` |
| `LOGIN_DISABLED` | `true` turns login off: everybody may play under any name. Not together with the others |

With login the server refuses to start with `TRAINING_STEP_API_ENABLED=true`: training has no login, and its rooms
have no limit.

## What is checked where

| Where | What |
|---|---|
| Every request under `/api/` (`requireLogin()`) | The access token in `Authorization: Bearer`. The player token comes in `X-Player-Token` only, never in the address |
| `RejoinGame` (`handleRejoinGame()`) | `accessToken` in the message, not in the address of the connection. Nothing changes before all of it is checked |
| Player tokens (`isProvenBy()`) | A player belongs to the account that joined as it. With the access token of another account, its player token is as wrong as any other, in every [zone](zones.md) of its world |
| `/health`, `/ws` itself, `/internal/` | Nothing. A connection that belongs to no player and to no [enemy controller](enemy-control.md) is closed after 10 s (`NOBODY_TIMEOUT`), and a message may have 64 KiB (`maxMessageBytes`) |

A token counts if its signature is by one of the provider's keys, `iss` and `aud` are right, and it has not run out.
The server keeps the keys, and asks for them again when a token names one that it does not know, at most every 10 s.

**The name** of a player is that of its account; a `playerName` in the request is ignored. An account without a name, or
with one over 64 characters, gets 403.

**The hero** of a player in a [world](worlds.md#whose-hero-it-is) belongs to its account, not to its name. Who is renamed
keeps it, and somebody new with an old name does not get it. Two accounts with one name can both play. An account
that has a connection in the world cannot join it again: 409. Only a hero from before login, which has no account yet, goes to
the first account with its name.

**The subject stays on the server:** it is in the database, and in no answer, update, event or line of the log.

**Answers:** without a good access token a request gets 401 with `reason` `login_required`, and 503 with
`login_unavailable` while the provider's keys cannot be had. `RejoinGameResponse` has the same `reason`. The
second says nothing about the token: a client tries again later.

## When a token runs out

- **An open connection goes on.** Its token is checked when it joins, and not again. The page needs a new token for its
  next request or rejoin.
- **An account that is blocked or deleted** at the provider plays on until its access token runs out, about 5 minutes with
  the realm of compose, and in an open connection until that ends.
- **Who has an account may play.** A provider with open registration lets everybody in.

## Keycloak in compose

`task compose` runs Keycloak with the realm `quest` of [`quest-realm.json`](../../../keycloak/quest-realm.json), which
is imported into an empty volume only. It has no user and no secret:

- **No registration.** The admin adds players on the admin page (see [the deployment
  guide](../../agents/deployment.md#login)).
- **The public client `quest-page`**, with the authorization code flow and PKCE. The address to return to is on
  `localhost`, with any port. Keycloak ignores the port only of a loopback address.
- **The audience `quest-server`** in access tokens, and not in ID tokens, so that an ID token is no login.
- **An access token lives for 5 minutes**, and too many wrong passwords lock an account for a while.

The browser reaches Keycloak at `localhost` and the port of the host, which is the issuer, and the game server at
`keycloak:8080` through `OIDC_KEYS_URL`. The issuer has the port, and that may change with each `task compose`: so
an account is known by its `sub` alone, and one server trusts one provider.

It runs in development mode, for one machine: its port is open to that machine only.
