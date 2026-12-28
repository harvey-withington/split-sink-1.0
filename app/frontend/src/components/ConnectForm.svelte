<script lang="ts">
  import { app, type AppState } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  interface Props {
    state: AppState
    /** The nickname to suggest. */
    suggested?: string
    onconnected?: (nickname: string) => void
  }

  let { state: current, suggested = 'personal', onconnected }: Props = $props()

  // svelte-ignore state_referenced_locally
  let nickname = $state(suggested)
  let connecting = $state(false)

  async function connect(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    const name = nickname.trim()
    connecting = true
    await attempt(() => app().Connect(name))
    connecting = false
    // Cancelling isn't an error, so look whether the account is there.
    if ((await app().State()).accounts.includes(name)) onconnected?.(name)
  }
</script>

<form class="row" onsubmit={connect}>
  <label>
    {t('account.nickname')}
    <input bind:value={nickname} disabled={!current.googleReady || connecting} required />
  </label>
  <button disabled={!current.googleReady || connecting}>
    {connecting ? t('account.waiting') : t('account.connect')}
  </button>
  {#if connecting}
    <button type="button" onclick={() => attempt(() => app().CancelConnect())}>{t('cancel')}</button>
  {/if}
</form>
<p class="muted">{t('account.nicknameHint')}</p>

{#if !current.googleReady}
  <p class={current.googleProblem ? 'error' : 'muted'}>
    {current.googleProblem || t('account.noClient', { path: current.googleClientPath })}
  </p>
  <button onclick={() => attempt(() => app().OpenDataFolder())}>{t('account.openFolder')}</button>
{/if}
