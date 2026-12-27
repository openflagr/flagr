/**
 * Playwright globalTeardown: tell e2e-server.mjs to clean up and exit.
 * Playwright hard-kills it on Windows, which would leave the temp database behind.
 */
export const STOP_PATH = '/__e2e/stop'
const STOP_TIMEOUT_MS = 10_000

export default async function stopE2eServer() {
  const baseURL = process.env.E2E_BASE_URL
  if (!baseURL) return
  // Always rejects: the server exits, after its cleanup, instead of responding.
  await fetch(baseURL + STOP_PATH, { method: 'POST', signal: AbortSignal.timeout(STOP_TIMEOUT_MS) }).catch(() => {})
}
