<script lang="ts">
  import PathLine from '../components/PathLine.svelte'
  import { app } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  // Gets a project that is in git onto this PC. Its cloud folders come after
  // that, from the project's card.
  interface Props {
    ondone: (root: string) => void
    oncancel: () => void
  }

  let { ondone, oncancel }: Props = $props()

  let address = $state('')
  let folder = $state('')
  /** The project folder that this would make. */
  let target = $state('')
  let cloning = $state(false)
  let gitMissing = $state(false)

  const checkGit = () =>
    attempt(async () => {
      gitMissing = (await app().GetGitIdentity()).gitMissing
    })

  $effect(() => {
    void checkGit()
  })

  $effect(() => {
    const [from, to] = [address.trim(), folder]
    void attempt(async () => {
      const found = to ? await app().CloneFolder(from, to) : ''
      if (from === address.trim() && to === folder) target = found // or it has changed since
    })
  })

  const pick = () =>
    attempt(async () => {
      folder = (await app().PickFolder(t('clone.folderTitle'), folder)) || folder
    })

  async function clone(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    cloning = true
    let root = ''
    await attempt(async () => {
      root = await app().CloneProject(address.trim(), folder)
    })
    cloning = false
    if (root) ondone(root) // or it was cancelled
  }

  const cancel = () => (cloning ? attempt(() => app().CancelClone()) : oncancel())
</script>

<!-- Git may have been installed meanwhile. -->
<svelte:window onfocus={checkGit} />

<div class="page">
  <h1>{t('clone.title')}</h1>
  <p class="muted">{t('clone.hint')}</p>

  <form onsubmit={clone}>
    <section class="card">
      <label>
        {t('clone.address')}
        <input class="wide" bind:value={address} placeholder={t('clone.addressExample')} disabled={cloning} required />
      </label>
      <label>
        {t('clone.folder')}
        <span class="row">
          <input class="wide" value={folder} placeholder={t('clone.folderNone')} readonly />
          <button type="button" disabled={cloning} onclick={pick}>{t('clone.choose')}</button>
        </span>
      </label>
      <p class="muted">{t('clone.folderHint')}</p>
      <div role="status">{#if target}<PathLine label={t('clone.target')} path={target} />{/if}</div>
      {#if gitMissing}
        <p>{t('clone.gitMissing')}</p>
        <button type="button" onclick={() => attempt(() => app().DownloadGit())}>{t('version.downloadGit')}</button>
      {/if}
    </section>

    {#if cloning}<p role="status">{t('clone.busy')}</p>{/if}
    <div class="row">
      <button class="primary" disabled={cloning || gitMissing || !address.trim() || !folder}>{t('clone.start')}</button>
      <button type="button" onclick={cancel}>{t('cancel')}</button>
    </div>
  </form>
</div>

<style>
  label {
    display: block;
    margin-bottom: var(--gap);
  }

  .wide {
    flex: 1;
    width: 100%;
    min-width: 0;
  }
</style>
