// Tries the real app, as a user has it: against servers on this PC and a network
// that fails (app/e2e/*_test.go), and in its window (app/e2e/window).
//
//   npm run e2e [-- --only servers|window] [--skip-build]
//
// Windows appear briefly. A Split Sink that is already running is left alone.
import { execFileSync, spawn } from 'node:child_process'
import { chmodSync, copyFileSync, cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const { values: options } = parseArgs({ options: { only: { type: 'string' }, 'skip-build': { type: 'boolean', default: false } } })
if (options.only && !['servers', 'window'].includes(options.only)) throw new Error('--only is servers or window')
const app = fileURLToPath(new URL('../app', import.meta.url))
const out = join(app, 'build', 'e2e')
const run = (program, args, cwd = app, more = {}) => execFileSync(program, args, { cwd, stdio: 'inherit', ...more })

if (!options['skip-build']) {
  mkdirSync(out, { recursive: true })
  run('npm', ['run', 'build'], join(app, 'frontend'), { shell: true })
  run('go', ['build', `-modfile=${openToPlaywright()}`, '-tags', 'desktop,production', '-ldflags', '-H windowsgui', '-o', join(out, 'SplitSink.exe'), '.'])
  run('go', ['build', '-o', join(out, 'split-sink.exe'), './cmd/split-sink'])
}

const env = { ...process.env, SPLITSINK_E2E: out }
const parts = {
  servers: () => start('go', ['test', '-count=1', '-timeout', '15m', './e2e'], app),
  window: () => start('npx', ['playwright', 'test'], join(app, 'e2e'), true),
}
const codes = await Promise.all(Object.keys(parts).filter((name) => !options.only || name === options.only).map((name) => parts[name]()))
process.exitCode = Math.max(...codes)

function start(program, args, cwd, shell = false) {
  return new Promise((done, fail) => {
    const child = spawn(program, args, { cwd, env, shell, stdio: 'inherit' })
    child.once('error', fail)
    child.once('exit', (code) => done(code ?? 1))
  })
}

/**
 * Playwright reaches the window through the browser in it, which has to be started
 * with an argument for that. Only this build takes one, with a changed copy of one
 * module: the app itself has nothing for it. WebView2's own environment variable
 * isn't enough, as the runners of GitHub showed. Returns the go.mod that uses the copy.
 */
function openToPlaywright() {
  const name = 'github.com/wailsapp/go-webview2'
  const from = execFileSync('go', ['list', '-m', '-f', '{{.Dir}}', name], { cwd: app, encoding: 'utf8' }).trim()
  const copy = join(out, 'go-webview2')
  rmSync(copy, { recursive: true, force: true })
  cpSync(from, copy, { recursive: true })
  const file = join(copy, 'pkg', 'edge', 'chromium.go')
  const line = 'strings.Join(e.AdditionalBrowserArgs, " ")'
  const code = readFileSync(file, 'utf8')
  if (!code.includes(line) || !code.includes('\t"os"\n')) throw new Error(`${name} has changed; look again at how it starts the browser`)
  chmodSync(file, 0o666) // Go's own copies are read-only
  writeFileSync(file, code.replace(line, `${line} + " " + os.Getenv("SPLITSINK_E2E_BROWSER")`))
  const mod = join(out, 'e2e.mod')
  writeFileSync(mod, `${readFileSync(join(app, 'go.mod'), 'utf8')}\nreplace ${name} => ${JSON.stringify(copy)}\n`)
  copyFileSync(join(app, 'go.sum'), join(out, 'e2e.sum'))
  return mod
}
