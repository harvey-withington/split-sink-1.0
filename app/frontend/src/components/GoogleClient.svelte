<script lang="ts">
  import { type AppState } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import PathLine from './PathLine.svelte'

  // What lets Split Sink sign in to Google: built in, or a file on this PC.
  interface Props {
    state: AppState
  }

  let { state: current }: Props = $props()

  const hint = $derived.by(() => {
    if (!current.googleReady) return 'account.noClient'
    return current.googleBuiltIn ? 'account.clientBuiltInHint' : 'account.clientReady'
  })
</script>

<p class={current.googleProblem ? 'error' : 'muted'}>
  {current.googleProblem || t(hint)}
</p>
<PathLine path={current.googleClientPath} />
