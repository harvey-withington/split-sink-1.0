// Things in a list that fold: which are open, and whether opening one folds
// the others. The mode is a preference kept on this PC; what is open lasts as
// long as the accordion does. The list is handed in with each change, in the
// order it is shown, since it comes and goes. As in UNCLI and BRUV.
export type FoldMode = 'single' | 'multi'

export class Accordion {
  mode = $state<FoldMode>('single')
  #open = $state.raw<ReadonlySet<string>>(new Set())
  readonly #modeKey: string

  /** modeKey is where this PC keeps the mode. */
  constructor(modeKey: string) {
    this.#modeKey = modeKey
    if (localStorage.getItem(modeKey) === 'multi') this.mode = 'multi'
  }

  get single(): boolean {
    return this.mode === 'single'
  }

  isOpen(id: string): boolean {
    return this.#open.has(id)
  }

  toggle(id: string, all: readonly string[]): void {
    if (this.isOpen(id)) this.collapseAll([id])
    else this.open(id, all)
  }

  /** Opens one; in single mode that folds the others. */
  open(id: string, all: readonly string[]): void {
    if (this.single) this.collapseAll(all)
    this.#open = new Set([...this.#open, id])
  }

  /** Opens every one, and so lets any number be open from then on. */
  expandAll(all: readonly string[]): void {
    this.#setMode('multi')
    this.#open = new Set([...this.#open, ...all])
  }

  collapseAll(all: readonly string[]): void {
    this.#open = new Set([...this.#open].filter((id) => !all.includes(id)))
  }

  /** Going to single keeps only the topmost open one open. */
  toggleMode(all: readonly string[]): void {
    this.#setMode(this.single ? 'multi' : 'single')
    if (this.single) this.collapseAll(all.filter((id) => this.isOpen(id)).slice(1))
  }

  #setMode(mode: FoldMode): void {
    this.mode = mode
    localStorage.setItem(this.#modeKey, mode)
  }
}
