import { spawn } from 'node:child_process'
import * as vscode from 'vscode'
import type { Destination, FolderInfo, Project, Status } from '../../app/frontend/src/lib/bridge'
import { formatBytes, formatTime } from '../../app/frontend/src/lib/format'
import { t, tn } from '../../app/frontend/src/lib/i18n'
import { fullPath } from '../../app/frontend/src/lib/tree'
import { findApps, type Place } from './locate'
import { Session } from './session'
import { FolderTree, type Node } from './tree'
import { destinationOf, noticesOf, placeOf, projectNotices, statusOf } from './words'

const downloads = 'https://github.com/harvey-withington/split-sink-1.0/releases'

/** How often to look for an app that isn't running. */
const lookEvery = 5_000
/** How often to look where the app is. */
const findEvery = 60_000
/** How long the app gets to start. */
const startPatience = 30_000
/** A sync tells of every file; the tree needn't be drawn for each. */
const drawEvery = 300

const icons: Record<Status, string> = {
  idle: '$(circle-large-outline)',
  queued: '$(clock)',
  syncing: '$(sync~spin)',
  synced: '$(check)',
  willRetry: '$(history)',
  asking: '$(question)',
  failed: '$(warning)',
}

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))
const textOf = (err: unknown) => (err instanceof Error ? err.message : String(err))

/** The worst of several, for one line. */
function statusFor(projects: Project[]): Status {
  const order: Status[] = ['syncing', 'queued', 'failed', 'asking', 'willRetry', 'idle', 'synced']
  return order.find((status) => projects.some((project) => project.status === status)) ?? 'synced'
}

