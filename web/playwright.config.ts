import { defineConfig, devices } from '@playwright/test';

const sitio = process.env.HILO_SITIO;
export default defineConfig({
  testDir: '.',
  testMatch: 'pagina.spec.ts',
  timeout: 45_000,
  expect: { timeout: 15_000 },
  fullyParallel: true,
  workers: process.env.CI ? 2 : 3,
  reporter: 'list',
  use: { baseURL: sitio ?? 'http://127.0.0.1:4358/' },
  webServer: sitio ? undefined : { command: 'npx http-server dist -a 127.0.0.1 -p 4358 -c-1 -s', url: 'http://127.0.0.1:4358/' },
  projects: [
    { name: 'chrome', use: { ...devices['Desktop Chrome'], channel: process.env.CI ? undefined : 'chrome' } },
    { name: 'firefox', use: devices['Desktop Firefox'] },
    { name: 'iphone', use: devices['iPhone 15'] },
  ],
});
