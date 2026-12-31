# Build configuration

> **Covers**: The npm scripts, the path alias, the setup of the React tests, the environment config and the image.
>
> **Code**: [`frontend/package.json`](../../../frontend/package.json),
> [`frontend/craco.config.js`](../../../frontend/craco.config.js),
> [`frontend/src/setupTests.js`](../../../frontend/src/setupTests.js),
> [`frontend/scripts/`](../../../frontend/scripts/), [`frontend/Dockerfile`](../../../frontend/Dockerfile),
> [`frontend/nginx.conf`](../../../frontend/nginx.conf)
>
> **Related**: [Frontend overview, directory tree and quick reference](overview.md), [React
> application](react-app.md)

## Build Configuration

### Scripts (package.json)

```json
"prestart": "node scripts/generate-config.js",
"prebuild": "node scripts/generate-config.js",
"start": "cross-env PORT=4001 craco start",
"build": "craco build",
"test": "craco test"
```

`prestart` and `prebuild` write `public/config.js` before each start and build (see Environment
Config below). `test` is Create React App's Jest runner, which runs the [React tests](#react-tests); the game engine's unit tests in
`tests/` run with Node's own test runner instead (`task fe:test:unit`, `node --test tests/*.test.mjs`).

### Path Alias (craco.config.js)

`@/` -> `src/`:
```javascript
import Api from '@/Api';  // resolves to src/Api.js
```

The build takes it from `webpack.alias`, and Jest from its `moduleNameMapper`.

### React tests

`task fe:test:react` runs `npm test` once (`CI=true`), without watching: the files `src/**/*.test.js`, next to the modules they
test, with Jest 27, jsdom and Testing Library.

- **`moduleNameMapper`** in `craco.config.js` leads Jest to what it does not find. Jest 27 does not read the `exports` of a
  package, so `react-router/dom`, which `react-router-dom` imports, is mapped to its file in `node_modules`. An update of a package can
  move such a file: then the tests fail, and the build does not. `axios` is not mapped, as the tests replace
  `Api.js`, which imports it.
- **`src/setupTests.js`** runs before each test file. It adds the matchers of jest-dom, and `TextEncoder` and
  `TextDecoder`, which jsdom lacks and react-router needs.

### Environment Config

`scripts/generate-config.js` reads `.env` (and the environment) and writes `public/config.js`, for
example with both URLs set:

```javascript
window.APP_CONFIG = {
  "BACKEND_WS_URL": "ws://localhost:4000",
  "BACKEND_API_URL": "http://localhost:4000"
};
```

`OIDC_ISSUER_URL` and `OIDC_CLIENT_ID` turn [login](login.md#settings) on, and are left out without it.

The script has no defaults for the URLs: one that `.env` and the environment leave out is missing
from `config.js`. `Api.js` then falls back to `http://localhost:4000` for the API, and
`GameModule.js` (`defaultOptions()`) to `ws://localhost:4000` for the WebSocket.

`docker-compose.yaml` writes its own `config.js`.

### Image (Dockerfile)

`frontend/Dockerfile` has two stages. A `node:24-alpine` stage runs `npm ci` and `npm run build`, so
`prebuild` writes `config.js` from whatever `.env` is in the build context (`.dockerignore` leaves
out `.env.local` and the like, but not `.env`). An `nginx:alpine` stage serves the build on port
4001 as UID 101, with `nginx.conf`: unknown paths fall back to `index.html` (for `/game` and `/signed-in`), `.js`
files are `no-store` and `.png` files `no-cache`.

The baked `config.js` does not count in deployments: `docker-compose.yaml` mounts its own over it.
