/**
 * Stop the processes that listen on the given TCP ports.
 * Usage: node scripts/kill-port.mjs 18000 8080
 */
import { spawnSync } from 'node:child_process'

// Returns null when the command is not installed.
function output(command, args) {
  const result = spawnSync(command, args, { encoding: 'utf8' })
  return result.error ? null : result.stdout
}

function listenersOnWindows(port) {
  const rows = (output('netstat', ['-ano']) ?? '').split('\n').map((line) => line.trim().split(/\s+/))
  // Match listeners by their empty foreign address, because netstat translates "LISTENING".
  return rows
    .filter(([, local, foreign]) => local?.endsWith(`:${port}`) && ['0.0.0.0:0', '[::]:0'].includes(foreign))
    .map((row) => row.at(-1))
}

function listenersOnUnix(port) {
  // Without LISTEN, lsof also returns clients, such as a browser with the page open.
  const pids = output('lsof', ['-nP', '-t', `-iTCP:${port}`, '-sTCP:LISTEN']) ?? output('fuser', [`${port}/tcp`])
  if (pids === null) throw new Error('kill-port: install lsof or fuser')
  return pids.match(/\d+/g) ?? []
}

const listeners = process.platform === 'win32' ? listenersOnWindows : listenersOnUnix

for (const port of process.argv.slice(2)) {
  for (const pid of new Set(listeners(port))) {
    try {
      process.kill(Number(pid))
      console.log(`Stopped PID ${pid} on port ${port}`)
    } catch (err) {
      console.error(`Could not stop PID ${pid} on port ${port}: ${err.message}`)
    }
  }
}
