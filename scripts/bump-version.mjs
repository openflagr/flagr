/**
 * Bump the Flagr version in swagger/index.yaml and the UI package manifests.
 * Usage: node scripts/bump-version.mjs 1.3.0
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'

const SEMVER_RE = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/
const VERSION_LINE_RE = /^([ \t]+version:[ \t]*)(\S+)([ \t]*)$/

const rawVersion = process.argv[2] ?? ''
const nextVersion = rawVersion.replace(/^v/, '')

if (!SEMVER_RE.test(nextVersion)) {
  console.error(`Invalid or missing version "${rawVersion}". Expected semver (e.g. 1.3.0).`)
  process.exit(1)
}

const repoRoot = resolve(import.meta.dirname, '..')

function updateSwagger(filePath) {
  const original = readFileSync(filePath, 'utf8')
  const eol = original.includes('\r\n') ? '\r\n' : '\n'
  const lines = original.split(/\r?\n/)

  let inInfo = false
  let previous = null
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (!inInfo) {
      if (line === 'info:') inInfo = true
      continue
    }
    if (line.length > 0 && !line.startsWith(' ') && !line.startsWith('\t')) {
      break
    }
    const match = line.match(VERSION_LINE_RE)
    if (match) {
      previous = match[2]
      lines[i] = `${match[1]}${nextVersion}${match[3]}`
      break
    }
  }

  if (previous === null) {
    throw new Error(`Could not find info.version in ${filePath}`)
  }
  writeFileSync(filePath, lines.join(eol), 'utf8')
  return previous
}

function updateJsonVersion(filePath, { updateRootPackage = false } = {}) {
  const original = readFileSync(filePath, 'utf8')
  const eol = original.includes('\r\n') ? '\r\n' : '\n'
  const indentMatch = original.match(/\r?\n([ \t]+)"/)
  const indent = indentMatch ? indentMatch[1] : '    '
  const trailingNewline = original.endsWith('\n') ? eol : ''

  const parsed = JSON.parse(original)
  parsed.version = nextVersion
  if (updateRootPackage && parsed.packages?.['']) {
    parsed.packages[''].version = nextVersion
  }

  let serialized = JSON.stringify(parsed, null, indent)
  if (eol === '\r\n') {
    serialized = serialized.replace(/\n/g, '\r\n')
  }
  writeFileSync(filePath, serialized + trailingNewline, 'utf8')
}

const swaggerPath = resolve(repoRoot, 'swagger/index.yaml')
const uiPkgPath = resolve(repoRoot, 'browser/flagr-ui/package.json')
const uiLockPath = resolve(repoRoot, 'browser/flagr-ui/package-lock.json')

const previousVersion = updateSwagger(swaggerPath)
updateJsonVersion(uiPkgPath)
updateJsonVersion(uiLockPath, { updateRootPackage: true })

console.log(`Bumped version: ${previousVersion} -> ${nextVersion}`)
console.log('Updated:')
console.log('  - swagger/index.yaml')
console.log('  - browser/flagr-ui/package.json')
console.log('  - browser/flagr-ui/package-lock.json')
