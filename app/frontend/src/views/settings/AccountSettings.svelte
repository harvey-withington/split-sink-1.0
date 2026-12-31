<script lang="ts">
  import ConnectForm from '../../components/ConnectForm.svelte'
  import GoogleClient from '../../components/GoogleClient.svelte'
  import ServiceList from '../../components/ServiceList.svelte'
  import ServiceTried from '../../components/ServiceTried.svelte'
  import SharedRecipes from '../../components/SharedRecipes.svelte'
  import SettingsFold from '../../components/SettingsFold.svelte'
  import { labelOf } from '../../lib/accounts'
  import { app, type Account, type AppState } from '../../lib/bridge'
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

  async function disconnect(account: Account): Promise<void> {
    const yes = await confirmAction({
      title: t('account.disconnectTitle', { name: account.name }),
      message: t('account.disconnectMessage', { place: labelOf(account) }),
      confirmLabel: t('account.disconnect'),
      danger: true,
    })
    if (yes) await attempt(() => app().Disconnect(account.name))
  }
</script>

<SettingsFold
  id="accounts"
  title={t('account.title')}
  summary={none ? t('account.none') : current.accounts.map(labelOf).join(', ')}
  warn={none}
>
  {#each current.accounts as account (account.name)}
    <div class="account">
      <div class="row between">
        <span class="what">
          <strong>{account.name}</strong>
          <span class="muted">{[account.service, account.where].filter(Boolean).join(' · ')}</span>
        </span>
        <button aria-label={t('account.disconnectLabel', { name: account.name })} onclick={() => disconnect(account)}>
          {t('account.disconnect')}
        </button>
      </div>
      <ServiceTried service={account.recipe} variant={account.variant} ask />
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

<SettingsFold id="services" title={t('services.title')} summary={t('services.summary')}>
  <ServiceList />
</SettingsFold>

<SettingsFold id="recipes" title={t('recipes.title')} summary={t('recipes.summary')}>
  <SharedRecipes />
</SettingsFold>

<style>
  .what {
    display: flex;
    flex: 1;
    gap: 8px;
    min-width: 0;
  }

  .what .muted {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .account {
    display: grid;
    grid-template-columns: minmax(0, 1fr); /* or a long path makes it wider */
    gap: 4px;
    margin-bottom: 8px;
    padding: 6px 8px 6px 12px;
    border: 1px solid var(--border-muted);
    border-radius: var(--radius);
  }
</style>
