<script lang="ts">
  import { app, type AppState } from './lib/bridge'
  import { t } from './lib/i18n'

  interface Props {
    state: AppState
    attempt: (action: () => Promise<void>) => Promise<void>
    refresh: () => Promise<void>
  }

  let { state: current, attempt, refresh }: Props = $props()

  let nickname = $state('personal')
  let connecting = $state(false)

  async function connect(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    connecting = true
    await attempt(() => app().Connect(nickname.trim()))
    connecting = false
  }
</script>

<section>
  <h2>{t('account.title')}</h2>
  {#each current.accounts as account (account)}
    <div class="row account">
      <strong>{account}</strong>
      <button
        aria-label={t('account.disconnectLabel', { name: account })}
        onclick={() => attempt(() => app().Disconnect(account))}
      >
        {t('account.disconnect')}
      </button>
    </div>
  {:else}
    <p class="muted">{t('account.none')}</p>
  {/each}

  <form class="row" onsubmit={connect}>
    <label>
      {t('account.nickname')}
      <input bind:value={nickname} disabled={!current.googleReady || connecting} required />
    </label>
    <button class="primary" disabled={!current.googleReady || connecting}>
      {connecting ? t('account.waiting') : t('account.connect')}
    </button>
    {#if connecting}
      <button type="button" onclick={() => attempt(() => app().CancelConnect())}>{t('cancel')}</button>
    {/if}
  </form>

  {#if !current.googleReady}
    <p class={current.googleProblem ? 'error' : 'muted'}>
      {current.googleProblem || t('account.noClient', { path: current.googleClientPath })}
    </p>
    <div class="row">
      <button onclick={() => attempt(() => app().OpenDataFolder())}>{t('account.openFolder')}</button>
      <button onclick={refresh}>{t('account.checkAgain')}</button>
    </div>
  {/if}
</section>

<style>
  .account {
    margin-bottom: 8px;
  }

  p {
    overflow-wrap: anywhere;
  }
</style>