export async function activate(context: vscode.ExtensionContext): Promise<Session> {
  let places: Promise<Place[]> | undefined
  let findAgain = 0
  const session = new Session(
    vscode.env.appName,
    () => {
      if (!places || Date.now() > findAgain) {
        places = findApps(vscode.workspace.getConfiguration('splitSink').get('app', ''))
        findAgain = Date.now() + findEvery
      }
      return places
    },
    () => draw(),
  )
  const folders = () => (vscode.workspace.workspaceFolders ?? []).filter((f) => f.uri.scheme === 'file').map((f) => f.uri.fsPath)

  const tree = new FolderTree(session)
  const view = vscode.window.createTreeView('splitSink.folders', { treeDataProvider: tree, showCollapseAll: true })
  const bar = vscode.window.createStatusBarItem('splitSink.status', vscode.StatusBarAlignment.Left)
  bar.name = 'Split Sink'

  let drawing: NodeJS.Timeout | undefined
  function draw(): void {
    drawing ??= setTimeout(() => {
      drawing = undefined
      drawNow()
    }, drawEvery)
  }

  function drawNow(): void {
    const { now, projects, state } = session
    void vscode.commands.executeCommand('setContext', 'splitSink.now', now)
    tree.refresh()
    const [only] = projects
    view.description = projects.length === 1 ? [only.name, statusOf(only.status)].join(' · ') : undefined
    view.message = state?.paused ? t('vscode.paused') : undefined

    if (now === 'project' && only) {
      const status = statusFor(projects)
      bar.text = `${icons[status]} Split Sink`
      bar.command = 'splitSink.sync'
      const lines = projects.flatMap((project) => [
        `${project.name}: ${statusOf(project.status)}`,
        formatTime(project.lastSync) && t('vscode.lastSync', { time: formatTime(project.lastSync) }),
        ...projectNotices(project),
        ...project.folders.flatMap((folder) => noticesOf(state, folder).map((text) => `${folder.path}: ${text}`)),
      ])
      bar.tooltip = [...lines.filter(Boolean), t('vscode.clickToSync')].join('\n')
      bar.backgroundColor = status === 'failed' || status === 'asking' ? new vscode.ThemeColor('statusBarItem.warningBackground') : undefined
      bar.show()
    } else if (session.inProject && (now === 'stopped' || now === 'unlisted' || now === 'elsewhere')) {
      bar.text = '$(circle-slash) Split Sink'
      bar.tooltip = t(`vscode.${now}`)
      bar.command = now === 'stopped' ? 'splitSink.start' : 'splitSink.folders.focus'
      bar.backgroundColor = undefined
      bar.show()
    } else {
      bar.hide()
    }
  }

  /** The project a command is about; asks if there are several. */
  async function projectFor(node?: Node): Promise<Project | undefined> {
    const { projects } = session
    if (node) return projects.find(({ root }) => root === node.root)
    if (projects.length < 2) return projects[0]
    const picked = await vscode.window.showQuickPick(
      projects.map((project) => ({ label: project.name, description: project.root, project })),
      { placeHolder: t('vscode.whichProject') },
    )
    return picked?.project
  }

  const open = (root = '') => session.call('show', { root })

  /** Offers to save files that a sync would otherwise miss. */
  async function savedFirst(root: string): Promise<boolean> {
    const dirty = vscode.workspace.textDocuments.filter(
      (doc) => doc.isDirty && doc.uri.scheme === 'file' && doc.uri.fsPath.toLowerCase().startsWith(`${root}\\`.toLowerCase()),
    )
    if (dirty.length === 0) return true
    const save = { title: t('vscode.saveAndSync') }
    const without = { title: t('vscode.syncUnsaved') }
    const answer = await vscode.window.showWarningMessage(tn('vscode.unsaved', dirty.length), { modal: true }, save, without)
    if (answer === save) return (await Promise.all(dirty.map((doc) => doc.save()))).every(Boolean)
    return answer === without
  }

  async function sync(node?: Node): Promise<void> {
    const project = await projectFor(node)
    if (!project || !(await savedFirst(project.root))) return
    const note = await vscode.window.showInputBox({
      title: t('project.syncLabel', { name: project.name }),
      placeHolder: t('git.note'),
      prompt: t('vscode.syncPrompt'),
    })
    if (note === undefined) return
    const after = await session.call<Project>('sync', { root: project.root, note: note.trim() })
    if (after.status !== 'asking' && after.status !== 'failed') return
    const show = t('vscode.open')
    const picked = await vscode.window.showWarningMessage(`${after.name}: ${statusOf(after.status)}`, show)
    if (picked === show) await open(after.root)
  }

  async function choose(node?: Node): Promise<void> {
    if (node?.kind !== 'folder') return
    const { root, row } = node
    const { path } = row
    const { state } = session
    type Pick = vscode.QuickPickItem & { to: Destination; account: string }
    const now = row.route ? destinationOf(state, row.route) : t('to.default')
    const picks: Pick[] = [
      { label: t('to.default'), to: 'git', account: '' },
      ...(state?.accounts ?? []).map(({ name }): Pick => ({ label: placeOf(state, name), to: 'cloud', account: name })),
      { label: t('to.nowhere'), to: 'nowhere', account: '' },
    ]
    for (const pick of picks) if (pick.label === now) pick.description = t('vscode.now')
    const picked = await vscode.window.showQuickPick(picks, {
      title: t('destination.label', { path }),
      placeHolder: state?.accounts.length ? undefined : t('vscode.noAccounts'),
    })
    if (!picked || picked.label === now) return
    if (picked.to === 'git' && !(await acceptsLargeFiles(root, path))) return
    await session.call('route', { root, choice: { path, to: picked.to, account: picked.account } })
  }

  /** Git hosts refuse very large files, so ask before they go to git. */
  async function acceptsLargeFiles(root: string, path: string): Promise<boolean> {
    const { large } = await session.call<FolderInfo>('inspect', { root, folder: fullPath(root, path) })
    if (large.length === 0) return true
    const go = t('destination.largeConfirm')
    const detail = large.slice(0, 5).map((file) => `${file.path} (${formatBytes(file.size)})`)
    const answer = await vscode.window.showWarningMessage(
      t('destination.largeTitle', { path }),
      { modal: true, detail: [tn('syncTo.large', large.length), ...detail].join('\n') },
      go,
    )
    return answer === go
  }

  async function add(): Promise<void> {
    const root = await session.call<string>('add', { folder: folders()[0] })
    await session.look()
    await open(root) // where to choose, with the app's suggestions
  }

  async function start(): Promise<void> {
    if (!session.app) return
    const started = spawn(session.app.exe, ['--tray'], { detached: true, stdio: 'ignore' })
    await new Promise((resolve, reject) => {
      started.once('spawn', resolve)
      started.once('error', reject)
    })
    started.unref()
    await vscode.window.withProgress({ location: { viewId: 'splitSink.folders' } }, async () => {
      for (const limit = Date.now() + startPatience; Date.now() < limit; await wait(300)) {
        await session.look()
        if (session.now !== 'stopped') return
      }
      throw new Error(t('vscode.didNotStart'))
    })
  }

  async function openApp(node?: Node): Promise<void> {
    if (session.now === 'missing') return void vscode.env.openExternal(vscode.Uri.parse(downloads))
    if (session.now === 'stopped') await start()
    const root = node?.root ?? (session.projects.length === 1 ? session.projects[0].root : '')
    await open(root)
  }

  /** What goes wrong is said, once, in a message. */
  const command = (name: string, run: (node?: Node) => unknown) =>
    vscode.commands.registerCommand(`splitSink.${name}`, async (node?: Node) => {
      try {
        await run(node)
      } catch (err) {
        void vscode.window.showErrorMessage(`Split Sink: ${textOf(err)}`)
      }
    })

  const look = () => void session.look()
  const looking = setInterval(() => {
    if (['stopped', 'missing', 'refused'].includes(session.now)) look()
  }, lookEvery)

  context.subscriptions.push(
    view,
    bar,
    command('sync', sync),
    command('open', openApp),
    command('choose', choose),
    command('add', add),
    command('start', start),
    command('download', () => vscode.env.openExternal(vscode.Uri.parse(downloads))),
    vscode.workspace.onDidChangeWorkspaceFolders(() => void session.open(folders())),
    vscode.workspace.onDidChangeConfiguration((event) => {
      if (!event.affectsConfiguration('splitSink.app')) return
      places = undefined
      look()
    }),
    // Folders come and go while another program is in front, and so do projects on the everyday app's list.
    vscode.window.onDidChangeWindowState((state) => {
      if (!state.focused) return
      tree.refresh()
      if (session.now === 'elsewhere') look()
    }),
    { dispose: () => clearInterval(looking) },
    { dispose: () => clearTimeout(drawing) },
    { dispose: () => session.close() },
  )
  await session.open(folders())
  return session
}
