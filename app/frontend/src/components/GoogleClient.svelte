<script lang="ts">
  import { app, type AppState } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  // Whether this PC has the file that lets Split Sink sign in to Google, and
  // where it goes.
  interface Props {
    state: AppState
  }

  let { state: current }: Props = $props()
</script>

<p class={current.googleProblem ? 'error' : 'muted'}>
  {current.googleProblem ||
    t(current.googleReady ? 'account.clientReady' : 'account.noClient', { path: current.googleClientPath })}
</p>
<div><button type="button" onclick={() => attempt(() => app().OpenDataFolder())}>{t('account.openFolder')}</button></div>
