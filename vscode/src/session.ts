import { existsSync } from 'node:fs'
import { dirname, join } from 'node:path'
import type { Account, Project } from '../../app/frontend/src/lib/bridge'
import { AppError, Connection } from './client'
import type { Place } from './locate'

// What this window's folders have to do with Split Sink, kept up to date.

/** What the app tells other programs. */
export interface ClientState {
  version: string
  paused: boolean
  accounts: Pick<Account, 'name' | 'service'>[]
  projects: Project[]
}

export type Now =
  /** The app isn't on this PC. */
  | 'missing'
  | 'stopped'
  /** The app is too old or too new. */
  | 'refused'
  | 'noFolder'
  /** The folder is in no project. */
  | 'none'
  /** It is a project, and this PC doesn't sync it yet. */
  | 'unlisted'
  /** The everyday app syncs it, and the one that runs is a test build. */
  | 'elsewhere'
  | 'project'

interface Found {
  root: string
  listed: boolean
  elsewhere?: boolean
}

/** Looks for a project file from folder upwards, without the app. */
function isInProject(folder: string): boolean {
  for (let at = folder; ; at = dirname(at)) {
    if (existsSync(join(at, '.split-sink', 'project.json'))) return true
    if (dirname(at) === at) return false
  }
}

export class Session {
  now: Now = 'missing'
  /** The app that has this window's project, or else the first one. */
  app: Place | undefined
  state: ClientState | undefined
  /** This window's projects that are on the app's list. */
  projects: Project[] = []
  /** Whether a folder here is in a project, also when the app isn't running. */
  inProject = false

  private connection: Connection | undefined
  private roots: string[] = []
  private folders: string[] = []
  private looking: Promise<void> | undefined
  private again = false
  private closed = false
  /** Whether the app's list had one of the folders, at the last update. */
  private wasListed = false

  constructor(
    /** The name of this editor, for the app to show. */
    private readonly name: string,
    private readonly find: () => Promise<Place[]>,
    private readonly onchange: () => void,
  ) {}

  /** Says which folders are open, and looks at them. */
  open(folders: string[]): Promise<void> {
    this.folders = folders
    return this.look()
  }

  close(): void {
    this.closed = true
    this.connection?.close()
  }

  /** Looks again: at whether the app runs, and what it says about the folders. */
  look(): Promise<void> {
    this.again = true
    this.looking ??= this.lookWhileAsked().finally(() => {
      this.looking = undefined
    })
    return this.looking
  }

  private async lookWhileAsked(): Promise<void> {
    while (this.again && !this.closed) {
      this.again = false
      await this.lookOnce()
    }
  }

  private async lookOnce(): Promise<void> {
    const { folders } = this
    this.inProject = folders.some(isInProject)
    if (this.connection && (await this.ask(this.connection, folders).catch(() => undefined)) === 'project') return this.update()
    const old = this.connection
    this.connection = undefined // so that its end isn't news
    old?.close()
    this.state = undefined

    const found = await this.find()
    const places = found.filter((place) => !place.tooOld)
    this.app = places[0]
    this.roots = []
    this.now = this.app ? 'stopped' : found.length > 0 ? 'refused' : 'missing'
    for (const place of places) {
      const connection = await Connection.open(place.pipe, this.name).catch((err: unknown) => {
        if (err instanceof AppError && err.reason === 'protocol') this.now = 'refused'
        return undefined
      })
      if (!connection) continue
      if (this.closed) return connection.close()
      const listed = await this.ask(connection, folders).catch(() => undefined)
      // The first one that runs, unless another has the project.
      if (!listed || (this.connection && listed !== 'project')) {
        connection.close()
        continue
      }
      this.connection?.close()
      this.connection = connection
      this.app = place
      if (listed === 'project') break
    }
    if (this.connection) {
      const connection = this.connection
      this.now = await this.ask(connection, folders)
      connection.onclose = () => {
        if (this.connection !== connection) return
        this.connection = undefined
        void this.look()
      }
      connection.onchanged = (state) => {
        this.state = state as ClientState
        this.update()
      }
      this.state = await connection.call<ClientState>('state')
      connection.watch()
    }
    this.update()
  }

  private async ask(connection: Connection, folders: string[]): Promise<Now> {
    const found = await Promise.all(folders.map((folder) => connection.call<Found>('find', { folder })))
    const listed = found.filter((one) => one.listed).map((one) => one.root)
    this.roots = [...new Set(listed)]
    if (folders.length === 0) this.now = 'noFolder'
    else if (listed.length > 0) this.now = 'project'
    else if (found.some((one) => one.elsewhere)) this.now = 'elsewhere'
    else this.now = found.some((one) => one.root) ? 'unlisted' : 'none'
    return this.now
  }

  private update(): void {
    if (this.closed) return
    const known = this.state?.projects ?? []
    this.projects = known.filter((project) => this.roots.includes(project.root))
    // It was taken off the list, or put on it, in the app.
    const isListed = (folder: string) => known.some(({ root }) => `${folder}\\`.toLowerCase().startsWith(`${root}\\`.toLowerCase()))
    const listed = this.folders.some(isListed)
    if (this.state && listed !== this.wasListed) void this.look()
    this.wasListed = listed
    this.onchange()
  }

  /** Asks the app something. It has to be running. */
  call<Result>(method: string, params: object = {}): Promise<Result> {
    if (!this.connection) return Promise.reject(new AppError("Split Sink isn't running.", 'gone'))
    return this.connection.call<Result>(method, params)
  }
}
