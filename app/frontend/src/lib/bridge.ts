// Typed access to the Go service (window.go.main.App) and the Wails runtime.
// Declared by hand, not imported from the generated wailsjs/ folder, so the
// frontend type-checks and tests without running Wails. Mirrors app/app.go.

export type LaunchAction = 'open' | 'tray' | 'sync-to' | 'sync-now'

export interface Launch {
  id: number
  action: LaunchAction
  path: string
  time: string
}

export interface Progress {
  bytes: number
  totalBytes: number
  files: number
  totalFiles: number
}

export interface Upload {
  folder: string
  account: string
  remotePath: string
  status: 'running' | 'done' | 'failed' | 'cancelled'
  error: string
  progress: Progress
}

export interface AppState {
  googleReady: boolean
  googleProblem: string
  googleClientPath: string
  accounts: string[]
  launches: Launch[]
  upload: Upload | null
}

/** The bound Go methods. Each rejects with the Go error text. */
export interface AppBindings {
  State(): Promise<AppState>
  Connect(nickname: string): Promise<void>
  CancelConnect(): Promise<void>
  Disconnect(nickname: string): Promise<void>
  PickFolder(title: string): Promise<string>
  OpenDataFolder(): Promise<void>
  StartUpload(account: string, folder: string): Promise<void>
  CancelUpload(): Promise<void>
}

export interface WailsRuntime {
  EventsOn(event: string, callback: (state: AppState) => void): () => void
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

/** Go errors arrive as plain strings. */
export function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}
