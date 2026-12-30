// Tries the extension in the VS Code on this PC, with a built app, on a project and
// settings that are thrown away after:
//
//   node test/inside.mjs <the app's exe> [picture.png]
//
// The folder of the exe needs split-sink.exe too. No other VS Code window is touched.
import { execFileSync, spawn } from 'node:child_process'
import { mkdirSync, mkdtempSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const here = import.meta.dirname
const exe = resolve(process.argv[2])
const picture = process.argv[3] && resolve(process.argv[3])
const port = 9339
const temp = mkdtempSync(join(tmpdir(), 'split-sink-inside-'))
const project = join(temp, 'Harbour film')

for (const folder of ['script', 'footage/day 1', 'exports', 'audio']) mkdirSync(join(project, folder), { recursive: true })
writeFileSync(join(project, 'script', 'one.md'), 'one')
writeFileSync(join(project, 'exports', 'cut.mov'), 'cut')
mkdirSync(join(project, '.split-sink'))
writeFileSync(
  join(project, '.split-sink', 'project.json'),
  JSON.stringify({ version: 1, name: 'Harbour film', routes: [{ path: 'cache', to: 'nowhere' }] }),
)
const git = (...args) => execFileSync('git', args, { cwd: project, encoding: 'utf8' })
git('init', '-q', '-b', 'main')
git('config', 'user.name', 'T')
git('config', 'user.email', 't@example.com')
mkdirSync(join(temp, 'user', 'User'), { recursive: true })
writeFileSync(
  join(temp, 'user', 'User', 'settings.json'),
  JSON.stringify({ 'splitSink.app': exe, 'security.workspace.trust.enabled': false, 'workbench.startupEditor': 'none', 'telemetry.telemetryLevel': 'off', 'update.mode': 'none' }),
)

const env = { ...process.env, SPLITSINK_DATA_DIR: join(temp, 'data'), GIT_CEILING_DIRECTORIES: temp, SPLITSINK_PICTURE: picture ?? '' }
delete env.ELECTRON_RUN_AS_NODE
const code = execFileSync('where.exe', ['code.cmd'], { encoding: 'utf8' }).split(/\r?\n/)[0]
const editor = spawn(
  join(code, '..', '..', 'Code.exe'),
  [
    project, '--new-window', `--extensionDevelopmentPath=${join(here, '..')}`, `--extensionTestsPath=${join(here, 'inside.cjs')}`,
    `--user-data-dir=${join(temp, 'user')}`, `--extensions-dir=${join(temp, 'extensions')}`, '--disable-gpu', '--skip-welcome', '--skip-release-notes',
    ...(picture ? [`--remote-debugging-port=${port}`] : []),
  ],
  { env, stdio: 'inherit' },
)
const ended = new Promise((done) => editor.once('exit', done))
const limit = setTimeout(() => editor.kill(), 100_000)
if (picture) void takePicture().catch((err) => console.error(err))
process.exitCode = (await ended) ?? 1
clearTimeout(limit)
console.log(git('log', '--format=%s'))
console.log(process.exitCode === 0 ? 'All passed' : 'Failed')
execFileSync(exe, ['--quit'], { env })
for (let tries = 0; tries < 20; tries++) {
  try {
    rmSync(temp, { recursive: true, force: true })
    break
  } catch {
    await new Promise((done) => setTimeout(done, 500)) // its window takes a while to end
  }
}

/** Once the test has synced, through the editor's own debugging port. */
async function takePicture() {
  for (;;) {
    await new Promise((done) => setTimeout(done, 500))
    if (git('log', '--all', '--format=%s').includes('From the editor')) break
  }
  await new Promise((done) => setTimeout(done, 1500))
  console.log('taking the picture')
  const pages = await (await fetch(`http://127.0.0.1:${port}/json`)).json()
  const page = pages.find((one) => one.type === 'page' && one.url.includes('workbench'))
  const socket = new WebSocket(page.webSocketDebuggerUrl)
  await new Promise((done) => (socket.onopen = done))
  socket.send(JSON.stringify({ id: 1, method: 'Page.captureScreenshot' }))
  const { result } = JSON.parse(await new Promise((done) => (socket.onmessage = (event) => done(event.data))))
  socket.close()
  writeFileSync(`${picture}.part`, Buffer.from(result.data, 'base64'))
  renameSync(`${picture}.part`, picture)
}
