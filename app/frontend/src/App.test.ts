import { render, screen, waitFor, within } from '@testing-library/svelte'
import userEvent from '@testing-library/user-event'
import { tick } from 'svelte'
import App from './App.svelte'
import type { AppBindings, AppState, Folder, FolderInfo, Project, Request } from './lib/bridge'
import { formatBytes, formatTime } from './lib/format'
import { toasts } from './lib/ui.svelte'

const root = 'D:\\video'

const assets: Folder = {
  path: 'assets',
  to: 'cloud',
  account: 'personal',
  status: 'synced',
  progress: { bytes: 0, totalBytes: 0, files: 0, totalFiles: 0 },
  inUse: [],
  problem: null,
  tracked: 0,
}

const video: Project = {
  root,
  name: 'video',
  status: 'synced',
  lastSync: '0001-01-01T00:00:00Z',
  folders: [assets],
  problems: [],
}

const base: AppState = {
  googleReady: true,
  googleProblem: '',
  googleClientPath: 'C:\\data\\google-client.json',
  accounts: ['personal'],
  projects: [video],
  paused: false,
  features: { explorerMenu: false, startWithWindows: false },
  request: null,
}

const plain: FolderInfo = {
  folder: 'D:\\video\\assets',
  root,
  isProject: false,
  parents: [root, 'D:\\'],
  path: 'assets',
  to: 'git',
  account: '',
  copyOf: '',
  gitMissing: false,
  repo: false,
  tracked: 0,
  files: 42,
  bytes: 18 * 1024 ** 3,
  large: [],
}

const request = (kind: Request['kind'], path: string, detail = ''): Request => ({ id: 1, kind, path, detail })

let emit: (state: AppState) => void

function start(state: AppState, overrides: Partial<AppBindings> = {}): AppBindings {
  const done = () => vi.fn(async () => {})
  const bindings: AppBindings = {
    State: vi.fn(async () => state),
    Connect: done(),
    CancelConnect: done(),
    Disconnect: done(),
    SetFeature: done(),
    SetGitIdentity: done(),
    DownloadGit: done(),
    PickFolder: vi.fn(async () => ''),
    OpenDataFolder: done(),
    AddProject: vi.fn(async (folder: string) => folder),
    Subfolders: vi.fn(async () => ['assets', 'cache']),
    Inspect: vi.fn(async () => plain),
    Route: done(),
    MakeRepo: done(),
    MoveFolder: done(),
    StopTracking: done(),
    Separate: done(),
    Sync: done(),
    SyncAll: done(),
    SetPaused: done(),
    Forget: done(),
    Version: vi.fn(async () => ({ gitMissing: false, repo: true, remote: false, changes: [] })),
    SaveVersion: vi.fn(async () => ({ needsIdentity: false, pushProblem: '' })),
    ...overrides,
  }
  window.go = { main: { App: bindings } }
  window.runtime = {
    EventsOn: (_event, callback) => {
      emit = callback
      return () => {}
    },
  }
  render(App)
  return bindings
}

const button = (name: string | RegExp) => screen.findByRole('button', { name })

beforeAll(() => {
  // jsdom has <dialog>, but not this.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true
  }
})

beforeEach(() => {
  toasts.items = []
})

test('adding a project shows its folders, each with a destination', async () => {
  const bindings = start(base, { PickFolder: vi.fn(async () => root) })
  await userEvent.click(await button('Add a project…'))
  expect(bindings.AddProject).toHaveBeenCalledWith(root)
  expect(await screen.findByLabelText('Where assets goes')).toHaveValue('cloud:personal')
  const cache = await screen.findByLabelText('Where cache goes')
  expect(cache).toHaveValue('git')
  await userEvent.selectOptions(cache, 'nowhere')
  expect(bindings.Route).toHaveBeenCalledWith(expect.objectContaining({ root, path: 'cache', to: 'nowhere', sync: false }))
})

