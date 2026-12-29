<script lang="ts">
  import { app, type GitHubOffer, type Project } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'
  import CopyButton from './CopyButton.svelte'
  import PathActions from './PathActions.svelte'

  // Where a project's online copy is, and how to give it one or another: new on
  // GitHub, or one that is there. Go then syncs.
  interface Props {
    project: Project
    /** Of the online copy; '' if there is none. */
    address: string
    onThisPC: boolean
    onconnected: () => void
  }

  let { project, address: current, onThisPC, onconnected }: Props = $props()

  let offer = $state<GitHubOffer | null>(null)
  let entering = $state(false)
  let changing = $state(false)
  let address = $state('')
  let isPublic = $state(false)
  /** What is being waited for. */
  let waiting = $state<'' | 'signIn' | 'connect'>('')
  let cancelled = false

  const root = $derived(project.root)

  async function wait(what: 'signIn' | 'connect', action: () => Promise<void>): Promise<boolean> {
    waiting = what
    cancelled = false
    const worked = await attempt(action)
    waiting = ''
    return worked && !cancelled
  }

  const signIn = () =>
    wait('signIn', async () => {
      const found = await app().OfferGitHub(root)
      offer = found.account ? found : null
    })

  async function connect(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    const done = await wait('connect', () =>
      offer
        ? app().CreateOnGitHub(root, offer.name.trim(), !isPublic)
        : app().ConnectOnline(root, address.trim()),
    )
    if (!done) return
    close()
    onconnected()
  }

  function close(): void {
    offer = null
    entering = false
    changing = false
    address = ''
  }

  function cancel(): void {
    if (waiting) {
      cancelled = true
      void attempt(() => app().CancelOnline())
      return
    }
    close()
  }
</script>

{#if current}
  <p class="row">
    <span>{t(onThisPC ? 'online.folder' : 'online.at')} <span class="path">{current}</span>{' '}{#if onThisPC}<PathActions path={current} />{:else}<CopyButton text={current} kind="address" />{/if}</span>
    {#if !changing}<button disabled={project.status === 'syncing'} onclick={() => (changing = true)}>{t('online.change')}</button>{/if}
  </p>
  {#if onThisPC}<p class="muted">{t('online.folderHint')}</p>{/if}
  {#if changing}<p class="muted">{t('online.changeHint')}</p>{/if}
{:else}
  <p>{t('online.none')}</p>
{/if}

{#if offer || entering}
  <form onsubmit={connect}>
    <fieldset disabled={waiting !== ''}>
      {#if offer}
        <p>{t('online.account', { account: offer.account })}</p>
        <label>{t('online.name')} <input bind:value={offer.name} pattern="[A-Za-z0-9._\-]+" title={t('online.nameHint')} maxlength="100" required /></label>
        <label class="check"><input type="radio" bind:group={isPublic} value={false} /> {t('online.private')}</label>
        <label class="check"><input type="radio" bind:group={isPublic} value={true} /> {t('online.public')}</label>
        <button class="primary">{t('online.create')}</button>
      {:else}
        <label>{t('online.address')} <input bind:value={address} placeholder={t('clone.addressExample')} required /></label>
        <p class="muted">{t('online.addressHint')}</p>
        <button class="primary" disabled={!address.trim()}>{t('online.connect')}</button>
      {/if}
    </fieldset>
  </form>
{:else if !current || changing}
  <div class="row">
    <button disabled={waiting !== ''} onclick={signIn}>{t('online.createEllipsis')}</button>
    <button disabled={waiting !== ''} onclick={() => (entering = true)}>{t('online.useAddress')}</button>
  </div>
{/if}
{#if waiting}<p class="muted" role="status">{t(`online.${waiting}Waiting`)}</p>{/if}
{#if waiting || offer || entering || changing}<button class="cancel" onclick={cancel}>{t('cancel')}</button>{/if}

<style>
  p {
    margin: 4px 0;
  }

  fieldset {
    display: grid;
    justify-items: start;
    gap: 6px;
    margin: 0;
    padding: 0;
    border: none;
  }

  label:not(.check) {
    display: grid;
    gap: 4px;
    width: min(480px, 100%);
  }

  .cancel {
    margin-top: 6px;
  }
</style>
