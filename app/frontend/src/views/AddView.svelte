<script lang="ts">
  import PathLine from '../components/PathLine.svelte'
  import TemplateForm from '../components/TemplateForm.svelte'
  import { app, type Account, type Template } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  // Adds a project: a folder as it is or, with an address, one that is cloned
  // to it. The latter is synced at once, which brings its cloud folders. If the
  // folder is a template, a new project is made from it instead.
  interface Props {
    /** Chosen already, such as in Explorer. */
    initial?: string
    accounts: Account[]
    ondone: (root: string) => void
    oncancel: () => void
  }

  let { initial = '', accounts, ondone, oncancel }: Props = $props()

  // svelte-ignore state_referenced_locally
  let folder = $state(initial)
  let address = $state('')
  /** The project folder that cloning would make. */
  let target = $state('')
  let adding = $state(false)
  let gitMissing = $state(false)
  let template = $state<Template | null>(null)
  /** The user wants the template folder itself. */
  let asIs = $state(false)

  const cloning = $derived(address.trim() !== '')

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
      const found = from && to ? await app().CloneFolder(from, to) : ''
      if (from === address.trim() && to === folder) target = found // or it has changed since
    })
  })

  $effect(() => {
    const chosen = folder
    template = null
    asIs = false
    void attempt(async () => {
      const found = chosen ? await app().Template(chosen) : null
      if (chosen === folder) template = found
    })
  })

  const pick = () =>
    attempt(async () => {
      folder = (await app().PickFolder(t('add.folderTitle'), folder)) || folder
    })

  async function add(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    adding = true
    let root = ''
    await attempt(async () => {
      root = cloning ? await app().CloneProject(address.trim(), folder) : await app().AddProject(folder)
      if (!cloning) await app().Suggest(root)
    })
    adding = false
    if (root) ondone(root) // or it was cancelled
  }

  const cancel = () => (adding && cloning ? attempt(() => app().CancelClone()) : oncancel())
</script>

<!-- Git may have been installed meanwhile. -->
<svelte:window onfocus={checkGit} />

<div class="page">
  <h1>{t('add.title')}</h1>

  <label>
    {t('add.folder')}
    <span class="row">
      <input class="wide" value={folder} placeholder={t('add.folderNone')} readonly />
      <button type="button" class={{ primary: !folder }} disabled={adding} onclick={pick}>{t('add.choose')}</button>
    </span>
  </label>
  <p class="muted">{t('add.folderHint')}</p>

  {#if template && !asIs}
    <TemplateForm {folder} {template} {accounts} {ondone} {oncancel} />
    <p class="as-is"><button onclick={() => (asIs = true)}>{t('template.asIs')}</button></p>
  {:else}
  <form onsubmit={add}>
    <label>
      {t('add.address')}
      <input class="wide" bind:value={address} placeholder={t('clone.addressExample')} disabled={adding} />
    </label>
    <p class="muted">{t('add.addressHint')}</p>

    <div role="status">
      {#if target}<PathLine label={t('add.target')} path={target} />{/if}
      {#if adding && cloning}<p>{t('add.busy')}</p>{/if}
    </div>
    {#if cloning && gitMissing}
      <p>{t('add.gitMissing')}</p>
      <button type="button" onclick={() => attempt(() => app().DownloadGit())}>{t('git.download')}</button>
    {/if}
    <div class="row">
      <button class="primary" disabled={adding || !folder || (cloning && gitMissing)}>{t('add.start')}</button>
      <button type="button" onclick={cancel}>{t('cancel')}</button>
    </div>
  </form>
  {/if}
</div>

<style>
  label {
    display: block;
  }

  h1 {
    margin-bottom: var(--gap);
  }

  .as-is {
    margin-top: calc(var(--gap) * 1.5);
  }

  .muted {
    margin: 4px 0 calc(var(--gap) * 1.5);
  }

  .wide {
    flex: 1;
    width: 100%;
    min-width: 0;
  }
</style>
