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
export type Status = 'idle' | 'queued' | 'syncing' | 'synced' | 'willRetry' | 'asking' | 'failed'
export type ProblemCode =
  | 'projectMissing'
  | 'projectGone'
  | 'projectMoved'
  | 'newerVersion'
  | 'copied'
  | 'folderMissing'
  | 'signIn'
  | 'noGoogleClient'
  | 'offline'
  | 'ignoreBlock'
  | 'pushBehind'
  | 'noIdentity'
  | 'notInDrive'
  | 'noDriveFolder'
  /** A drive or share isn't connected. */
  | 'placeGone'
  /** An account's recipe is missing or has changed. */
  | 'recipe'
  | 'other'

export interface Problem {
  code: ProblemCode
  detail: string
}

/** One side of a file; its time is Go's zero time if it was deleted there. */
export interface Version {
  time: string
  size: number
}

/** A file that changed on this PC and somewhere else since the last sync. */
export interface Conflict {
  path: string
  here: Version
  there: Version
}

/** The user's answer to a conflict. */
export type Keep = 'here' | 'there' | 'both'

export interface Folder {
  path: string
  to: Destination
  account: string
  status: Status
  progress: Progress
  inUse: string[]
  /** Changed here and in the account it goes to. */
  conflicts: Conflict[]
  /** The side where every file is gone, if the user has to say what next. */
  emptied: '' | 'here' | 'there'
  problem: Problem | null
  tracked: number
}

export interface Project {
  root: string
  name: string
  status: Status
  /** The program that asked for the last sync, or '' for the user. */
  startedBy: string
  lastSync: string
  folders: Folder[]
  problems: Problem[]
  /** Where the files without a destination of their own go. */
  git: '' | 'missing' | 'none' | 'local' | 'online'
  /** Changed here and in git's online copy. */
  conflicts: Conflict[]
  /** Left out of git, as git hosts refuse them. */
  tooLarge: string[]
}

export type Feature = 'explorerMenu' | 'startWithWindows'

export interface Request {
  id: number
  kind: 'syncTo' | 'project' | 'add' | 'notProject' | 'copied' | 'problem'
  path: string
  detail: string
}

export interface AppState {
  version: string
  googleReady: boolean
  googleBuiltIn: boolean
  googleProblem: string
  googleClientPath: string
  accounts: Account[]
  projects: Project[]
  paused: boolean
  features: Record<Feature, boolean>
  request: Request | null
  /** For the user to accept or dismiss, by project root. */
  suggestions: Record<string, Suggestion[]>
  aiAccess: boolean
  /** The program that AI tools start; '' if it is missing. */
  commandLine: string
}

/** Somewhere that folders can go. */
export interface Account {
  /** The nickname. */
  name: string
  /** The id of the recipe it was connected with; 'google' for Google Drive. */
  recipe: string
  /** The service in words. */
  service: string
  /** Which kind of that service, such as Cloudflare for S3; '' if there is only one. */
  variant: string
  /** The folder, server or bucket; '' for Google Drive. */
  where: string
}

/** A service that Split Sink supports, and what the newest report about it says. */
export interface Service {
  id: string
  variant: string
  name: string
  status: 'untested' | 'works' | 'issues'
  /** Of the newest report, such as 2026-12-31, or ''. */
  date: string
}

/** Whether VS Code has the extension that came with the app, as it is there. */
export type VSCodeStatus = 'notBundled' | 'noVSCode' | 'missing' | 'older' | 'current'

/** Something to ask for a new account. */
export interface Question {
  option: string
  label: string
  hint: string
  kind: '' | 'secret' | 'folder' | 'choice' | 'check'
  default: string
  optional: boolean
  choices: string[] | null
}

/** How to connect to a service. */
export interface Recipe {
  id: string
  name: string
  about: string
  backend: string
  options: Record<string, string> | null
  ask: Question[] | null
  /** It came with the app. Others need the user's approval. */
  builtIn: boolean
  approved: boolean
  hash: string
  file: string
  /** Why it can't be used, or ''. */
  problem: string
}

export interface RecipeList {
  recipes: Recipe[]
  /** Where the user puts recipes from others. */
  folder: string
}

/** Something to ask for a new project. */
export interface TemplateQuestion {
  name: string
  label: string
  placeholder: string
  default: string
  /** It is for the name of a file or folder. */
  required: boolean
}

/** A Folder Templates template. */
export interface Template {
  name: string
  description: string
  questions: TemplateQuestion[]
  /** Where it says its projects go. */
  parent: string
}

