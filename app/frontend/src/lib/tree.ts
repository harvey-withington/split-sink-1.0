// A project's folders as the rows of a tree. Folders are loaded when their
// parent is opened, so only what was looked at is known. Windows ignores case
// in paths, so they are compared by pathKey.
import type { Folder, Subfolder } from './bridge'

export interface TreeRow extends Subfolder {
  depth: number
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

/** The rows to show. children is by pathKey of the parent, "" for the project. */
export function treeRows(
  children: ReadonlyMap<string, Subfolder[]>,
  open: ReadonlySet<string>,
  folders: readonly Folder[],
  parent = '',
  depth = 0,
): TreeRow[] {
  return (children.get(pathKey(parent)) ?? []).flatMap((folder) => [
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

/** The routed folders that aren't where the project says they are. */
export function missingFolders(children: ReadonlyMap<string, Subfolder[]>, folders: readonly Folder[]): Folder[] {
  return folders.filter((folder) => {
    const siblings = children.get(pathKey(parentOf(folder.path)))
    return siblings !== undefined && !siblings.some((s) => pathKey(s.path) === pathKey(folder.path))
  })
}
