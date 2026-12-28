import type { Folder, Subfolder } from './bridge'
import { ancestors, missingFolders, treeRows } from './tree'

const sub = (path: string, hasFolders = false): Subfolder => ({ path, name: path.split('/').at(-1) ?? path, hasFolders })
const routed = (path: string): Folder => ({
  path,
  to: 'nowhere',
  account: '',
  status: 'idle',
  progress: { bytes: 0, totalBytes: 0, files: 0, totalFiles: 0 },
  inUse: [], newer: [], differs: [], inDrive: false,
  problem: null,
  tracked: 0,
})

const children = new Map([
  ['', [sub('Media', true), sub('media2')]],
  ['media', [sub('Media/raw', true)]],
  ['media/raw', [sub('Media/raw/day 1')]],
])

test('shows what is open, and where each folder stands', () => {
  const rows = treeRows(children, new Set(['media', 'media/raw']), [routed('media/RAW')])
  expect(rows.map((r) => [r.path, r.depth, r.route?.path, r.inherits?.path, r.inside])).toEqual([
    ['Media', 0, undefined, undefined, 1],
    ['Media/raw', 1, 'media/RAW', undefined, 0],
    ['Media/raw/day 1', 2, undefined, 'media/RAW', 0],
    ['media2', 0, undefined, undefined, 0],
  ])
  expect(treeRows(children, new Set(), []).map((r) => r.path)).toEqual(['Media', 'media2'])
})

test('a routed folder is missing only once its parent was looked at', () => {
  const folders = [routed('gone'), routed('MEDIA'), routed('media2/deep')]
  expect(missingFolders(children, folders).map((f) => f.path)).toEqual(['gone'])
  expect(missingFolders(new Map(), folders)).toEqual([])
})

test('lists the folders above a folder', () => {
  expect(ancestors('a/b/c')).toEqual(['a', 'a/b'])
  expect(ancestors('a')).toEqual([])
})