/** What a template would make. */
export interface TemplatePlan {
  folder: string
  /** The folder that is synced: `folder`, or a version's folder in it. */
  project: string
  files: number
  accounts: string[]
  exists: boolean
  /** Accounts that this PC doesn't have. */
  missing: string[]
}

/** A destination for a folder, with the reason. */
export interface Suggestion {
  path: string
  to: Destination
  /** '' when there is none yet. */
  account: string
  why: 'tooLarge' | 'media' | 'madeAgain' | 'program'
  images: number
  videos: number
  sounds: number
  files: number
  large: number
  bytes: number
  /** The program that suggested it, and why in its words. */
  by: string
  reason: string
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
  /** An empty folder, not a file. */
  folder: boolean
}

/** Where a new repository on GitHub would go; account is '' if cancelled. */
export interface GitHubOffer {
  account: string
  name: string
}

/** What the next sync would save in git. */
export interface Changes {
  gitMissing: boolean
  repo: boolean
  /** The address of the online copy, or ''. */
  online: string
  /** That is only another folder on this PC. */
  onThisPC: boolean
  files: Change[]
}

/** The bound Go methods. Each rejects with the Go error text. */
export interface AppBindings {
  State(): Promise<AppState>
  Connect(nickname: string): Promise<void>
  CancelConnect(): Promise<void>
  Recipes(): Promise<RecipeList>
  ApproveRecipe(id: string, hash: string): Promise<void>
  ConnectPlace(nickname: string, recipe: string, answers: Record<string, string>): Promise<void>
  Disconnect(nickname: string): Promise<void>
  VSCode(): Promise<VSCodeStatus>
  /** Installs or updates the extension. */
  InstallVSCode(): Promise<VSCodeStatus>
  Services(): Promise<Service[]>
  /** The same, with the newest reports from GitHub. */
  RefreshServices(): Promise<Service[]>
  /** Opens a form on GitHub to say whether a service works. */
  ReportService(id: string, variant: string, works: boolean): Promise<void>
  SetFeature(feature: Feature, on: boolean): Promise<void>
  GetGitIdentity(): Promise<GitIdentity>
  SetGitIdentity(name: string, email: string): Promise<void>
  DownloadGit(): Promise<void>
  PickFolder(title: string, dir: string): Promise<string>
  ShowInExplorer(path: string): Promise<void>
  CopyText(text: string): Promise<void>
  AddProject(folder: string): Promise<string>
  /** What to ask for the template in this folder; null if it isn't one. */
  Template(folder: string): Promise<Template | null>
  PlanTemplate(folder: string, parent: string, answers: Record<string, string>): Promise<TemplatePlan>
  /** `accounts` are the ones to use in place of others. */
  AddFromTemplate(
    folder: string,
    parent: string,
    answers: Record<string, string>,
    accounts: Record<string, string>,
  ): Promise<string>
  /** Notices that a project was moved or decoupled, or is back. */
  Recheck(root: string): Promise<void>
  /** Puts back the project file that is gone, as it last was. */
  Repair(root: string): Promise<void>
  Subfolders(root: string, path: string): Promise<Subfolder[]>
  Inspect(folder: string, root: string): Promise<FolderInfo>
  Route(choice: Choice): Promise<void>
  MakeRepo(root: string): Promise<void>
  OfferGitHub(root: string): Promise<GitHubOffer>
  CreateOnGitHub(root: string, name: string, isPrivate: boolean): Promise<void>
  ConnectOnline(root: string, address: string): Promise<void>
  CancelOnline(): Promise<void>
  MoveFolder(root: string, path: string, folder: string): Promise<void>
  StopTracking(root: string, path: string): Promise<void>
  /** Settles conflicts in a folder, or in git with ''. */
  Resolve(root: string, folder: string, paths: string[], choice: Keep): Promise<void>
  Settle(root: string, folder: string, answer: 'restore' | 'delete'): Promise<void>
  /** Where CloneProject would put the project; '' if it couldn't. */
  CloneFolder(address: string, folder: string): Promise<string>
  CloneProject(address: string, folder: string): Promise<string>
  CancelClone(): Promise<void>
  Separate(root: string): Promise<void>
  Sync(root: string, note: string): Promise<void>
  SyncAll(): Promise<void>
  /** Looks for folders that could go somewhere else, and returns how many there are. */
  Suggest(root: string): Promise<number>
  Accept(root: string, chosen: Suggestion[]): Promise<void>
  /** Drops the suggestions for these folders, or all of them with none. */
  Dismiss(root: string, paths: string[]): Promise<void>
  SetAIAccess(on: boolean): Promise<void>
  SetPaused(paused: boolean): Promise<void>
  Forget(root: string): Promise<void>
  Changes(root: string): Promise<Changes>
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
