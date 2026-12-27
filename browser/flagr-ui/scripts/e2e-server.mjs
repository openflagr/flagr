/**
 * Playwright webServer entrypoint: a private Flagr API, Vite dev server, and temp database per run.
 *
 * Do not start the servers through a shell, make, or npm. On Windows, Git Bash re-parents what it
 * starts, so Playwright's `taskkill /T` misses it and then waits forever for its output pipes.
 */
import { execSync, spawn } from 'node:child_process'
import { existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { STOP_PATH } from './e2e-stop.mjs'

const UI_DIR = fileURLToPath(new URL('..', import.meta.url))
const ROOT_DIR = fileURLToPath(new URL('../../..', import.meta.url))
const FLAGR_BIN = join(ROOT_DIR, process.platform === 'win32' ? 'flagr.exe' : 'flagr')

const HOST = '127.0.0.1'
const ANY_FREE_PORT = 0
const STDERR_FD = 2
const LOG_TAIL_CHARS = 4000
const DELETE_ATTEMPTS = 20
const DELETE_RETRY_MS = 100

// Parallel workers share one SQLite file. Wait for the write lock, and take it at BEGIN: SQLite
// returns SQLITE_BUSY without waiting when a transaction upgrades from read to write.
const SQLITE_OPTIONS = '?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_txlock=immediate'

// Settings from the developer's shell or .env files must not change the test results.
for (const name of Object.keys(process.env)) {
  if (/^(FLAGR|VITE)_/.test(name)) delete process.env[name]
}

const log = (message) => console.error(`e2e-server: ${message}`)

let runDir
let backend

// Windows locks the database files for a moment after the backend is killed, and rmSync's own
// maxRetries does not cover the resulting EPERM.
function deleteRunDir() {
  const sleeper = new Int32Array(new SharedArrayBuffer(Int32Array.BYTES_PER_ELEMENT))
  for (let attempt = 1; attempt <= DELETE_ATTEMPTS; attempt++) {
    try {
      return rmSync(runDir, { recursive: true, force: true })
    } catch {
      Atomics.wait(sleeper, 0, 0, DELETE_RETRY_MS)
    }
  }
  log(`could not delete ${runDir}`)
}

// Synchronous, because Vite also calls process.exit() on SIGTERM and when stdin closes.
process.on('exit', () => {
  backend?.kill('SIGKILL')
  if (runDir) deleteRunDir()
})

function startBackend() {
  if (!existsSync(FLAGR_BIN)) {
    log('make build...')
    execSync('make build', { cwd: ROOT_DIR, stdio: ['ignore', STDERR_FD, STDERR_FD] })
  }
  runDir = mkdtempSync(join(tmpdir(), 'flagr-e2e-'))
  backend = spawn(FLAGR_BIN, ['--scheme', 'http', '--host', HOST, '--port', String(ANY_FREE_PORT)], {
    cwd: runDir,
    env: {
      ...process.env,
      FLAGR_DB_DBDRIVER: 'sqlite3',
      FLAGR_DB_DBCONNECTIONSTR: join(runDir, 'flagr.sqlite') + SQLITE_OPTIONS,
    },
    stdio: ['ignore', 'pipe', 'inherit'],
  })
  return new Promise((resolve, reject) => {
    // Flagr logs every SQL statement to stdout. Keep only the tail, for crash reports.
    let output = ''
    backend.stdout.setEncoding('utf8').on('data', (chunk) => {
      output = (output + chunk).slice(-LOG_TAIL_CHARS)
      const address = output.match(/Serving flagr at (http:\/\/[\d.]+:\d+)\D/)
      if (address) resolve(address[1])
    })
    backend.once('error', reject)
    backend.once('close', (code, signal) => {
      log(`flagr exited unexpectedly (${signal ?? code})\n${output}`)
      process.exit(1)
    })
  })
}

async function startFrontend(backendUrl) {
  const vite = await createServer({
    root: UI_DIR,
    envDir: false,
    configFile: join(UI_DIR, 'vite.config.mjs'),
    // `make run-ui` in the same worktree uses the default cache.
    cacheDir: join(UI_DIR, 'node_modules/.vite-e2e'),
    server: {
      host: HOST,
      port: ANY_FREE_PORT,
      watch: null, // Edits must not reload pages under test.
      proxy: { '/api/v1': { target: backendUrl, changeOrigin: true } },
    },
    plugins: [
      {
        name: 'e2e-stop',
        configureServer(server) {
          server.middlewares.use(STOP_PATH, (req, res, next) => {
            if (req.method !== 'POST') return next()
            process.exit(0)
          })
        },
      },
    ],
  })
  await vite.listen()
  return `http://${HOST}:${vite.httpServer.address().port}`
}

const quit = () => process.exit(0)
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(signal, quit)
// Playwright holds the other end of stdin, so this also fires if Playwright is killed.
process.stdin.on('end', quit).on('error', quit).resume()

try {
  const backendUrl = await startBackend()
  const frontendUrl = await startFrontend(backendUrl)
  console.log(`e2e-server ready ui=${frontendUrl} api=${backendUrl}/api/v1`)
} catch (err) {
  log(err.stack)
  process.exit(1)
}
