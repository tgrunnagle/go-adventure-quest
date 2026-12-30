import { defineConfig, devices } from '@playwright/test';

// `task fe:test:e2e` sets this to the deployment that `task compose` made
const baseURL = process.env.ADVENTURE_QUEST_FRONTEND_URL;
if (!baseURL) {
  throw new Error('Set ADVENTURE_QUEST_FRONTEND_URL to the frontend to test, or run `task fe:test:e2e`.');
}

export default defineConfig({
  testDir: '.',
  // They need a deployment with login (see login/playwright.config.js)
  testIgnore: 'login/**',
  timeout: 30_000,
  expect: { timeout: 10_000 },
  forbidOnly: Boolean(process.env.CI),
  // A flaky test should fail, so that it is fixed or removed
  retries: 0,
  reporter: 'list',
  use: {
    baseURL,
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});