test('large files are only put in git after asking', async () => {
  const large = [{ path: 'assets/clip.mov', size: 200 * 1024 ** 2 }]
  const bindings = start({ ...base, request: request('project', root) }, { Inspect: vi.fn(async () => ({ ...plain, large })) })
  const assetsTo = await screen.findByLabelText('Where assets goes')
  await userEvent.selectOptions(assetsTo, 'git')
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Cancel' }))
  expect(bindings.Route).not.toHaveBeenCalled()
  await waitFor(() => expect(assetsTo).toHaveValue('cloud:personal'))
})

test('Sync to… routes a plain folder to Drive and shows its project', async () => {
  const bindings = start({ ...base, request: request('syncTo', plain.folder) })
  await userEvent.click(await screen.findByRole('radio', { name: 'Google Drive (personal)' }))
  expect(screen.getByText(/42 files, 18 GB, to Google Drive \(personal\)/)).toBeVisible()
  await userEvent.click(screen.getByRole('checkbox', { name: /Keep the rest of the project in git/ }))
  await userEvent.click(await button('Sync now'))
  expect(bindings.Route).toHaveBeenCalledWith({
    root,
    path: 'assets',
    to: 'cloud',
    account: 'personal',
    makeRepo: true,
    stopTracking: false,
    sync: true,
  })
  expect(await screen.findByRole('heading', { name: 'video' })).toBeVisible()
})

test('Later never takes a folder out of git', async () => {
  const tracked = { ...plain, isProject: true, repo: true, tracked: 3 }
  const bindings = start({ ...base, request: request('syncTo', plain.folder) }, { Inspect: vi.fn(async () => tracked) })
  await userEvent.click(await screen.findByRole('radio', { name: 'Google Drive (personal)' }))
  await userEvent.click(screen.getByRole('checkbox', { name: /Take the folder out of git/ }))
  await userEvent.click(await button('Later'))
  expect(bindings.Route).toHaveBeenCalledWith(expect.objectContaining({ stopTracking: false, sync: false }))
})

test('warns about files too large for GitHub', async () => {
  const large = [{ path: 'assets/clip.mov', size: 200 * 1024 ** 2 }]
  start({ ...base, request: request('syncTo', plain.folder) }, { Inspect: vi.fn(async () => ({ ...plain, large })) })
  expect(await screen.findByText(/1 file is over 100 MB/)).toBeVisible()
  await userEvent.click(screen.getByRole('radio', { name: /Nowhere/ }))
  expect(screen.queryByText(/over 100 MB/)).toBeNull()
})

test('an account this PC has no login for must be connected first', async () => {
  const routed: FolderInfo = { ...plain, isProject: true, to: 'cloud', account: 'work' }
  start({ ...base, request: request('syncTo', plain.folder) }, { Inspect: vi.fn(async () => routed) })
  expect(await screen.findByText('Connect work first.')).toBeVisible()
  expect(await button('Sync now')).toBeDisabled()
  expect(screen.getByLabelText('Nickname')).toHaveValue('work')
})

test('without a Google client, connecting is disabled and says why', async () => {
  start({ ...base, googleReady: false, accounts: [], projects: [] })
  await userEvent.click(await button('Settings'))
  expect(await button('Connect an account…')).toBeDisabled()
  expect(screen.getByText(/save it as C:\\data\\google-client\.json/)).toBeVisible()
})

test('disconnecting asks first', async () => {
  const bindings = start(base)
  await userEvent.click(await button('Settings'))
  await userEvent.click(await button('Disconnect personal'))
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Cancel' }))
  expect(bindings.Disconnect).not.toHaveBeenCalled()
  await userEvent.click(await button('Disconnect personal'))
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Disconnect' }))
  expect(bindings.Disconnect).toHaveBeenCalledWith('personal')
})

