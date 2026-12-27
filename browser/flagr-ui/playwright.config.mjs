import { defineConfig, devices } from '@playwright/test'

const workers = Math.min(4, Math.max(1, Number(process.env.PW_WORKERS) || 4))

// Includes `make build` when the Flagr binary is missing.
const SERVER_START_TIMEOUT_MS = 180_000
const SERVER_STOP_TIMEOUT_MS = 10_000

/**
 * E2e isolation:
 * - Each run has its own Flagr API, Vite dev server, and SQLite database (scripts/e2e-server.mjs).
 * - Workers in a run share them; tests must use unique flag descriptions (Date.now()) and per-test cleanup.
 * - Playwright runs one test at a time per worker; module-level `let flag` in a spec file is not shared across workers.
 * - Do not rely on flags table sort order; open detail via /#/flags/:id when the test created the flag.
 */
export default defineConfig({
  testDir: 'e2e',
  timeout: 30000,
  retries: process.env.CI ? 1 : 0,
  fullyParallel: true,
  workers,
  use: {
    // Set by webServer.wait below, before the workers load this config.
    baseURL: process.env.E2E_BASE_URL,
    headless: true,
    ...devices['Desktop Chrome'],
  },
  globalTeardown: './scripts/e2e-stop.mjs',
  webServer: {
    command: 'node scripts/e2e-server.mjs',
    // Playwright exports the named groups as E2E_BASE_URL and API_URL (used by e2e/helpers.ts).
    wait: { stdout: /e2e-server ready ui=(?<e2e_base_url>\S+) api=(?<api_url>\S+)\s/ },
    timeout: SERVER_START_TIMEOUT_MS,
    gracefulShutdown: { signal: 'SIGTERM', timeout: SERVER_STOP_TIMEOUT_MS },
  },
})
