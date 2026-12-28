<script lang="ts">
  import { t } from '../lib/i18n'
  import type { SettingsTab } from '../views/SettingsDialog.svelte'

  // One tab stop; the arrows, Home and End move between the tabs.
  interface Props {
    tabs: readonly SettingsTab[]
    active: SettingsTab
    onselect: (tab: SettingsTab) => void
  }

  let { tabs, active, onselect }: Props = $props()

  let list = $state<HTMLElement | null>(null)

  function target(key: string): SettingsTab | undefined {
    const index = tabs.indexOf(active)
    if (key === 'Home') return tabs[0]
    if (key === 'End') return tabs.at(-1)
    if (key === 'ArrowUp') return tabs.at(index - 1)
    if (key === 'ArrowDown') return tabs[(index + 1) % tabs.length]
    return undefined
  }

  function keydown(event: KeyboardEvent): void {
    const next = target(event.key)
    if (!next) return
    event.preventDefault()
    onselect(next)
    list?.querySelectorAll<HTMLElement>('[role="tab"]')[tabs.indexOf(next)]?.focus()
  }
</script>

<div
  role="tablist"
  aria-label={t('nav.settings')}
  aria-orientation="vertical"
  tabindex="-1"
  bind:this={list}
  onkeydown={keydown}
>
  {#each tabs as tab (tab)}
    <button role="tab" aria-selected={tab === active} tabindex={tab === active ? 0 : -1} onclick={() => onselect(tab)}>
      {t(`settings.tab.${tab}`)}
    </button>
  {/each}
</div>

<style>
  div {
    display: flex;
    flex: none;
    flex-direction: column;
    gap: 2px;
    width: 168px;
    padding: 12px;
  }

  button {
    min-height: 32px;
    border: none;
    background: none;
    color: var(--text-secondary);
  }

  button:hover {
    color: var(--text-primary);
  }

  [aria-selected='true'],
  [aria-selected='true']:hover:not(:disabled) {
    background: var(--accent-glow-3);
    color: var(--accent-light);
    font-weight: 600;
  }
</style>
