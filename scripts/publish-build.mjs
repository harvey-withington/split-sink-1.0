// Builds the setup file and keeps a copy on a server of your own, to install a
// test build from any PC. It is named after the branch, the date and a number,
// and only the newest few of each branch are kept:
//
//   main            split-sink-setup-2026-12-29-001.exe
//   feat/packages   split-sink-feat-packages-2026-12-29-001.exe
//   next            split-sink-next-2026-12-29-001.exe
//
// The branch next builds Split Sink Next, which installs beside the everyday app
// and shares nothing with it.
//
//   npm run publish-build -- [--skip-tests] [--keep 6]
//
// The server is reached over ssh and scp (OpenSSH, key auth, a cmd.exe shell on
// the far side). Its address stays out of the repo:
//   SPLITSINK_BUILD_HOST   host name
//   SPLITSINK_BUILD_USER   ssh user
//   SPLITSINK_BUILD_DIR    folder in that user's home (default installers\split-sink)
//
// The Google client is GOOGLE_CLIENT, as for a release, or else the app's own
// google-client.json on this PC. Prints one JSON line about the build.

import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const { values: options } = parseArgs({
  options: { 'skip-tests': { type: 'boolean', default: false }, keep: { type: 'string', default: '6' } },
})
const keep = Number(options.keep)
if (!Number.isInteger(keep) || keep < 1) fail('--keep needs a number of builds, 1 or more.')

const { SPLITSINK_BUILD_HOST: host, SPLITSINK_BUILD_USER: user } = process.env
if (!host || !user) fail('Set SPLITSINK_BUILD_HOST and SPLITSINK_BUILD_USER.')
const target = `${user}@${host}`
const dir = (process.env.SPLITSINK_BUILD_DIR || 'installers\\split-sink').replaceAll('/', '\\') // as cmd has it
const scpDir = dir.replaceAll('\\', '/')

const repo = fileURLToPath(new URL('../', import.meta.url))
const current = execFileSync('git', ['branch', '--show-current'], { cwd: repo, encoding: 'utf8' }).trim()
if (!current) fail('Check out a branch first: the build is named after it.')
const branch = current === 'main' ? '' : current.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
const prefix = `split-sink-${branch || 'setup'}`

const clientFile = join(process.env.APPDATA, 'SplitSink', 'google-client.json')
const client = process.env.GOOGLE_CLIENT || (existsSync(clientFile) && readFileSync(clientFile, 'utf8'))
if (!client) fail(`Set GOOGLE_CLIENT, or save the Google client as ${clientFile}.`)

const ssh = (command) => execFileSync('ssh', ['-o', 'BatchMode=yes', target, command], { encoding: 'utf8' })

// The builds of this branch that are there, oldest first. Without the brackets,
// cmd would list the folder only after making it.
const pattern = new RegExp(`^${prefix}-\\d{4}-\\d{2}-\\d{2}-(\\d{3,})\\.exe$`)
const numberOf = (name) => Number(name.match(pattern)[1])
const builds = ssh(`(if not exist ${dir} mkdir ${dir}) & dir /b ${dir} 2>nul & exit 0`)
  .split(/\r?\n/)
  .map((name) => name.trim())
  .filter((name) => pattern.test(name))
  .sort((a, b) => numberOf(a) - numberOf(b))

const build = (builds.length ? numberOf(builds.at(-1)) : 0) + 1
const now = new Date()
const date = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, '0')).join('-')
const name = `${prefix}-${date}-${String(build).padStart(3, '0')}.exe`

// Settings shows this version, so it is clear which build is installed.
const product = JSON.parse(readFileSync(join(repo, 'app', 'wails.json'), 'utf8')).info.productVersion
const version = `${product}+${branch || 'dev'}.${build}`
execFileSync(
  'pwsh',
  ['-NoProfile', '-File', join(repo, 'scripts', 'release.ps1'), ...(options['skip-tests'] ? ['-SkipTests'] : [])],
  { cwd: repo, stdio: 'inherit', env: { ...process.env, RELEASE_VERSION: version, GOOGLE_CLIENT: client, SPLITSINK_CHANNEL: branch === 'next' ? 'next' : 'main' } },
)

const dist = join(repo, 'dist')
const setup = join(dist, readdirSync(dist).find((file) => file.endsWith('-setup.exe')))
const data = readFileSync(setup)
const sha256 = createHash('sha256').update(data).digest('hex')
execFileSync('scp', ['-q', '-o', 'BatchMode=yes', setup, `${target}:${scpDir}/${name}`], { stdio: 'inherit' })
const there = ssh(`certutil -hashfile ${dir}\\${name} SHA256`).toLowerCase()
if (!there.includes(sha256)) fail(`${name} didn't arrive intact. Delete it and try again.`)

// The VS Code extension, for a build that it can talk to. Only the newest is kept.
execFileSync('npm', ['--workspace', 'vscode', 'run', 'package'], { cwd: repo, stdio: ['ignore', 2, 2], shell: true })
const extension = `${prefix}-vscode.vsix`
execFileSync('scp', ['-q', '-o', 'BatchMode=yes', join(dist, 'split-sink-vscode.vsix'), `${target}:${scpDir}/${extension}`], { stdio: 'inherit' })

const all = [...builds, name]
const removed = all.slice(0, -keep)
if (removed.length) ssh(removed.map((file) => `del /q ${dir}\\${file}`).join(' & '))
console.log(JSON.stringify({ build, name, version, bytes: data.length, sha256, path: `${scpDir}/${name}`, extension, removed }))

function fail(message) {
  console.error(message)
  process.exit(2)
}
