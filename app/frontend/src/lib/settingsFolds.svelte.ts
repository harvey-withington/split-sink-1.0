// The sections of the settings tab on show. The dialog provides this to its
// tabs, and each SettingsFold adds itself.
import { getContext, setContext } from 'svelte'
import { Accordion } from './accordion.svelte'

const context = Symbol('settings folds')

export class SettingsFolds {
  readonly #folds = new Accordion('split-sink-settings-fold-mode')
  #shown = $state.raw<readonly string[]>([])
  /** Sections of tabs where something was opened or folded. */
  #touched = $state.raw<ReadonlySet<string>>(new Set())
  /** A tab starts with its first section open, and the rest an overview. */
  readonly #first = $derived(this.#shown.some((id) => this.#touched.has(id)) ? undefined : this.#shown[0])

  get single(): boolean {
    return this.#folds.single
  }

  /** Whether there is enough on show for the fold controls to be of use. */
  get several(): boolean {
    return this.#shown.length > 1
  }

  /** Adds a section, in page order. The result takes it off again. */
  add(id: string): () => void {
    this.#shown = [...this.#shown, id]
    return () => (this.#shown = this.#shown.filter((other) => other !== id))
  }

  /** From the first change to a tab on, only what was opened in it is open. */
  #touch(): readonly string[] {
    if (this.#first) this.#folds.open(this.#first, this.#shown)
    this.#touched = new Set([...this.#touched, ...this.#shown])
    return this.#shown
  }

  isOpen(id: string): boolean {
    return this.#first === id || this.#folds.isOpen(id)
  }

  toggle(id: string): void {
    this.#folds.toggle(id, this.#touch())
  }

  expandAll(): void {
    this.#folds.expandAll(this.#touch())
  }

  collapseAll(): void {
    this.#folds.collapseAll(this.#touch())
  }

  toggleMode(): void {
    this.#folds.toggleMode(this.#touch())
  }
}

export function provideSettingsFolds(): SettingsFolds {
  return setContext(context, new SettingsFolds())
}

export function settingsFolds(): SettingsFolds {
  return getContext<SettingsFolds>(context)
}
