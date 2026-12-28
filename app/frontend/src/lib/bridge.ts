// Typed access to the Go service (window.go.main.App) and the Wails runtime.
// Declared by hand, not imported from the generated wailsjs/ folder, so the
// frontend type-checks and tests without running Wails. Mirrors app/app*.go.

export interface Progress {
  bytes: number
  totalBytes: number
  files: number
  totalFiles: number
}

export type Destination = 'cloud' | 'git' | 'nowhere'
export type Status = 'idle' | 'queued' | 'syncing' | 'synced' | 'willRetry' | 'failed' | 'downloading' | 'downloaded'
export type ProblemCode =
  | 'projectMissing'
  | 'newerVersion'
  | 'copied'
  | 'folderMissing'
  | 'signIn'
  | 'noGoogleClient'
  | 'offline'
  | 'ignoreBlock'
  | 'pushBehind'
  | 'newerInDrive'
  | 'notInDrive'
  | 'noDriveFolder'
  | 'other'

export interface Problem {
  code: ProblemCode
  detail: string
}

export interface Folder {
  path: string
  to: Destination
  account: string
  status: Status
  progress: Progress
  inUse: string[]
  /** Not uploaded, as Drive has newer ones. */
  newer: string[]
  /** Left alone by a download, as Drive has other versions. */
  differs: string[]
  /** The project file says where it is in Drive. */
  inDrive: boolean
  problem: Problem | null
  tracked: number
}

export interface Project {
  root: string
  name: string
  status: Status
  lastSync: string
  folders: Folder[]
  problems: Problem[]
}

export type Feature = 'explorerMenu' | 'startWithWindows'

export interface Request {
  id: number
  kind: 'syncTo' | 'project' | 'saveVersion' | 'notProject' | 'copied' | 'problem'
  path: string
  detail: string
}

export interface AppState {
  version: string
  googleReady: boolean
  googleBuiltIn: boolean
  googleProblem: string
  googleClientPath: string
  accounts: string[]
  projects: Project[]
  paused: boolean
  features: Record<Feature, boolean>
  request: Request | null
}

export interface Subfolder {
  path: string
  name: string
  hasFolders: boolean
}

export interface GitIdentity {
  gitMissing: boolean
  name: string
  email: string
}

export interface FileSize {
  path: string
  size: number
}

export interface FolderInfo {
  folder: string
  root: string
  isProject: boolean
  parents: string[]
  path: string
  to: Destination
  account: string
  copyOf: string
  gitMissing: boolean
  repo: boolean
  tracked: number
  files: number
  bytes: number
  large: FileSize[]
}

export interface Choice {
  root: string
  path: string
  to: Destination
  account: string
  makeRepo: boolean
  stopTracking: boolean
  sync: boolean
}

export interface Change extends FileSize {
  kind: 'added' | 'modified' | 'deleted'
}

export interface Version {
  gitMissing: boolean
  repo: boolean
  remote: boolean
  changes: Change[]
}

export interface SaveResult {
  needsIdentity: boolean
  pushProblem: string
  driveUnnamed: boolean
}

/** Files are on their way, one way or the other. */
export const isBusy = (status: Status) => status === 'syncing' || status === 'downloading'

/** The bound Go methods. Each rejects with the Go error text. */
export interface AppBindings {
  State(): Promise<AppState>
  Connect(nickname: string): Promise<void>
  CancelConnect(): Promise<void>
  Disconnect(nickname: string): Promise<void>
  SetFeature(feature: Feature, on: boolean): Promise<void>
  GetGitIdentity(): Promise<GitIdentity>
  SetGitIdentity(name: string, email: string): Promise<void>
  DownloadGit(): Promise<void>
  PickFolder(title: string, dir: string): Promise<string>
  ShowInExplorer(path: string): Promise<void>
  CopyText(text: string): Promise<void>
  AddProject(folder: string): Promise<string>
  Subfolders(root: string, path: string): Promise<Subfolder[]>
  Inspect(folder: string, root: string): Promise<FolderInfo>
  Route(choice: Choice): Promise<void>
  MakeRepo(root: string): Promise<void>
  MoveFolder(root: string, path: string, folder: string): Promise<void>
  StopTracking(root: string, path: string): Promise<void>
  Download(root: string, path: string): Promise<void>
  UploadAnyway(root: string, path: string): Promise<void>
  /** Where CloneProject would put the project; '' if it couldn't. */
  CloneFolder(address: string, folder: string): Promise<string>
  CloneProject(address: string, folder: string): Promise<string>
  CancelClone(): Promise<void>
  Separate(root: string): Promise<void>
  Sync(root: string): Promise<void>
  SyncAll(): Promise<void>
  SetPaused(paused: boolean): Promise<void>
  Forget(root: string): Promise<void>
  Version(root: string): Promise<Version>
  SaveVersion(root: string, note: string): Promise<SaveResult>
}

export interface WailsRuntime {
  EventsOn(event: string, callback: (state: AppState) => void): () => void
  OnFileDrop?(callback: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void
  OnFileDropOff?(): void
  WindowSetSystemDefaultTheme?(): void
  WindowSetDarkTheme?(): void
  WindowSetLightTheme?(): void
}

declare global {
  interface Window {
    go?: { main?: { App?: AppBindings } }
    runtime?: WailsRuntime
  }
}

/** The Go service; throws if the page isn't running inside the app. */
export function app(): AppBindings {
  const bindings = window.go?.main?.App
  if (!bindings) throw new Error('Split Sink backend is not available')
  return bindings
}

/** Calls back on every state change until the returned function is called. */
export function onState(callback: (state: AppState) => void): () => void {
  return window.runtime?.EventsOn('state', callback) ?? (() => {})
}

/** Calls back with what is dropped on the window until the returned function is called. */
export function onFolderDrop(callback: (paths: string[]) => void): () => void {
  window.runtime?.OnFileDrop?.((_x, _y, paths) => callback(paths), false)
  return () => window.runtime?.OnFileDropOff?.()
}

/** Go errors arrive as plain strings. */
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}
