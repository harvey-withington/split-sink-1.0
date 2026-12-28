<script lang="ts">
  import { app, type Folder } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { attempt, confirmAction } from '../lib/ui.svelte'
  import ProblemText from './ProblemText.svelte'

  // What is going on with a folder that has a destination: nothing, mostly.
  interface Props {
    root: string
    folder: Folder
    /** It isn't where the project says it is. */
    missing?: boolean
  }

  let { root, folder, missing = false }: Props = $props()

  const progress = $derived(folder.progress)
  const problem = $derived(folder.problem ?? (missing ? { code: 'folderMissing' as const, detail: '' } : null))

  const find = () =>
    attempt(async () => {
      const found = await app().PickFolder(t('folder.findTitle', { path: folder.path }), root)
      if (!found) return
      await app().MoveFolder(root, folder.path, found)
      await app().Sync(root)
    })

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

{#if problem}
  <ProblemText {problem} />
  {#if problem.code === 'folderMissing'}<button onclick={find}>{t('folder.find')}</button>{/if}
{/if}

{#if folder.inUse.length > 0}
  <details>
    <summary>{tn('folder.inUse', folder.inUse.length)}</summary>
    <ul>
      {#each folder.inUse as file (file)}<li class="path">{file}</li>{/each}
    </ul>
  </details>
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
