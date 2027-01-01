import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import userEvent from '@testing-library/user-event'
import { tick } from 'svelte'
import App from './App.svelte'
import type { Account, AppBindings, AppState, Folder, FolderInfo, Project, Recipe, Request, Service, Subfolder, Suggestion, TemplatePlan } from './lib/bridge'
import { formatBytes, formatTime } from './lib/format'
import { toasts } from './lib/ui.svelte'

const root = 'D:\\video'

const drive: Account = { name: 'personal', recipe: 'google', service: 'Google Drive', variant: '', where: '' }

const assets: Folder = {
  path: 'assets',
  to: 'cloud',
  account: 'personal',
  status: 'synced',
  progress: { bytes: 0, totalBytes: 0, files: 0, totalFiles: 0 },
  inUse: [],
  conflicts: [],
  emptied: '',
  problem: null,
  tracked: 0,
}

const video: Project = {
  root,
  name: 'video',
  status: 'synced',
  startedBy: '',
  lastSync: '0001-01-01T00:00:00Z',
  folders: [assets],
  problems: [],
  git: 'online',
  conflicts: [],
  tooLarge: [],
}

const base: AppState = {
  version: '1.2.3',
  googleReady: true,
  googleBuiltIn: false,
  googleProblem: '',
  googleClientPath: 'C:\\data\\google-client.json',
  accounts: [drive],
  projects: [video],
  paused: false,
  features: { explorerMenu: false, startWithWindows: false },
  request: null,
  suggestions: {},
  aiAccess: false,
  commandLine: 'C:\\app\\split-sink.exe',
}

const services: Service[] = [
  { id: 'google', variant: '', name: 'Google Drive', status: 'works', date: '2026-12-31' },
  { id: 's3', variant: 'AWS', name: 'S3', status: 'untested', date: '' },
  { id: 's3', variant: 'Wasabi', name: 'S3', status: 'issues', date: '2026-12-30' },
]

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

const plan: TemplatePlan = { folder: 'D:\\ferry', project: 'D:\\ferry\\ferry-1.0', files: 2, accounts: ['theirs'], exists: false, missing: ['theirs'] }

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
    Recipes: vi.fn(async () => ({ recipes: [], folder: '' })),
    ApproveRecipe: done(),
    ConnectPlace: done(),
    Disconnect: done(),
    VSCode: vi.fn(async () => 'missing' as const),
    InstallVSCode: vi.fn(async () => 'current' as const),
    Services: vi.fn(async () => services),
    RefreshServices: vi.fn(async () => services),
    ReportService: done(),
    SetFeature: done(),
    GetGitIdentity: vi.fn(async () => ({ gitMissing: false, name: 'Ann', email: 'ann@example.com' })),
    SetGitIdentity: done(),
    DownloadGit: done(),
    PickFolder: vi.fn(async () => ''),
    ShowInExplorer: done(),
    CopyText: done(),
    AddProject: vi.fn(async (folder: string) => folder),
    Template: vi.fn(async () => null),
    PlanTemplate: vi.fn(async () => plan),
    AddFromTemplate: vi.fn(async () => root),
    Recheck: done(),
    Repair: done(),
    Subfolders: vi.fn(async (_root: string, path: string) => folders[path] ?? []),
    Inspect: vi.fn(async () => plain),
    Route: done(),
    MakeRepo: done(),
    OfferGitHub: vi.fn(async () => ({ account: 'ann', name: 'video' })),
    CreateOnGitHub: done(),
    ConnectOnline: done(),
    CancelOnline: done(),
    MoveFolder: done(),
    StopTracking: done(),
    Resolve: done(),
    Settle: done(),
    CloneFolder: vi.fn(async (_address: string, folder: string) => folder),
    CloneProject: vi.fn(async () => root),
    CancelClone: done(),
    Separate: done(),
    Sync: done(),
    SyncAll: done(),
    Suggest: vi.fn(async () => 0),
    Accept: done(),
    Dismiss: done(),
    SetAIAccess: done(),
    SetPaused: done(),
    Forget: done(),
    Changes: vi.fn(async () => ({ gitMissing: false, repo: true, online: 'https://example.com/video.git', onThisPC: false, files: [] })),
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
  expect(await button('Add')).toBeDisabled()
  await userEvent.click(await button('Choose…'))
  await userEvent.click(await button('Add'))
  expect(bindings.AddProject).toHaveBeenCalledWith(root)
  expect(await screen.findByLabelText('Where assets goes')).toHaveValue('cloud:personal')
  const cache = await screen.findByLabelText('Where cache goes')
  expect(cache).toHaveValue('git')
  await userEvent.selectOptions(cache, 'nowhere')
  expect(bindings.Route).toHaveBeenCalledWith(expect.objectContaining({ root, path: 'cache', to: 'nowhere', sync: false }))
})

