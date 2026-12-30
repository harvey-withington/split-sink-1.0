import { execFile } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync } from 'node:fs'
import { dirname, join, win32 } from 'node:path'
import { promisify } from 'node:util'

// Finds the app on this PC. Everything here mirrors app/internal/instance.

type Environment = Record<string, string | undefined>

/** The everyday app first, and then the test build that installs beside it. */
const apps = [
  { key: 'SplitSink', title: 'Split Sink' },
  { key: 'SplitSinkNext', title: 'Split Sink Next' },
]

export interface Place {
  exe: string
  pipe: string
  /** It is from before the app could be asked anything. */
  tooOld: boolean
}

/** The pipe of the app that keeps its settings in dataDir. */
export function pipeOf(dataDir: string): string {
  const clean = win32.normalize(dataDir).replace(/(?<!:)\\$/, '')
  const id = createHash('sha256').update(clean.toLowerCase(), 'utf8').digest('hex').slice(0, 16)
  return `\\\\.\\pipe\\split-sink-${id}-control`
}

/** Where the app at exe keeps its settings. */
export function dataDirOf(exe: string, env: Environment = process.env): string {
  if (env.SPLITSINK_DATA_DIR) return env.SPLITSINK_DATA_DIR
  if (existsSync(join(dirname(exe), 'portable'))) return join(dirname(exe), 'data')
  const key = win32.basename(exe).toLowerCase() === 'splitsinknext.exe' ? 'SplitSinkNext' : 'SplitSink'
  return join(env.APPDATA ?? '', key)
}

async function installedIn(key: string): Promise<string> {
  const entry = `HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\${key}`
  try {
    const { stdout } = await promisify(execFile)('reg.exe', ['query', entry, '/v', 'InstallLocation'], { windowsHide: true })
    return /REG_SZ\s+(.+?)\s*$/m.exec(stdout)?.[1] ?? ''
  } catch {
    return '' // it isn't installed
  }
}

/** The apps on this PC, or only the one that the user's setting names. */
export async function findApps(setting: string, env: Environment = process.env): Promise<Place[]> {
  const found: string[] = []
  if (setting.trim()) {
    found.push(setting.trim())
  } else {
    for (const { key, title } of apps) {
      const folders = [await installedIn(key), join(env.LOCALAPPDATA ?? '', 'Programs', title)]
      const exe = folders.filter(Boolean).map((folder) => join(folder, `${key}.exe`)).find(existsSync)
      if (exe) found.push(exe)
    }
  }
  return found.filter(existsSync).map((exe) => ({
    exe,
    pipe: pipeOf(dataDirOf(exe, env)),
    tooOld: !existsSync(join(dirname(exe), 'split-sink.exe')), // it came with that
  }))
}
