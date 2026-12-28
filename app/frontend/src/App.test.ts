import { render, screen, waitFor, within } from '@testing-library/svelte'
import userEvent from '@testing-library/user-event'
import { tick } from 'svelte'
import App from './App.svelte'
import type { AppBindings, AppState, Folder, FolderInfo, Project, Request, Subfolder } from './lib/bridge'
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
  newer: [],
  differs: [],
  inDrive: true,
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
  version: '1.2.3',
  googleReady: true,
  googleBuiltIn: false,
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

const folders: Record<string, Subfolder[]> = {
  '': [
    { path: 'assets', name: 'assets', hasFolders: true },
    { path: 'cache', name: 'cache', hasFolders: false },
    { path: 'docs', name: 'docs', hasFolders: true },
  ],
  assets: [{ path: 'assets/raw', name: 'raw', hasFolders: false }],
  docs: [{ path: 'docs/drafts', name: 'drafts', hasFolders: false }],
}

let emit: (state: AppState) => void

function start(state: AppState, overrides: Partial<AppBindings> = {}): AppBindings {
  const done = () => vi.fn(async () => {})
  const bindings: AppBindings = {
    State: vi.fn(async () => state),
    Connect: done(),
    CancelConnect: done(),
    Disconnect: done(),
    SetFeature: done(),
    GetGitIdentity: vi.fn(async () => ({ gitMissing: false, name: 'Ann', email: 'ann@example.com' })),
    SetGitIdentity: done(),
    DownloadGit: done(),
    PickFolder: vi.fn(async () => ''),
    ShowInExplorer: done(),
    CopyText: done(),
    AddProject: vi.fn(async (folder: string) => folder),
    Subfolders: vi.fn(async (_root: string, path: string) => folders[path] ?? []),
    Inspect: vi.fn(async () => plain),
    Route: done(),
    MakeRepo: done(),
    MoveFolder: done(),
    StopTracking: done(),
    Download: done(),
    UploadAnyway: done(),
    CloneFolder: vi.fn(async (_address: string, folder: string) => folder),
    CloneProject: vi.fn(async () => root),
    CancelClone: done(),
    Separate: done(),
    Sync: done(),
    SyncAll: done(),
    SetPaused: done(),
    Forget: done(),
    Version: vi.fn(async () => ({ gitMissing: false, repo: true, remote: false, changes: [] })),
    SaveVersion: vi.fn(async () => ({ needsIdentity: false, pushProblem: '', driveUnnamed: false })),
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
  localStorage.clear()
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

test('folders are loaded when opened, and those in a routed folder go with it', async () => {
  const bindings = start({ ...base, request: request('project', root) })
  const assetsRow = await screen.findByRole('treeitem', { name: 'assets' })
  expect(bindings.Subfolders).not.toHaveBeenCalledWith(root, 'assets')
  assetsRow.focus()
  await userEvent.keyboard('{ArrowRight}')
  const raw = await screen.findByRole('treeitem', { name: 'raw' })
  expect(raw).toHaveTextContent('Google Drive (personal)')
  expect(within(raw).queryByRole('combobox')).toBeNull()
  await userEvent.keyboard('{ArrowRight}')
  expect(raw).toHaveFocus()
  await userEvent.keyboard('{ArrowLeft}{ArrowLeft}')
  expect(screen.queryByRole('treeitem', { name: 'raw' })).toBeNull()
})

test('every folder can be opened in Explorer, and its path copied', async () => {
  const drafts: Folder = { ...assets, path: 'docs/drafts' }
  const bindings = start({ ...base, projects: [{ ...video, folders: [drafts] }], request: request('project', root) })
  const row = within(await screen.findByRole('treeitem', { name: 'drafts' }))
  await userEvent.click(row.getByRole('button', { name: 'Open D:\\video\\docs\\drafts in Explorer' }))
  expect(bindings.ShowInExplorer).toHaveBeenCalledWith('D:\\video\\docs\\drafts')
  await userEvent.click(row.getByRole('button', { name: 'Copy the path D:\\video\\docs\\drafts' }))
  expect(bindings.CopyText).toHaveBeenCalledWith('D:\\video\\docs\\drafts')
  expect(await screen.findByText('Path copied.')).toBeVisible()
  // A click on a button in a row doesn't fold it.
  const docs = screen.getByRole('treeitem', { name: 'docs' })
  await userEvent.click(within(docs).getByRole('button', { name: /^Open/ }))
  expect(docs).toHaveAttribute('aria-expanded', 'true')
})

test('a destination further down is shown from the start', async () => {
  const drafts: Folder = { ...assets, path: 'docs/drafts', to: 'nowhere', account: '' }
  start({ ...base, projects: [{ ...video, folders: [drafts] }], request: request('project', root) })
  expect(await screen.findByLabelText('Where docs/drafts goes')).toHaveValue('nowhere')
  expect(screen.getByRole('treeitem', { name: 'docs' })).toHaveTextContent('1 folder inside is set')
})

test('projects fold to a summary, open one at a time, and can be searched', async () => {
  const other: Project = { ...video, root: 'D:\\album', name: 'album', status: 'failed', folders: [] }
  const bindings = start({ ...base, projects: [video, other] })
  const first = await button('video')
  expect(first).toHaveAccessibleDescription('1 folder to Drive')
  expect(bindings.Subfolders).not.toHaveBeenCalled()
  await userEvent.click(first)
  await userEvent.click(await button('album'))
  expect(first).toHaveAttribute('aria-expanded', 'false')
  await userEvent.click(await button('Expand all'))
  expect(first).toHaveAttribute('aria-expanded', 'true')
  await userEvent.click(await button('Needs attention (1)'))
  expect(screen.queryByRole('heading', { name: 'video' })).toBeNull()
  await userEvent.click(await button('Needs attention (1)'))
  await userEvent.type(screen.getByLabelText('Search projects'), 'VID')
  expect(screen.queryByRole('heading', { name: 'album' })).toBeNull()
  expect(screen.getByRole('heading', { name: 'video' })).toBeVisible()
})

test('settings fold to how they are set', async () => {
  start(base)
  await userEvent.click(await button('Settings'))
  expect(await button('Appearance')).toHaveAttribute('aria-expanded', 'true')
  expect(await button('Explorer menu')).toHaveAccessibleDescription('Off')
  await userEvent.click(await button('Explorer menu'))
  expect(await button('Appearance')).toHaveAttribute('aria-expanded', 'false')
  expect(screen.getByRole('checkbox', { name: /Show Split Sink/ })).toBeVisible()
  expect(screen.getByText('Split Sink 1.2.3')).toBeVisible()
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
  await userEvent.click(await screen.findByRole('tab', { name: 'Accounts' }))
  expect(await button('Connect an account…')).toBeDisabled()
  expect(screen.getByText(/save it as this file/)).toBeVisible()
  expect(await button('Open C:\\data\\google-client.json in Explorer')).toBeVisible()
})

test('disconnecting asks first', async () => {
  const bindings = start(base)
  await userEvent.click(await button('Settings'))
  await userEvent.click(await screen.findByRole('tab', { name: 'Accounts' }))
  await userEvent.click(await button('Disconnect personal'))
  await userEvent.click(within(await screen.findByRole('dialog', { name: 'Disconnect personal?' })).getByRole('button', { name: 'Cancel' }))
  expect(bindings.Disconnect).not.toHaveBeenCalled()
  await userEvent.click(await button('Disconnect personal'))
  await userEvent.click(within(await screen.findByRole('dialog', { name: 'Disconnect personal?' })).getByRole('button', { name: 'Disconnect' }))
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

test('after a clone, missing folders can be downloaded', async () => {
  const here = { ...assets, status: 'idle' as const }
  const audio: Folder = { ...here, path: 'audio', account: 'work' }
  const cache: Folder = { ...here, path: 'temp', to: 'nowhere', account: '', inDrive: false }
  const cloned: Project = { ...video, status: 'idle', folders: [here, audio, cache] }
  let made = false
  const bindings = start(
    { ...base, projects: [] },
    {
      PickFolder: vi.fn(async () => 'D:\\'),
      Subfolders: vi.fn(async () => (made ? [{ path: 'audio', name: 'audio', hasFolders: false }] : [])),
    },
  )
  await userEvent.click(await button('Open from Git…'))
  expect(await button('Clone')).toBeDisabled()
  await userEvent.type(screen.getByLabelText('Address of the repository'), 'https://example.com/video.git')
  await userEvent.click(await button('Choose…'))
  expect(await screen.findByText(/^Project folder:/)).toHaveTextContent('D:\\')
  emit({ ...base, projects: [cloned] })
  await userEvent.click(await button('Clone'))
  expect(bindings.CloneProject).toHaveBeenCalledWith('https://example.com/video.git', 'D:\\')

  expect(await screen.findByText(/uses the account work/)).toBeVisible()
  expect(await screen.findByText(/nothing to download/)).toBeVisible()
  await userEvent.click((await screen.findAllByRole('button', { name: 'Download from Drive' }))[1])
  expect(bindings.Download).toHaveBeenCalledWith(root, 'audio')
  await userEvent.click(await button('Download missing files'))
  expect(bindings.Download).toHaveBeenLastCalledWith(root, '')

  emit({ ...base, projects: [{ ...cloned, status: 'downloading', folders: [{ ...audio, status: 'downloading' }] }] })
  await tick()
  expect(screen.getByRole('progressbar', { name: 'Downloading audio' })).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Find the folder…' })).toBeNull()
  expect(await button('Download missing files')).toBeDisabled()
  made = true
  emit({ ...base, projects: [{ ...cloned, status: 'downloaded', folders: [{ ...audio, status: 'downloaded', differs: ['a.wav'] }] }] })
  expect(await screen.findByRole('treeitem', { name: 'audio' })).toHaveTextContent('1 file here isn\'t the same as in Drive')
})

test('newer files in Drive are only replaced after asking', async () => {
  const older: Folder = { ...assets, status: 'failed', newer: ['a.mov'], problem: { code: 'newerInDrive', detail: '' } }
  const bindings = start({ ...base, projects: [{ ...video, folders: [older] }], request: request('project', root) })
  await userEvent.click(await button('Upload the ones here…'))
  const dialog = within(await screen.findByRole('dialog'))
  expect(bindings.UploadAnyway).not.toHaveBeenCalled()
  await userEvent.click(dialog.getByRole('button', { name: 'Upload the ones here' }))
  expect(bindings.UploadAnyway).toHaveBeenCalledWith(root, 'assets')
})

test('nothing can be downloaded of a project that was never uploaded', async () => {
  start({ ...base, projects: [{ ...video, folders: [{ ...assets, inDrive: false }] }], request: request('project', root) })
  expect(await button('Download missing files')).toBeDisabled()
  expect(screen.getByText(/has been uploaded to Drive yet/)).toBeVisible()
})

test('saving a version asks for a name once, and says when only the push failed', async () => {
  const results = [
    { needsIdentity: true, pushProblem: '', driveUnnamed: false },
    { needsIdentity: false, pushProblem: 'no network', driveUnnamed: false },
  ]
  const bindings = start(
    { ...base, request: request('saveVersion', root) },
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
  await waitFor(() => expect(screen.getByLabelText('What changed?')).toHaveFocus())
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
