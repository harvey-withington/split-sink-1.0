import * as vscode from 'vscode'
import type { Project, Subfolder } from '../../app/frontend/src/lib/bridge'
import { t, tn } from '../../app/frontend/src/lib/i18n'
import { fullPath, pathKey, treeRows, type TreeRow } from '../../app/frontend/src/lib/tree'
import type { Session } from './session'
import { destinationOf, noticesOf, projectNotices, statusOf } from './words'

export type Node =
  | { kind: 'project'; root: string }
  | { kind: 'notice'; root: string; text: string }
  | { kind: 'folder'; root: string; row: TreeRow }

const statusIcons: Partial<Record<Project['status'], vscode.ThemeIcon>> = {
  syncing: new vscode.ThemeIcon('sync~spin'),
  asking: new vscode.ThemeIcon('question', new vscode.ThemeColor('list.warningForeground')),
  failed: new vscode.ThemeIcon('warning', new vscode.ThemeColor('list.errorForeground')),
}

/** The project's folders, with where each goes. Only exceptions to git stand out. */
export class FolderTree implements vscode.TreeDataProvider<Node> {
  private readonly changed = new vscode.EventEmitter<void>()
  readonly onDidChangeTreeData = this.changed.event

  constructor(private readonly session: Session) {}

  refresh(): void {
    this.changed.fire()
  }

  async getChildren(node?: Node): Promise<Node[]> {
    const { projects } = this.session
    if (!node) {
      if (projects.length !== 1) return projects.map(({ root }) => ({ kind: 'project', root }))
      return this.inProject(projects[0])
    }
    const project = projects.find(({ root }) => root === node.root)
    if (!project || node.kind === 'notice') return []
    return node.kind === 'project' ? this.inProject(project) : this.folders(project, node.row.path)
  }

  private async inProject(project: Project): Promise<Node[]> {
    const { root } = project
    return [
      ...projectNotices(project).map((text): Node => ({ kind: 'notice', root, text })),
      ...(await this.folders(project, '')),
    ]
  }

  private async folders(project: Project, path: string): Promise<Node[]> {
    const { root } = project
    const here = await this.session.call<Subfolder[]>('subfolders', { root, path }).catch(() => [])
    return treeRows(new Map([[pathKey(path), here]]), new Set(), project.folders, path).map((row) => ({ kind: 'folder', root, row }))
  }

  getTreeItem(node: Node): vscode.TreeItem {
    if (node.kind === 'notice') {
      const item = new vscode.TreeItem(node.text)
      item.iconPath = statusIcons.failed
      item.tooltip = node.text
      item.command = { command: 'splitSink.open', title: t('vscode.open'), arguments: [node] }
      return item
    }
    if (node.kind === 'project') {
      const project = this.session.projects.find(({ root }) => root === node.root)
      const item = new vscode.TreeItem(project?.name ?? node.root, vscode.TreeItemCollapsibleState.Expanded)
      item.id = node.root
      item.description = project && statusOf(project.status)
      item.iconPath = (project && statusIcons[project.status]) ?? new vscode.ThemeIcon('root-folder')
      item.tooltip = node.root
      item.contextValue = 'project'
      return item
    }
    return this.folderItem(node.root, node.row)
  }

  private folderItem(root: string, row: TreeRow): vscode.TreeItem {
    const { state } = this.session
    const { None, Collapsed } = vscode.TreeItemCollapsibleState
    const item = new vscode.TreeItem(row.name, row.hasFolders ? Collapsed : None)
    item.id = fullPath(root, row.path)
    item.resourceUri = undefined
    const about: string[] = []
    const { route, inherits } = row
    if (inherits) {
      about.push(destinationOf(state, inherits))
      item.tooltip = t('tree.inherits', { path: inherits.path })
    } else if (row.inside > 0) {
      about.push(tn('tree.inside', row.inside))
      item.tooltip = t('tree.insideHint')
    } else {
      item.contextValue = 'folder'
    }
    if (route) {
      about.push(destinationOf(state, route))
      if (route.to === 'cloud' && route.status !== 'idle') about.push(statusOf(route.status))
      const notices = noticesOf(state, route)
      item.tooltip = [...notices, item.id].join('\n\n')
      if (notices.length > 0) item.command = { command: 'splitSink.open', title: t('vscode.open'), arguments: [{ kind: 'folder', root, row }] }
    }
    if (row.missing) about.push(t('tree.missing'))
    item.description = about.join(' · ')
    item.iconPath = (route && statusIcons[route.status]) ?? new vscode.ThemeIcon(route ? 'folder-active' : 'folder')
    return item
  }
}
