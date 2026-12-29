import type { Folder, Subfolder } from './bridge'
import { ancestors, treeRows } from './tree'

const sub = (path: string, hasFolders = false): Subfolder => ({ path, name: path.split('/').at(-1) ?? path, hasFolders })
const routed = (path: string): Folder => ({
  path,
  to: 'nowhere',
  account: '',
  status: 'idle',
  progress: { bytes: 0, totalBytes: 0, files: 0, totalFiles: 0 },
  inUse: [], conflicts: [], emptied: '',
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

test('a routed folder that is not on this PC keeps its place, once its parent was looked at', () => {
  const folders = [routed('gone'), routed('MEDIA'), routed('media2/deep'), routed('old/a/b')]
  const at = (open: string[], known = children) =>
    treeRows(known, new Set(open), folders).map((r) => [r.path, r.missing, r.route?.path, r.inside])
  expect(at([])).toEqual([
    ['gone', true, 'gone', 0],
    ['Media', false, 'MEDIA', 0],
    ['media2', false, undefined, 1],
    ['old', true, undefined, 1],
  ])
  const looked = new Map([...children, ['old', []], ['old/a', []]])
  expect(at(['old', 'old/a'], looked).slice(-3).map((r) => r[0])).toEqual(['old', 'old/a', 'old/a/b'])
  expect(at([], new Map())).toEqual([])
})

test('lists the folders above a folder', () => {
  expect(ancestors('a/b/c')).toEqual(['a', 'a/b'])
  expect(ancestors('a')).toEqual([])
})
