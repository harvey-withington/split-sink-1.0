import { defineConfig } from '@playwright/test'

// The window of the real app; scripts/e2e.mjs builds it. No browser of
// Playwright's own is used, so none has to be installed.
export default defineConfig({
  testDir: 'window',
  outputDir: '../build/e2e/results',
  timeout: 60_000,
  use: { actionTimeout: 10_000 },
  expect: { timeout: 15_000 },
  workers: 2,
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: 'list',
})
