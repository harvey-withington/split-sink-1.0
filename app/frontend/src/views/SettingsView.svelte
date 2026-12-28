<script lang="ts">
  import ConnectForm from '../components/ConnectForm.svelte'
  import { app, type AppState, type Feature } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt, confirmAction } from '../lib/ui.svelte'

  interface Props {
    state: AppState
  }

  let { state: current }: Props = $props()

  const features: Feature[] = ['explorerMenu', 'startWithWindows']

  async function disconnect(account: string): Promise<void> {
    const yes = await confirmAction({
      title: t('account.disconnectTitle', { name: account }),
      message: t('account.disconnectMessage'),
      confirmLabel: t('account.disconnect'),
      danger: true,
    })
    if (yes) await attempt(() => app().Disconnect(account))
  }

  async function toggle(feature: Feature, box: HTMLInputElement): Promise<void> {
    if (!(await attempt(() => app().SetFeature(feature, box.checked)))) box.checked = current.features[feature]
  }
</script>

<h1>{t('nav.settings')}</h1>

<section>
  <h2>{t('account.title')}</h2>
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
  <ConnectForm state={current} suggested={current.accounts.length ? '' : undefined} />
</section>

<section>
  <h2>{t('settings.windows')}</h2>
  {#each features as feature (feature)}
    <label class="check">
      <input
        type="checkbox"
        checked={current.features[feature]}
        onchange={(event) => toggle(feature, event.currentTarget)}
      />
      {t(`settings.${feature}`)}
    </label>
    <p class="muted">{t(`settings.${feature}Hint`)}</p>
  {/each}
</section>

<style>
  .account {
    margin-bottom: 8px;
  }
</style>
