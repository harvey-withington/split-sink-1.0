<script lang="ts">
  import { untrack } from 'svelte'
  import { app, type Change, type Changes, type Project } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn, type MessageKey } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt, oneAtATime } from '../lib/ui.svelte'
  import OnlineCopy from './OnlineCopy.svelte'
  import PathActions from './PathActions.svelte'

  // What the next sync saves in git, with room for a note about it.
  interface Props {
    project: Project
    /** On screen, so worth keeping up to date. */
    active: boolean
    note: string
    onsync: () => void
  }

  let { project, active, note = $bindable(), onsync }: Props = $props()

  /** More would slow the window down, and nobody reads that far. */
  const listed = 200

  let changes = $state<Changes | null>(null)

  /** Where the folders go decides what git gets, and a sync changes it all. */
  const affects = $derived([project.status, ...project.folders.map((f) => `${f.path} ${f.to} ${f.tracked}`)].join('\n'))
  const count = $derived(changes?.files.length ?? 0)
  const folderCount = $derived(changes?.files.filter((change) => change.folder).length ?? 0)
  const summary = $derived(
    [
      count > folderCount && tn('git.changes', count - folderCount),
      folderCount > 0 && tn('git.folderChanges', folderCount),
    ]
      .filter(Boolean)
      .join(', '),
  )

  function label({ folder, kind }: Change): MessageKey {
    if (folder) return kind === 'deleted' ? 'git.deletedFolder' : 'git.addedFolder'
    return `git.${kind}`
  }

  // Each look takes several git commands, which a sync has to wait for.
  const load = oneAtATime(() =>
    attempt(async () => {
      changes = await app().Changes(project.root)
    }),
  )

  $effect(() => {
    void affects // again whenever this changes, but not for all of a sync's progress
    if (active) untrack(() => void load())
  })

  const makeRepo = () =>
    attempt(async () => {
      await app().MakeRepo(project.root)
      await load()
    })

  function submit(event: SubmitEvent): void {
    event.preventDefault()
    onsync()
  }
</script>

<!-- Files change while the window is in the background. -->
<svelte:window onfocus={() => active && load()} />

<div>
  <h3>{t('git.title')}</h3>
  {#if changes?.gitMissing}
    <p class="muted">{t('git.missing')}</p>
    <button onclick={() => attempt(() => app().DownloadGit())}>{t('git.download')}</button>
  {:else if changes && !changes.repo}
    <p class="muted">{t('git.noRepo')}</p>
    <button onclick={makeRepo}>{t('git.makeRepo')}</button>
  {:else if changes}
    {#if count === 0}
      <p class="muted">{t('git.nothing')}</p>
    {:else}
      <details>
        <summary>{summary}</summary>
        <ul>
          {#each changes.files.slice(0, listed) as change (`${change.folder} ${change.path}`)}
            <li>
              <span class="muted">{t(label(change))}</span>
              <span class="path">{change.path}</span>
              {#if change.kind !== 'deleted' && !change.folder}<span class="muted">{formatBytes(change.size)}</span>{/if}
              <PathActions path={fullPath(project.root, change.path)} />
            </li>
          {/each}
        </ul>
        {#if count > listed}<p class="muted">{t('files.more', { count: count - listed })}</p>{/if}
      </details>
      <form onsubmit={submit}>
        <input aria-label={t('git.note')} placeholder={t('git.note')} bind:value={note} />
      </form>
    {/if}
    <OnlineCopy {project} address={changes.online} onThisPC={changes.onThisPC} onconnected={load} />
  {/if}
</div>

<style>
  form {
    margin-top: var(--gap);
  }

  input {
    width: min(480px, 100%);
  }
</style>
