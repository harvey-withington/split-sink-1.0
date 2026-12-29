// A project's folders as the rows of a tree. Folders are loaded when their
// parent is opened, so only what was looked at is known. Windows ignores case
// in paths, so they are compared by pathKey.
import type { Folder, Subfolder } from './bridge'

export interface TreeRow extends Subfolder {
  depth: number
  /** The project gives it, or a folder in it, a destination, but it isn't on this PC. */
  missing: boolean
  /** Its own destination, if it has one. */
  route?: Folder
  /** The folder above whose destination it shares. */
  inherits?: Folder
  /** How many folders inside it have a destination of their own. */
  inside: number
}

export const pathKey = (path: string): string => path.toLowerCase()

export function parentOf(path: string): string {
  return path.slice(0, Math.max(0, path.lastIndexOf('/')))
}

/** The full Windows path of path, which is from root with forward slashes. */
export const fullPath = (root: string, path: string) => (path ? `${root}\\${path.replaceAll('/', '\\')}` : root)

/** Every folder above path inside the project, from the top. */
export function ancestors(path: string): string[] {
  const parent = parentOf(path)
  return parent ? [...ancestors(parent), parent] : []
}

const isInside = (path: string, folder: string): boolean => pathKey(path).startsWith(`${pathKey(folder)}/`)

const byName = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

/** The folders in parent: those on this PC, and those only the project knows of. */
function foldersIn(here: readonly Subfolder[], folders: readonly Folder[], parent: string) {
  const found = new Map(here.map((folder) => [pathKey(folder.path), { ...folder, missing: false }]))
  for (const { path } of folders) {
    if (parent && !isInside(path, parent)) continue
    const start = parent ? parent.length + 1 : 0
    const name = path.slice(start).split('/')[0]
    const folder = path.slice(0, start + name.length)
    if (found.has(pathKey(folder))) continue
    found.set(pathKey(folder), { path: folder, name, hasFolders: folder !== path, missing: true })
  }
  return [...found.values()].sort((a, b) => byName.compare(a.name, b.name))
}

/** The rows to show. children is by pathKey of the parent, "" for the project. */
export function treeRows(
  children: ReadonlyMap<string, Subfolder[]>,
  open: ReadonlySet<string>,
  folders: readonly Folder[],
  parent = '',
  depth = 0,
): TreeRow[] {
  const here = children.get(pathKey(parent))
  if (!here) return [] // not looked at yet
  return foldersIn(here, folders, parent).flatMap((folder) => [
    {
      ...folder,
      depth,
      route: folders.find((f) => pathKey(f.path) === pathKey(folder.path)),
      inherits: folders.find((f) => isInside(folder.path, f.path)),
      inside: folders.filter((f) => isInside(f.path, folder.path)).length,
    },
    ...(open.has(pathKey(folder.path)) ? treeRows(children, open, folders, folder.path, depth + 1) : []),
  ])
}
