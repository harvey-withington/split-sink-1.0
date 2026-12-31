<script lang="ts" module>
  export const settingsTabs = ['general', 'accounts', 'git'] as const
  export type SettingsTab = (typeof settingsTabs)[number]
</script>

<script lang="ts">
  import X from '@lucide/svelte/icons/x'
  import { untrack, type Snippet } from 'svelte'
  import FoldToolbar from '../components/FoldToolbar.svelte'
  import SettingsTabs from '../components/SettingsTabs.svelte'
  import type { AppState } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { provideSettingsFolds } from '../lib/settingsFolds.svelte'
  import AccountSettings from './settings/AccountSettings.svelte'
  import GeneralSettings from './settings/GeneralSettings.svelte'
  import GitSettings from './settings/GitSettings.svelte'

  // Tabs at the left, sections that fold to how they are set, and every
  // change saved at once: as in UNCLI and BRUV.
  interface Props {
    state: AppState
    /** The tab to start on. */
    tab: SettingsTab
    onclose: () => void
    children: Snippet
  }

  let { state: current, tab, onclose, children }: Props = $props()

  const folds = provideSettingsFolds()
  let active = $state(untrack(() => tab))
  let dialog = $state<HTMLDialogElement | null>(null)

  $effect(() => dialog?.showModal())
</script>

<!-- Escape comes as a cancel event, and a click on the backdrop as one on the dialog itself. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={dialog}
  aria-labelledby="settings-title"
  oncancel={(event) => {
    event.preventDefault()
    onclose()
  }}
  onclick={(event) => event.target === dialog && onclose()}
>
  <div class="frame">
    <header>
      <h1 id="settings-title">{t('nav.settings')}</h1>
      <button class="icon" title={t('close')} aria-label={t('close')} onclick={onclose}><X size={17} /></button>
    </header>
    <div class="columns">
      <SettingsTabs tabs={settingsTabs} {active} onselect={(next) => (active = next)} />
      <div class="panel" role="tabpanel" aria-label={t(`settings.tab.${active}`)}>
        {#if folds.several}
          <div class="folds">
            <FoldToolbar
              single={folds.single}
              onexpand={() => folds.expandAll()}
              oncollapse={() => folds.collapseAll()}
              ontogglemode={() => folds.toggleMode()}
            />
          </div>
        {/if}
        {#if active === 'general'}
          <GeneralSettings state={current} />
        {:else if active === 'accounts'}
          <AccountSettings state={current} />
        {:else}
          <GitSettings />
        {/if}
      </div>
    </div>
  </div>
  {@render children()}
</dialog>

<style>
  dialog {
    width: min(820px, calc(100vw - 48px));
    height: min(620px, calc(100vh - 80px));
    max-width: none;
    max-height: none;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg-elevated);
    box-shadow: var(--shadow);
    color: var(--text-body);
  }

  dialog::backdrop {
    background: var(--bg-overlay);
  }

  .frame {
    display: flex;
    flex-direction: column;
    height: 100%;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 16px 16px 12px 24px;
    border-bottom: 1px solid var(--border-muted);
  }

  h1 {
    font-size: 17px;
  }

  .columns {
    display: flex;
    flex: 1;
    min-height: 0;
  }

  .panel {
    flex: 1;
    min-width: 0;
    padding: 0 20px 20px;
    overflow-y: auto;
    border-left: 1px solid var(--border-muted);
  }

  .panel:not(:has(> .folds)) {
    padding-top: 10px;
  }

  .folds {
    position: sticky;
    z-index: 1;
    top: 0;
    display: flex;
    justify-content: flex-end;
    padding-top: 10px; /* here, or what scrolls by shows above it */
    background: var(--bg-elevated);
  }
</style>
