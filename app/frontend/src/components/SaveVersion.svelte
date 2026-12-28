<script lang="ts">
  import { app, type Folder, type Version } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt, showToast } from '../lib/ui.svelte'
  import PathActions from './PathActions.svelte'

  interface Props {
    root: string
    /** The project's folders: where they go decides what a version holds. */
    folders: Folder[]
    /** On screen, so worth keeping up to date. */
    active: boolean
    /** The user asked to save a version, so go to the note. */
    asked?: boolean
  }

  let { root, folders, active, asked = false }: Props = $props()

  /** More would slow the window down, and nobody reads that far. */
  const listed = 200

  let version = $state<Version | null>(null)
  let note = $state('')
  let saving = $state(false)
  let needsIdentity = $state(false)
  let name = $state('')
  let email = $state('')
  let noteInput = $state<HTMLInputElement | null>(null)

  const routes = $derived(folders.map((f) => `${f.path} ${f.to} ${f.tracked}`).join('\n'))
  const count = $derived(version?.changes.length ?? 0)

  const load = () =>
    attempt(async () => {
      version = await app().Version(root)
    })

  $effect(() => {
    void routes // again whenever this changes
    if (active) void load()
  })

  $effect(() => {
    if (asked && count > 0) noteInput?.focus()
  })

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    saving = true
    await attempt(async () => {
      if (needsIdentity) await app().SetGitIdentity(name, email)
      const result = await app().SaveVersion(root, note.trim())
      needsIdentity = result.needsIdentity
      if (needsIdentity) return
      note = ''
      if (result.driveUnnamed) showToast(t('version.driveUnnamed'), 'error')
      if (result.pushProblem) showToast(t('version.pushFailed', { detail: result.pushProblem }), 'error')
      else showToast(t(version?.remote ? 'version.savedAndPushed' : 'version.saved'))
    })
    saving = false
    await load()
  }

  const makeRepo = () =>
    attempt(async () => {
      await app().MakeRepo(root)
      await load()
    })
</script>

<!-- Files change while the window is in the background. -->
<svelte:window onfocus={() => active && load()} />

<div>
  <h3>{t('version.title')}</h3>
  {#if version}
    {#if version.gitMissing}
      <p class="muted">{t('version.gitMissing')}</p>
      <button onclick={() => attempt(() => app().DownloadGit())}>{t('version.downloadGit')}</button>
    {:else if !version.repo}
      <p class="muted">{t('version.noRepo')}</p>
      <button onclick={makeRepo}>{t('version.makeRepo')}</button>
    {:else if count === 0}
      <p class="muted">{t('version.nothing')}</p>
    {:else}
      <details>
        <summary>{tn('version.changes', count)}</summary>
        <ul>
          {#each version.changes.slice(0, listed) as change (change.path)}
            <li>
              <span class="muted">{t(`version.${change.kind}`)}</span>
              <span class="path">{change.path}</span>
              {#if change.kind !== 'deleted'}<span class="muted">{formatBytes(change.size)}</span>{/if}
              <PathActions path={fullPath(root, change.path)} />
            </li>
          {/each}
        </ul>
        {#if count > listed}<p class="muted">{t('version.more', { count: count - listed })}</p>{/if}
      </details>
    {/if}

    <form onsubmit={save}>
      {#if needsIdentity}
        <p>{t('version.identity')}</p>
        <div class="row">
          <label>{t('version.name')} <input bind:value={name} required /></label>
          <label>{t('version.email')} <input type="email" bind:value={email} required /></label>
        </div>
      {/if}
      <div class="row">
        <input
          class="note"
          bind:this={noteInput}
          aria-label={t('version.note')}
          placeholder={t('version.note')}
          bind:value={note}
          disabled={!count || saving}
          required
        />
        <button class="primary" disabled={!count || saving || !note.trim()}>
          {saving ? t('version.saving') : t('version.save')}
        </button>
      </div>
      {#if version.repo}
        <p class="muted">{t(version.remote ? 'version.willPush' : 'version.staysHere')}</p>
      {/if}
    </form>
  {/if}
</div>

<style>
  form {
    margin-top: var(--gap);
  }

  .note {
    flex: 1;
    min-width: 200px;
  }
</style>
