<script lang="ts">
  import ConnectForm from '../../components/ConnectForm.svelte'
  import GoogleClient from '../../components/GoogleClient.svelte'
  import SettingsFold from '../../components/SettingsFold.svelte'
  import { app, type AppState } from '../../lib/bridge'
  import { t } from '../../lib/i18n'
  import { attempt, confirmAction } from '../../lib/ui.svelte'

  interface Props {
    state: AppState
  }

  let { state: current }: Props = $props()

  const none = $derived(current.accounts.length === 0)
  const client = $derived.by(() => {
    if (!current.googleReady) return 'account.clientNotSet'
    return current.googleBuiltIn ? 'account.clientBuiltIn' : 'account.clientSet'
  })

  async function disconnect(account: string): Promise<void> {
    const yes = await confirmAction({
      title: t('account.disconnectTitle', { name: account }),
      message: t('account.disconnectMessage'),
      confirmLabel: t('account.disconnect'),
      danger: true,
    })
    if (yes) await attempt(() => app().Disconnect(account))
  }
</script>

<SettingsFold
  id="accounts"
  title={t('account.title')}
  summary={none ? t('account.none') : current.accounts.join(', ')}
  warn={none}
>
  {#each current.accounts as account (account)}
    <div class="row between account">
      <strong>{account}</strong>
      <button aria-label={t('account.disconnectLabel', { name: account })} onclick={() => disconnect(account)}>
        {t('account.disconnect')}
      </button>
    </div>
  {:else}
    <p class="muted">{t('account.none')}</p>
  {/each}
  <ConnectForm state={current} suggested={none ? undefined : ''} />
</SettingsFold>

<SettingsFold
  id="googleClient"
  title={t('account.clientTitle')}
  summary={t(client)}
  warn={!current.googleReady}
>
  <GoogleClient state={current} />
</SettingsFold>

<style>
  .account {
    margin-bottom: 8px;
    padding: 6px 8px 6px 12px;
    border: 1px solid var(--border-muted);
    border-radius: var(--radius);
  }
</style>
