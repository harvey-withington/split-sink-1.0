<script lang="ts">
  import { onMount } from 'svelte'
  import SettingsFold from '../../components/SettingsFold.svelte'
  import { app, type VSCodeStatus } from '../../lib/bridge'
  import { t } from '../../lib/i18n'
  import { attempt, showToast } from '../../lib/ui.svelte'

  // Installs the extension that comes with the app in VS Code.
  let status = $state<VSCodeStatus | null>(null)
  let busy = $state(false)

  const ready = $derived(status === 'missing' || status === 'older' || status === 'current')

  const look = () =>
    attempt(async () => {
      status = await app().VSCode()
    })

  onMount(look)

  async function install(): Promise<void> {
    busy = true
    const worked = await attempt(async () => {
      status = await app().InstallVSCode()
    })
    busy = false
    if (worked) showToast(t('settings.vscodeDone'))
  }

  const action = $derived.by(() => {
    if (busy) return 'settings.vscodeBusy'
    if (status === 'older') return 'settings.vscodeUpdate'
    return status === 'current' ? 'settings.vscodeAgain' : 'settings.vscodeInstall'
  })
</script>

<!-- VS Code can be installed while the window is in the background. -->
<svelte:window onfocus={() => !busy && look()} />

<SettingsFold id="vscode" title={t('settings.vscode')} summary={status ? t(`settings.vscodeStatus.${status}`) : ''} warn={status === 'older'}>
  <p>{t('settings.vscodeHint')}</p>
  {#if status}<p class="muted">{t(`settings.vscodeStatus.${status}`)}</p>{/if}
  <button disabled={!ready || busy} onclick={install}>{t(action)}</button>
</SettingsFold>
