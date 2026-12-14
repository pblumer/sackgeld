import { defineConfig, devices } from '@playwright/test';

// End-to-end tests run against a real server and a real PostgreSQL database
// (see server.sh). Passkeys use Chromium's virtual WebAuthn authenticator.
export default defineConfig({
  testDir: './specs',
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: 'http://localhost:8095',
    locale: 'de-CH',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'mobile', use: { ...devices['Pixel 7'], browserName: 'chromium' } },
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
  ],
  webServer: {
    command: './server.sh',
    url: 'http://localhost:8095/readyz',
    reuseExistingServer: false,
    timeout: 60_000,
  },
});
