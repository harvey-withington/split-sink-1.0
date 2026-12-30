<script lang="ts">
  import { app, type Account, type Folder } from '../lib/bridge'
  import { placeOf } from '../lib/accounts'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt, confirmAction } from '../lib/ui.svelte'
  import Conflicts from './Conflicts.svelte'
  import FileList from './FileList.svelte'
  import ProblemText from './ProblemText.svelte'

  // What is going on with a folder that has a destination: nothing, mostly.
  interface Props {
    root: string
    folder: Folder
    accounts: Account[]
    /** It isn't where the project says it is. */
    missing?: boolean
  }

  let { root, folder, accounts, missing = false }: Props = $props()

  const progress = $derived(folder.progress)
  const problem = $derived(folder.problem)
  const place = $derived(placeOf(accounts, folder.account))
  /** The user has to say what happened to the whole folder. */
  const lost = $derived(folder.emptied || (problem?.code === 'folderMissing' ? 'here' : ''))

  const find = () =>
    attempt(async () => {
      const found = await app().PickFolder(t('folder.findTitle', { path: folder.path }), root)
      if (!found) return
      await app().MoveFolder(root, folder.path, found)
      await app().Sync(root, '')
    })

  const restore = () => attempt(() => app().Settle(root, folder.path, 'restore'))

  async function deleteToo(): Promise<void> {
    const here = lost === 'there'
    const yes = await confirmAction({
      title: t(here ? 'folder.deleteHereTitle' : 'folder.deleteThereTitle', { path: folder.path, place }),
      message: t(here ? 'folder.deleteHereMessage' : 'folder.deleteThereMessage', { place }),
      confirmLabel: t('folder.delete'),
      danger: true,
    })
    if (yes) await attempt(() => app().Settle(root, folder.path, 'delete'))
  }

  async function stopTracking(): Promise<void> {
    const yes = await confirmAction({
      title: t('folder.stopTrackingTitle', { path: folder.path }),
      message: t('folder.stopTrackingMessage'),
      confirmLabel: t('folder.stopTracking'),
      danger: true,
    })
    if (yes) await attempt(() => app().StopTracking(root, folder.path))
  }
</script>

{#if folder.status === 'syncing'}
  <progress
    aria-label={t('folder.progressLabel', { path: folder.path })}
    value={progress.totalBytes ? progress.bytes / progress.totalBytes : undefined}
  ></progress>
  <p class="muted">
    {progress.totalFiles
      ? t('folder.progress', {
          files: progress.files,
          totalFiles: progress.totalFiles,
          bytes: formatBytes(progress.bytes),
          totalBytes: formatBytes(progress.totalBytes),
        })
      : t('folder.checking')}
  </p>
{/if}

{#if problem}<ProblemText {problem} />{/if}

{#if lost}
  {#if folder.emptied}<p>{t(folder.emptied === 'here' ? 'folder.emptiedHere' : 'folder.emptiedThere', { place })}</p>{/if}
  <div class="row">
    <button onclick={restore}>{t(lost === 'here' ? 'folder.bringBack' : 'folder.uploadAgain')}</button>
    {#if problem}<button onclick={find}>{t('folder.find')}</button>{/if}
    <button onclick={deleteToo}>{t(lost === 'here' ? 'folder.deleteThere' : 'folder.deleteHere', { place })}</button>
  </div>
{:else if missing && folder.to === 'cloud' && (folder.status === 'idle' || folder.status === 'synced') && !problem}
  <!-- As it should be on a new PC. If the folder was here before, Sync asks where it went. -->
  <p class="muted">{t('folder.notHereYet', { place })}</p>
{:else if missing && (folder.to === 'nowhere' || problem?.code === 'noDriveFolder')}
  <!-- Sync can't tell whether it was renamed. -->
  {#if !problem}<p class="muted">{t('folder.notHere')}</p>{/if}
  <button onclick={find}>{t('folder.find')}</button>
{/if}

{#if folder.conflicts.length > 0}<Conflicts {root} folder={folder.path} files={folder.conflicts} {place} />{/if}

{#if folder.inUse.length > 0}
  <FileList title={tn('folder.inUse', folder.inUse.length)} folder={fullPath(root, folder.path)} files={folder.inUse} />
{/if}

{#if folder.tracked > 0}
  <p class="row">
    <span>{tn('folder.tracked', folder.tracked)}</span>
    {#if folder.to === 'cloud'}
      <span class="muted">{t('folder.trackedCloud', { place })}</span>
    {:else}
      <button onclick={stopTracking}>{t('folder.stopTrackingEllipsis')}</button>
    {/if}
  </p>
{/if}

<style>
  progress {
    display: block;
    width: 100%;
    height: 6px;
    overflow: hidden;
    border: none;
    border-radius: 3px;
    background: var(--bg-subtle-hover);
  }

  /* No total yet: a bar that moves, or the wait looks like nothing. */
  progress:indeterminate {
    background: linear-gradient(90deg, transparent, var(--accent), transparent) no-repeat var(--bg-subtle-hover);
    background-size: 40% 100%;
    animation: looking 1.4s linear infinite;
  }

  @keyframes looking {
    from {
      background-position: -70% 0;
    }
    to {
      background-position: 170% 0;
    }
  }

  progress::-webkit-progress-bar {
    background: none;
  }

  progress::-webkit-progress-value {
    background: var(--accent);
  }

  p {
    margin: 4px 0;
  }
</style>