test('shows progress, files in use and problems as they arrive', async () => {
  start({ ...base, request: request('project', root) })
  await screen.findByRole('heading', { name: 'video' })
  const progress = { bytes: 5 * 1024 ** 2, totalBytes: 20 * 1024 ** 2, files: 1, totalFiles: 4 }
  emit({ ...base, projects: [{ ...video, status: 'syncing', folders: [{ ...assets, status: 'syncing', progress }] }] })
  await tick()
  expect(screen.getByText('1 of 4 files, 5 MB of 20 MB')).toBeVisible()
  expect(screen.getByRole('progressbar')).toHaveAttribute('value', '0.25')

  emit({ ...base, projects: [{ ...video, folders: [{ ...assets, status: 'willRetry', inUse: ['a.mov', 'b.mov'] }] }] })
  await tick()
  expect(screen.getByText(/2 files are in use/)).toBeVisible()
})

test('a missing folder can be found again', async () => {
  const gone: Folder = { ...assets, status: 'failed', problem: { code: 'folderMissing', detail: '' } }
  const state = { ...base, projects: [{ ...video, folders: [gone] }], request: request('project', root) }
  const bindings = start(state, { PickFolder: vi.fn(async () => 'D:\\video\\media') })
  await userEvent.click(await button('Find the folder…'))
  expect(bindings.MoveFolder).toHaveBeenCalledWith(root, 'assets', 'D:\\video\\media')
  await waitFor(() => expect(bindings.Sync).toHaveBeenCalledWith(root))
})

test('saving a version asks for a name once, and says when only the push failed', async () => {
  const results = [
    { needsIdentity: true, pushProblem: '' },
    { needsIdentity: false, pushProblem: 'no network' },
  ]
  const bindings = start(
    { ...base, request: request('project', root) },
    {
      Version: vi.fn(async () => ({
        gitMissing: false,
        repo: true,
        remote: true,
        changes: [{ path: 'notes.txt', kind: 'added' as const, size: 5 }],
      })),
      SaveVersion: vi.fn(async () => results.shift()!),
    },
  )
  expect(await screen.findByText('1 changed file')).toBeVisible()
  await userEvent.type(screen.getByLabelText('What changed?'), 'First cut')
  await userEvent.click(await button('Save version'))
  await userEvent.type(await screen.findByLabelText('Name'), 'Ann')
  await userEvent.type(screen.getByLabelText('Email address'), 'ann@example.com')
  await userEvent.click(await button('Save version'))
  expect(bindings.SetGitIdentity).toHaveBeenCalledWith('Ann', 'ann@example.com')
  expect(bindings.SaveVersion).toHaveBeenLastCalledWith(root, 'First cut')
  expect(await screen.findByRole('alert')).toHaveTextContent('saved on this PC, but it couldn\'t be pushed: no network')
})

test('Sync now outside a project asks what the folder is', async () => {
  start({ ...base, request: request('notProject', plain.folder) })
  await userEvent.click(await button('It\'s inside a project…'))
  expect(await screen.findByLabelText('Project folder')).toHaveValue(root)
})

test('a copied project can be made separate', async () => {
  const bindings = start({ ...base, request: request('copied', root, 'D:\\original') })
  await userEvent.click(await button('Make it a separate project'))
  expect(bindings.Separate).toHaveBeenCalledWith(root)
})

test('an error from Go stays on screen', async () => {
  start(base, { SyncAll: () => Promise.reject('it broke') })
  await userEvent.click(await button('Sync all now'))
  expect(await screen.findByRole('alert')).toHaveTextContent('it broke')
})

test('formats sizes and times', () => {
  expect([0, 1023, 1536, 18 * 1024 ** 3].map(formatBytes)).toEqual(['0 bytes', '1,023 bytes', '1.5 kB', '18 GB'])
  expect(formatTime(video.lastSync)).toBe('')
  expect(formatTime('2026-12-28T10:00:00Z')).toContain('2026')
})
