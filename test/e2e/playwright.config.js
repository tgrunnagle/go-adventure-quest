import { availableParallelism } from 'node:os';
import { defineConfig, devices } from '@playwright/test';

// `task fe:test:e2e` sets this to the deployment that `task compose` made
const baseURL = process.env.ADVENTURE_QUEST_FRONTEND_URL;
if (!baseURL) {
  throw new Error('Set ADVENTURE_QUEST_FRONTEND_URL to the frontend to test, or run `task fe:test:e2e`.');
}

// The tests play in real time, each in pages that draw all the time. With 16 at once the pages stood still for up to 0.4 s on a
// machine with 32 cores, in which a hero walks 70 px too far, and with 8 for 0.03 s. Else half of the cores, as Playwright has it
const MAX_WORKERS = 8;

export default defineConfig({
  testDir: '.',
  // They need a deployment with login (see login/playwright.config.js)
  testIgnore: 'login/**',
  workers: Math.min(MAX_WORKERS, Math.max(1, Math.floor(availableParallelism() / 2))),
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
