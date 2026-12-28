<script lang="ts">
  import { app, isBusy, type Folder } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt, confirmAction } from '../lib/ui.svelte'
  import FileList from './FileList.svelte'
  import ProblemText from './ProblemText.svelte'

  // What is going on with a folder that has a destination: nothing, mostly.
  interface Props {
    root: string
    folder: Folder
    /** It isn't where the project says it is. */
    missing?: boolean
  }

  let { root, folder, missing = false }: Props = $props()

  const full = $derived(fullPath(root, folder.path))
  const progress = $derived(folder.progress)
  /** Seen to be missing, unless a download is seeing to that. */
  const gone = $derived(missing && !['queued', 'syncing', 'downloading', 'downloaded'].includes(folder.status))
  const problem = $derived(folder.problem)

  const find = () =>
    attempt(async () => {
      const found = await app().PickFolder(t('folder.findTitle', { path: folder.path }), root)
      if (!found) return
      await app().MoveFolder(root, folder.path, found)
      await app().Sync(root)
    })

  const download = () => attempt(() => app().Download(root, folder.path))

  async function uploadAnyway(): Promise<void> {
    const yes = await confirmAction({
      title: t('folder.uploadAnywayTitle', { path: folder.path }),
      message: t('folder.uploadAnywayMessage'),
      confirmLabel: t('folder.uploadAnyway'),
      danger: true,
    })
    if (yes) await attempt(() => app().UploadAnyway(root, folder.path))
  }

  async function stopTracking(): Promise<void> {
    const yes = await confirmAction({
      title: t('folder.stopTrackingTitle', { path: folder.path }),
      message: t(folder.to === 'cloud' ? 'folder.stopTrackingCloud' : 'folder.stopTrackingNowhere'),
      confirmLabel: t('folder.stopTracking'),
      danger: true,
    })
    if (yes) await attempt(() => app().StopTracking(root, folder.path))
  }
</script>

{#if isBusy(folder.status)}
  <progress
    aria-label={t(folder.status === 'syncing' ? 'folder.progressLabel' : 'folder.downloadLabel', { path: folder.path })}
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

{#if problem}
  <ProblemText {problem} />
{:else if gone}
  <!-- Not an error: right after a clone, this is how it should be. -->
  <p class="muted">{t(folder.to === 'cloud' ? 'problem.folderMissing' : 'folder.notHere')}</p>
{/if}

{#if gone || problem?.code === 'folderMissing'}
  <div class="row">
    {#if folder.to === 'cloud'}
      <button disabled={!folder.inDrive} onclick={download}>{t('folder.download')}</button>
    {/if}
    <button onclick={find}>{t('folder.find')}</button>
  </div>
  {#if folder.to === 'cloud' && !folder.inDrive}<p class="muted">{t('problem.noDriveFolder')}</p>{/if}
{/if}

{#if folder.newer.length > 0}
  <FileList title={tn('folder.newer', folder.newer.length)} folder={full} files={folder.newer} />
  <button onclick={uploadAnyway}>{t('folder.uploadAnywayEllipsis')}</button>
{/if}

{#if folder.inUse.length > 0}
  <FileList title={tn('folder.inUse', folder.inUse.length)} folder={full} files={folder.inUse} />
{/if}

{#if folder.differs.length > 0}
  <FileList title={tn('folder.differs', folder.differs.length)} folder={full} files={folder.differs} />
{/if}

{#if folder.tracked > 0}
  <p class="row">
    <span>{tn('folder.tracked', folder.tracked)}</span>
    <button onclick={stopTracking}>{t('folder.stopTrackingEllipsis')}</button>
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