test('a folder from Explorer is there to add, as it is or from its repository', async () => {
  const bindings = start({ ...base, request: request('add', root) }, { PickFolder: vi.fn(async () => '') })
  expect(await screen.findByLabelText(/^Folder/)).toHaveValue(root)
  await userEvent.click(await button('Choose…')) // and cancel
  expect(screen.getByLabelText(/^Folder/)).toHaveValue(root)
  expect(bindings.AddProject).not.toHaveBeenCalled()
  await userEvent.click(await button('Add'))
  expect(bindings.AddProject).toHaveBeenCalledWith(root)
  expect(bindings.CloneProject).not.toHaveBeenCalled()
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
  expect(await row.findByRole('button', { name: 'Path copied.' })).toBeVisible()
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
  expect(first).toHaveAccessibleDescription('1 folder to Google Drive')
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
  expect(screen.getByText(/42 files, 18 GB, kept the same here and in Google Drive \(personal\)/)).toBeVisible()
  await userEvent.click(screen.getByRole('checkbox', { name: /Keep the rest of the project in git/ }))
  await userEvent.click(await button('Sync'))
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

test('a tracked folder leaves git by itself for Drive, and only when asked for nowhere', async () => {
  const tracked = { ...plain, isProject: true, repo: true, tracked: 3 }
  const bindings = start({ ...base, request: request('syncTo', plain.folder) }, { Inspect: vi.fn(async () => tracked) })
  await userEvent.click(await screen.findByRole('radio', { name: 'Google Drive (personal)' }))
  expect(screen.getByText(/leave git by themselves/)).toBeVisible()
  expect(screen.queryByRole('checkbox', { name: /out of git/ })).toBeNull()
  await userEvent.click(screen.getByRole('radio', { name: /Nowhere/ }))
  await userEvent.click(screen.getByRole('checkbox', { name: /out of git/ }))
  await userEvent.click(await button('Save'))
  expect(bindings.Route).toHaveBeenCalledWith(expect.objectContaining({ to: 'nowhere', stopTracking: true }))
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
  expect(await button('Sync')).toBeDisabled()
  expect(screen.getByLabelText('Nickname')).toHaveValue('work')
})

test('without a Google client, connecting is disabled and says why', async () => {
  start({ ...base, googleReady: false, accounts: [], projects: [] })
  await userEvent.click(await button('Settings'))
  await userEvent.click(await screen.findByRole('tab', { name: 'Accounts' }))
  expect(await button('Connect')).toBeDisabled()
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
  await waitFor(() => expect(bindings.Sync).toHaveBeenCalledWith(root, ''))
})

test('a folder that is gone comes back, or goes from Drive after asking', async () => {
  const gone: Folder = { ...assets, status: 'failed', problem: { code: 'folderMissing', detail: '' } }
  const bindings = start({ ...base, projects: [{ ...video, folders: [gone] }], request: request('project', root) })
  await userEvent.click(await button('Bring it back'))
  expect(bindings.Settle).toHaveBeenLastCalledWith(root, 'assets', 'restore')
  await userEvent.click(await button('Delete it there too…'))
  expect(bindings.Settle).toHaveBeenCalledTimes(1)
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Delete' }))
  expect(bindings.Settle).toHaveBeenLastCalledWith(root, 'assets', 'delete')

  emit({ ...base, projects: [{ ...video, folders: [{ ...assets, status: 'asking', emptied: 'there' }] }] })
  expect(await button('Upload it again')).toBeVisible()
  expect(await button('Delete it here too…')).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Find the folder…' })).toBeNull()
})

test('a project from Git is added like any other', async () => {
  const audio: Folder = { ...assets, path: 'audio', account: 'work', status: 'idle' }
  const cache: Folder = { ...audio, path: 'temp', to: 'nowhere', account: '' }
  const bindings = start(
    { ...base, projects: [] },
    { PickFolder: vi.fn(async () => 'D:\\'), Subfolders: vi.fn(async () => []) },
  )
  await userEvent.click(await button('Add a project…'))
  expect(await button('Add')).toBeDisabled()
  await userEvent.type(screen.getByLabelText(/^Address of its git repository/), 'https://example.com/video.git')
  await userEvent.click(await button('Choose…'))
  expect(await screen.findByText(/^Project folder:/)).toHaveTextContent('D:\\')
  emit({ ...base, projects: [{ ...video, status: 'queued', folders: [audio, cache] }] })
  await userEvent.click(await button('Add'))
  expect(bindings.CloneProject).toHaveBeenCalledWith('https://example.com/video.git', 'D:\\')
  expect(await screen.findByText(/uses the account work/)).toBeVisible()
  const row = await screen.findByRole('treeitem', { name: 'audio' })
  expect(row).toHaveTextContent('Not on this PC')
  expect(screen.queryByText(/Sync brings it from the account work/)).toBeNull()
  await userEvent.click(row)
  expect(screen.getByText(/Sync brings it from the account work/)).toBeVisible()
  await userEvent.click(screen.getByRole('treeitem', { name: 'temp' }))
  expect(screen.getByText(/normal not to have it on a new PC/)).toBeVisible()
  expect(await button('Find the folder…')).toBeVisible()
  expect(screen.queryByRole('alert')).toBeNull()
})

test('folders still to come from Drive ask for nothing, and join the tree one by one', async () => {
  const audio: Folder = { ...assets, path: 'audio', status: 'queued' }
  const footage: Folder = { ...assets, path: 'footage', status: 'syncing' }
  const here: Subfolder[] = []
  const project: Project = { ...video, status: 'syncing', folders: [footage, audio] }
  start({ ...base, projects: [project], request: request('project', root) }, { Subfolders: vi.fn(async () => [...here]) })
  expect(await screen.findByRole('treeitem', { name: 'audio' })).toHaveTextContent('Not on this PC')
  expect(screen.queryByRole('button', { name: 'Find the folder…' })).toBeNull()

  here.push({ path: 'footage', name: 'footage', hasFolders: false })
  emit({ ...base, projects: [{ ...project, folders: [{ ...footage, status: 'synced' }, { ...audio, status: 'syncing' }] }] })
  expect(await screen.findByRole('treeitem', { name: 'footage' })).toBeVisible()
  expect(screen.queryByText(/Not on this PC/)).toBeNull()
})

test('folders that came while the project was folded are there when it opens', async () => {
  const here: Subfolder[] = []
  start({ ...base, request: request('project', root) }, { Subfolders: vi.fn(async () => [...here]) })
  expect(await screen.findByRole('treeitem', { name: 'assets' })).toHaveTextContent('Not on this PC')
  await userEvent.click(await button('video'))
  here.push({ path: 'assets', name: 'assets', hasFolders: false })
  emit({ ...base, projects: [{ ...video, folders: [{ ...assets, status: 'syncing' }] }] })
  await tick()
  emit(base)
  await tick()
  await userEvent.click(await button('video'))
  await waitFor(() => expect(screen.getByRole('treeitem', { name: 'assets' })).not.toHaveTextContent('Not on this PC'))
})

test('a decoupled project can be removed or repaired, and a moved one followed', async () => {
  const lost = (code: 'projectMissing' | 'projectMoved' | 'projectGone', detail = ''): AppState => ({
    ...base,
    projects: [{ ...video, status: 'failed', problems: [{ code, detail }] }],
  })
  const bindings = start({ ...lost('projectMissing'), request: request('project', root) })
  await userEvent.click(await button('Repair'))
  expect(bindings.Recheck).toHaveBeenCalledWith(root)
  expect(bindings.Repair).toHaveBeenCalledWith(root)
  // Nothing that would set up a new project by the way.
  expect(screen.queryByRole('tree')).toBeNull()
  expect(screen.queryByText('Everything else, in git')).toBeNull()
  await userEvent.click(await button('Remove from the list'))
  expect(bindings.Forget).toHaveBeenCalledWith(root)

  emit(lost('projectMoved', 'D:\\video\\video-1.0'))
  await userEvent.click(await button('Use its new place'))
  expect(bindings.AddProject).toHaveBeenCalledWith('D:\\video\\video-1.0')
  emit(lost('projectGone'))
  await tick()
  expect(screen.queryByRole('button', { name: 'Repair' })).toBeNull()
})

test('a synced folder that was deleted here says so, and not that it is up to date', async () => {
  start({ ...base, request: request('project', root) }, { Subfolders: vi.fn(async () => []) })
  const row = await screen.findByRole('treeitem', { name: 'assets' })
  expect(row).toHaveTextContent('Not on this PC')
  expect(row).not.toHaveTextContent('Up to date')
  await userEvent.click(row)
  expect(screen.getByText(/asks first if it was here before/)).toBeVisible()
})

test('one Sync does it all, with a note for git if there is one', async () => {
  const files = [{ path: 'notes.txt', kind: 'added' as const, folder: false, size: 5 }]
  const bindings = start(
    { ...base, request: request('project', root) },
    { Changes: vi.fn(async () => ({ gitMissing: false, repo: true, online: 'https://example.com/video.git', onThisPC: false, files })) },
  )
  expect(await screen.findByText('1 changed file')).toBeVisible()
  const sync = await button('Sync video')
  await userEvent.click(sync)
  expect(bindings.Sync).toHaveBeenLastCalledWith(root, '')
  await userEvent.type(screen.getByLabelText('What changed? (optional)'), 'First cut')
  await userEvent.click(sync)
  expect(bindings.Sync).toHaveBeenLastCalledWith(root, 'First cut')
  await waitFor(() => expect(screen.getByLabelText('What changed? (optional)')).toHaveValue(''))
})

test('a project gets an online copy, on GitHub or anywhere', async () => {
  const bindings = start(
    { ...base, request: request('project', root) },
    { Changes: vi.fn(async () => ({ gitMissing: false, repo: true, online: '', onThisPC: false, files: [] })) },
  )
  await userEvent.click(await button('Use an existing address…'))
  await userEvent.type(screen.getByLabelText('Address of the repository'), 'https://example.com/video.git')
  await userEvent.click(await button('Connect and sync'))
  expect(bindings.ConnectOnline).toHaveBeenCalledWith(root, 'https://example.com/video.git')

  await userEvent.click(await button('Create it on GitHub…'))
  expect(await screen.findByText(/GitHub account ann/)).toBeVisible()
  expect(screen.getByRole('radio', { name: /^Private/ })).toBeChecked()
  await userEvent.click(await button('Create and sync'))
  expect(bindings.CreateOnGitHub).toHaveBeenCalledWith(root, 'video', true)
})

test('the progress of a sync does not ask git again and again', async () => {
  const opened: AppState = { ...base, request: request('project', root) }
  const go = start(opened)
  await waitFor(() => expect(go.Changes).toHaveBeenCalled())
  await tick()
  let answer = () => {}
  vi.mocked(go.Changes).mockClear()
  const old = await go.Changes(root)
  vi.mocked(go.Changes).mockClear()
  vi.mocked(go.Changes).mockImplementation(() => new Promise((done) => (answer = () => done(old))))
  const syncing = (files: number): AppState => ({
    ...opened,
    projects: [{ ...video, status: 'syncing', folders: [{ ...assets, status: 'syncing', progress: { bytes: files, totalBytes: 40, files, totalFiles: 40 } }] }],
  })
  for (let files = 0; files < 40; files++) {
    emit(syncing(files))
    await tick()
  }
  expect(go.Changes).toHaveBeenCalledTimes(1) // the sync has started
  emit(opened)
  await tick()
  expect(go.Changes).toHaveBeenCalledTimes(1) // one at a time
  answer()
  await waitFor(() => expect(go.Changes).toHaveBeenCalledTimes(2)) // and once more for how it ended
  answer()
})

test('changed folders are counted apart from files', async () => {
  const files = [
    { path: 'plan', kind: 'added' as const, folder: true, size: 0 },
    { path: 'old', kind: 'deleted' as const, folder: true, size: 0 },
    { path: 'notes.txt', kind: 'modified' as const, folder: false, size: 5 },
  ]
  const online = 'https://example.com/video.git'
  start(
    { ...base, request: request('project', root) },
    { Changes: vi.fn(async () => ({ gitMissing: false, repo: true, online, onThisPC: false, files })) },
  )
  await userEvent.click(await screen.findByText('1 changed file, 2 changed folders'))
  expect(screen.getByText('New folder')).toBeVisible()
  expect(screen.getByText('Deleted folder')).toBeVisible()
})

test('the online copy is shown, and can be changed', async () => {
  const online = 'D:\\copies\\video.git'
  const bindings = start(
    { ...base, request: request('project', root) },
    { Changes: vi.fn(async () => ({ gitMissing: false, repo: true, online, onThisPC: true, files: [] })) },
  )
  expect(await screen.findByText(online)).toBeVisible()
  expect(screen.getByText(/If this PC is lost/)).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Create it on GitHub…' })).toBeNull()
  await userEvent.click(await button('Change…'))
  await userEvent.click(await button('Create it on GitHub…'))
  await userEvent.click(await button('Create and sync'))
  expect(bindings.CreateOnGitHub).toHaveBeenCalledWith(root, 'video', true)
  expect(await button('Change…')).toBeVisible()
})

test('the address of the online copy can be copied', async () => {
  const bindings = start({ ...base, request: request('project', root) })
  await userEvent.click(await button('Copy the address https://example.com/video.git'))
  expect(bindings.CopyText).toHaveBeenCalledWith('https://example.com/video.git')
  expect(await button('Address copied.')).toBeVisible()
  // The tick is there for a moment only.
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Address copied.' })).toBeNull(), { timeout: 2500 })
})

test('what was done from Explorer is shown with its project', async () => {
  start({ ...base, request: request('project', root, 'docs: stays on this PC only.') })
  expect(await screen.findByText('docs: stays on this PC only.')).toBeVisible()
  expect(await button('Change…')).toBeVisible()
  emit({ ...base, request: { ...request('problem', '', 'It went wrong.'), id: 2 } })
  expect(await screen.findByRole('alert')).toHaveTextContent('It went wrong.')
})

test('conflicts are settled one by one or all at once', async () => {
  const conflict = (path: string) => ({
    path,
    here: { time: '2026-12-29T06:07:58Z', size: 20 },
    there: { time: '2026-12-29T06:10:56Z', size: 31 },
  })
  const deleted = { ...conflict('old.txt'), here: { time: '0001-01-01T00:00:00Z', size: 0 } }
  const inDrive: Folder = { ...assets, status: 'asking', conflicts: [conflict('a.txt'), conflict('b.txt')] }
  const bindings = start({
    ...base,
    projects: [{ ...video, status: 'asking', folders: [inDrive], conflicts: [deleted] }],
    request: request('project', root),
  })
  expect(await button('Needs attention (1)')).toBeEnabled()
  const drive = within(await screen.findByRole('group', { name: /2 files changed here and in Google Drive \(personal\)/ }))
  expect(drive.getAllByText(/^Google Drive \(personal\): .*31 bytes/)[0]).toHaveTextContent('(newer)')
  await userEvent.click(drive.getByRole('button', { name: 'Keep the one in Google Drive (personal): a.txt' }))
  expect(bindings.Resolve).toHaveBeenLastCalledWith(root, 'assets', ['a.txt'], 'there')
  await userEvent.click(drive.getByRole('button', { name: 'Keep both, for all of them' }))
  expect(bindings.Resolve).toHaveBeenLastCalledWith(root, 'assets', ['a.txt', 'b.txt'], 'both')

  const git = within(screen.getByRole('group', { name: /1 file changed here and in Git/ }))
  expect(git.getByText('This PC: deleted')).toBeVisible()
  expect(git.queryByRole('button', { name: /both/ })).toBeNull()
  await userEvent.click(git.getByRole('button', { name: 'Keep this PC\'s: old.txt' }))
  expect(bindings.Resolve).toHaveBeenLastCalledWith(root, '', ['old.txt'], 'here')
})

test('what git needs is said where it can be put right', async () => {
  start({
    ...base,
    projects: [{ ...video, status: 'failed', problems: [{ code: 'noIdentity', detail: '' }], tooLarge: ['clip.mov'] }],
    request: request('project', root),
  })
  expect(await screen.findByText(/1 file is over 100 MB/)).toBeVisible()
  await userEvent.click(await button('Set name and email…'))
  expect(await screen.findByRole('tab', { name: 'Git' })).toHaveAttribute('aria-selected', 'true')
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
  await userEvent.click(await button('Sync all'))
  expect(await screen.findByRole('alert')).toHaveTextContent('it broke')
})

test('formats sizes and times', () => {
  expect([0, 1023, 1536, 18 * 1024 ** 3].map(formatBytes)).toEqual(['0 bytes', '1,023 bytes', '1.5 kB', '18 GB'])
  expect(formatTime(video.lastSync)).toBe('')
  expect(formatTime('2026-12-28T10:00:00Z')).toContain('2026')
})

const suggestion: Suggestion = {
  path: 'media',
  to: 'cloud',
  account: '',
  why: 'media',
  images: 212,
  videos: 0,
  sounds: 0,
  files: 214,
  large: 0,
  bytes: 1.5 * 1024 ** 3,
  by: '',
  reason: '',
}

test('suggestions say why, and wait for the user', async () => {
  const suggestions = [
    suggestion,
    { ...suggestion, path: 'renders', to: 'nowhere' as const, why: 'program' as const, by: 'Claude Code', reason: 'Made by the build.' },
  ]
  const state = { ...base, accounts: [drive, { ...drive, name: 'work' }], request: request('project', root), suggestions: { [root]: suggestions } }
  const go = start(state)
  const box = within(await screen.findByRole('region', { name: 'Suggested destinations' }))
  box.getByText('212 images, 1.5 GB')
  box.getByText('Claude Code: Made by the build.')
  expect(go.Accept).not.toHaveBeenCalled()
  await userEvent.selectOptions(box.getByLabelText('Account for media'), 'work')
  await userEvent.click(box.getByRole('button', { name: 'Accept all' }))
  expect(go.Accept).toHaveBeenCalledWith(root, [{ ...suggestions[0], account: 'work' }, suggestions[1]])
  await userEvent.click(box.getByRole('button', { name: 'Dismiss the suggestion for renders' }))
  expect(go.Dismiss).toHaveBeenCalledWith(root, ['renders'])
})

test('a suggestion for the cloud needs an account first', async () => {
  start({ ...base, accounts: [], projects: [{ ...video, folders: [] }], request: request('project', root), suggestions: { [root]: [suggestion] } })
  await screen.findByRole('button', { name: 'Connect an account first' })
  expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Accept the suggestion for media' }).disabled).toBe(true)
})

test('AI access is off until it is switched on, and says how to connect', async () => {
  const go = start(base)
  await userEvent.click(await screen.findByRole('button', { name: 'Settings' }))
  await userEvent.click(screen.getByRole('button', { name: 'AI tools' }))
  screen.getByText('claude mcp add --scope user split-sink -- "C:\\app\\split-sink.exe" mcp')
  const box = screen.getByLabelText<HTMLInputElement>(/Let AI tools/)
  expect(box.checked).toBe(false)
  await userEvent.click(box)
  expect(go.SetAIAccess).toHaveBeenCalledWith(true)
})

test('the VS Code extension is installed from Settings, or says what is missing', async () => {
  const go = start(base)
  await userEvent.click(await button('Settings'))
  await userEvent.click(await button('VS Code extension'))
  await userEvent.click(await button('Install the VS Code extension'))
  expect(go.InstallVSCode).toHaveBeenCalled()
  expect(await button('Install again')).toBeEnabled()
  vi.mocked(go.VSCode).mockResolvedValue('older')
  await fireEvent.focus(window)
  expect(await button('Update the VS Code extension')).toBeEnabled()
  vi.mocked(go.VSCode).mockResolvedValue('noVSCode')
  await fireEvent.focus(window)
  expect(await screen.findByText(/VS Code isn't on this PC/)).toBeInTheDocument()
  expect(await button('Install the VS Code extension')).toBeDisabled()
})

const recipe: Recipe = {
  id: 'server',
  name: 'My server',
  about: 'A server at home.',
  backend: 'webdav',
  options: { vendor: 'other' },
  ask: [
    { option: 'url', label: 'Address', hint: 'Starts with https://', kind: '', default: '', optional: false, choices: null },
    { option: 'pass', label: 'Password', hint: '', kind: 'secret', default: '', optional: false, choices: null },
    { option: 'tls', label: 'Encrypt', hint: '', kind: 'check', default: 'true', optional: false, choices: null },
    { option: 'folder', label: 'Folder', hint: '', kind: 'folder', default: '', optional: true, choices: null },
  ],
  builtIn: true,
  approved: true,
  hash: 'abc',
  file: '',
  problem: '',
}

test('an account on another service is connected with the answers to its questions', async () => {
  const user = userEvent.setup()
  const go = start(base, {
    Recipes: vi.fn(async () => ({ recipes: [recipe], folder: 'C:\\data\\recipes' })),
    PickFolder: vi.fn(async () => 'E:\\Backup'),
  })
  await user.click(await button('Settings'))
  await user.click(await screen.findByRole('tab', { name: 'Accounts' }))
  await user.selectOptions(await screen.findByLabelText('Where'), 'My server')
  expect(screen.getByLabelText('Nickname')).toHaveValue('')
  await user.type(screen.getByLabelText('Nickname'), 'home')
  await user.type(screen.getByLabelText('Address'), 'https://home.example')
  expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'password')
  await user.type(screen.getByLabelText('Password'), 'secret')
  await user.click(screen.getByLabelText('Encrypt'))
  await user.click(await button('Browse…'))
  vi.mocked(go.State).mockResolvedValue({ ...base, accounts: [drive, { name: 'home', recipe: 'server', service: 'My server', variant: '', where: 'https://home.example' }] })
  await user.click(await button('Connect'))
  expect(go.ConnectPlace).toHaveBeenCalledWith('home', 'server', { url: 'https://home.example', pass: 'secret', tls: 'false', folder: 'E:\\Backup' })
  await waitFor(() => expect(screen.getByLabelText('Password')).toHaveValue('')) // it doesn't stay in the window
})

test('a recipe from someone else shows what it does and has to be allowed', async () => {
  const user = userEvent.setup()
  const theirs = { ...recipe, name: 'Theirs', builtIn: false, approved: false, file: 'C:\\data\\recipes\\theirs.yaml' }
  const broken = { ...recipe, id: '', name: 'broken.yaml', builtIn: false, approved: false, file: 'C:\\data\\recipes\\broken.yaml', problem: 'it has no name' }
  const go = start(base, { Recipes: vi.fn(async () => ({ recipes: [theirs, broken], folder: 'C:\\data\\recipes' })) })
  await user.click(await button('Settings'))
  await user.click(await screen.findByRole('tab', { name: 'Accounts' }))
  expect(await screen.findByRole('option', { name: 'Theirs (allow its recipe first)' })).toBeDisabled()
  await user.click(await button('Recipes from others'))
  expect(await screen.findByText('vendor: other')).toBeInTheDocument()
  expect(screen.getByText(/it has no name/)).toBeInTheDocument()
  await user.click(await button('Allow the recipe Theirs'))
  expect(go.ApproveRecipe).toHaveBeenCalledWith('server', 'abc')
})

test('a service says whether anybody has got it to work, and the user can too', async () => {
  const user = userEvent.setup()
  const s3: Recipe = {
    ...recipe,
    id: 's3',
    name: 'S3',
    ask: [{ option: 'provider', label: 'Service', hint: '', kind: 'choice', default: 'AWS', optional: false, choices: ['AWS', 'Wasabi'] }],
  }
  const go = start(base, { Recipes: vi.fn(async () => ({ recipes: [s3], folder: '' })) })
  await user.click(await button('Settings'))
  await user.click(await screen.findByRole('tab', { name: 'Accounts' }))
  expect(await screen.findAllByText('Works, reported Dec 31, 2026')).toHaveLength(2) // the account's, and the form's
  await user.selectOptions(await screen.findByLabelText('Where'), 'S3')
  expect(screen.getByText('Untested: nobody has said yet whether it works')).toBeInTheDocument()
  await user.selectOptions(screen.getByLabelText('Service'), 'Wasabi')
  expect(screen.getByText('Has issues, reported Dec 30, 2026')).toBeInTheDocument()
  await user.click(await button('Google Drive worked'))
  expect(go.ReportService).toHaveBeenCalledWith('google', '', true)
  await user.click(await button('Tested services'))
  await user.click(await button('S3: AWS has issues'))
  expect(go.ReportService).toHaveBeenCalledWith('s3', 'AWS', false)
})

test('a template makes a new project, with an account that this PC has', async () => {
  const user = userEvent.setup()
  const go = start(base, {
    PickFolder: vi.fn(async () => 'D:\\_template'),
    Template: vi.fn(async () => ({
      name: 'Film',
      description: 'A film project',
      questions: [
        { name: 'projectName', label: 'Project name', placeholder: '', default: '', required: true },
        { name: 'version', label: 'Version', placeholder: '', default: '1.0', required: true },
      ],
      parent: 'D:\\',
    })),
  })
  await user.click(await button('Add a project…'))
  await user.click(await button('Choose…'))
  expect(await screen.findByRole('form', { name: 'New project from Film' })).toBeInTheDocument()
  expect(await button('Make the project')).toBeDisabled()
  expect(go.PlanTemplate).not.toHaveBeenCalled()
  await user.type(screen.getByLabelText('Project name'), 'ferry')
  expect(await screen.findByText('D:\\ferry\\ferry-1.0')).toBeVisible()
  await user.selectOptions(screen.getByLabelText(/sends folders to theirs/), 'Google Drive (personal)')
  await user.click(await button('Make the project'))
  expect(go.AddFromTemplate).toHaveBeenCalledWith('D:\\_template', 'D:\\', { projectName: 'ferry', version: '1.0' }, { theirs: 'personal' })
  await waitFor(() => expect(go.Suggest).toHaveBeenCalledWith(root))
})

test('a template folder can still be added as it is', async () => {
  const user = userEvent.setup()
  const go = start(base, {
    PickFolder: vi.fn(async () => 'D:\\_template'),
    Template: vi.fn(async () => ({ name: 'Film', description: '', questions: [], parent: 'D:\\' })),
    PlanTemplate: vi.fn(async () => ({ ...plan, exists: true, missing: [] })),
  })
  await user.click(await button('Add a project…'))
  await user.click(await button('Choose…'))
  expect(await screen.findByText(/This project is there already/)).toBeVisible()
  expect(await button('Make the project')).toBeDisabled()
  await user.click(await button('Add the template folder itself instead'))
  await user.click(await button('Add'))
  expect(go.AddProject).toHaveBeenCalledWith('D:\\_template')
})
