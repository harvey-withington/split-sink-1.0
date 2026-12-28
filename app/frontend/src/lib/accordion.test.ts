import { Accordion } from './accordion.svelte'

const all = ['a', 'b', 'c']
const open = (folds: Accordion) => all.filter((id) => folds.isOpen(id)).join('')

beforeEach(() => localStorage.clear())

test('opens one at a time, or any number, and remembers which', () => {
  const folds = new Accordion('mode')
  folds.toggle('a', all)
  folds.toggle('b', all)
  expect(open(folds)).toBe('b')
  folds.toggleMode(all)
  folds.toggle('c', all)
  expect(open(folds)).toBe('bc')
  expect(new Accordion('mode').single).toBe(false)
  folds.toggleMode(all)
  expect(open(folds)).toBe('b')
})

test('expanding all lets any number be open', () => {
  const folds = new Accordion('mode')
  folds.expandAll(all)
  expect([open(folds), folds.single]).toEqual(['abc', false])
  folds.collapseAll(['a', 'c'])
  expect(open(folds)).toBe('b')
})
