<script lang="ts">
  import Folders from '@lucide/svelte/icons/folders'
  import Settings from '@lucide/svelte/icons/settings'
  import icon from '../assets/icon.svg'
  import { t } from '../lib/i18n'

  interface Props {
    settingsOpen: boolean
    onprojects: () => void
    onsettings: () => void
  }

  let { settingsOpen, onprojects, onsettings }: Props = $props()
</script>

<nav aria-label={t('nav.label')}>
  <div class="brand" title={t('title')}><img src={icon} alt="" width="30" height="30" /></div>
  <button class={{ active: !settingsOpen }} aria-current={settingsOpen ? undefined : 'page'} onclick={onprojects}>
    <Folders size={19} />{t('nav.projects')}
  </button>
  <div class="spacer"></div>
  <button class={{ active: settingsOpen }} aria-haspopup="dialog" onclick={onsettings}>
    <Settings size={19} />{t('nav.settings')}
  </button>
</nav>

<style>
  nav {
    display: flex;
    flex: none;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    width: 72px;
    padding: 12px 6px;
    background: var(--bg-base);
  }

  .brand {
    display: grid;
    place-items: center;
    height: 40px;
    margin-bottom: 10px;
  }

  .spacer {
    flex: 1;
  }

  button {
    flex-direction: column;
    gap: 3px;
    width: 60px;
    padding: 8px 2px 6px;
    border: none;
    border-radius: 8px;
    background: transparent;
    color: var(--text-secondary);
    font-size: 11px;
  }

  button:hover {
    color: var(--text-primary);
  }

  .active,
  .active:hover:not(:disabled) {
    background: var(--accent-glow-3);
    color: var(--accent-light);
  }
</style>
