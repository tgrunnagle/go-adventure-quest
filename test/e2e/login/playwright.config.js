import config from '../playwright.config.js';

// `task fe:test:e2e:login` runs these tests against a deployment with login. They change its Keycloak, so they run one
// after another. A run empties its output directory, so this one has its own
export default { ...config, testDir: '.', testIgnore: undefined, outputDir: '../test-results-login', workers: 1, timeout: 60_000 };
