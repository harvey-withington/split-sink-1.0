<script lang="ts">
  import { app, type Folder, type Project } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { attempt, confirmAction } from '../lib/ui.svelte'
  import ProblemText from './ProblemText.svelte'
  import StatusMark from './StatusMark.svelte'

  interface Props {
    project: Project
    folder: Folder
    onsyncto: (folder: string) => void
  }

  let { project, folder, onsyncto }: Props = $props()

  const progress = $derived(folder.progress)
  const place = $derived(folder.to === 'cloud' ? t('to.cloud', { account: folder.account }) : t('to.nowhere'))
  const onDisk = $derived(`${project.root}\\${folder.path.replaceAll('/', '\\')}`)

  const find = () =>
    attempt(async () => {
      const found = await app().PickFolder(t('folder.findTitle', { path: folder.path }), project.root)
      if (!found) return
      await app().MoveFolder(project.root, folder.path, found)
      await app().Sync(project.root)
    })

  async function stopTracking(): Promise<void> {
    const yes = await confirmAction({
      title: t('folder.stopTrackingTitle', { path: folder.path }),
      message: t(folder.to === 'cloud' ? 'folder.stopTrackingCloud' : 'folder.stopTrackingNowhere'),
      confirmLabel: t('folder.stopTracking'),
      danger: true,
    })
    if (yes) await attempt(() => app().StopTracking(project.root, folder.path))
  }
</script>

<div class="folder">
  <div class="row between">
    <span><strong class="path">{folder.path}</strong> <span class="muted">→ {place}</span></span>
    <span class="row">
      <!-- Nothing happens to a folder that goes nowhere, so it has no status. -->
      {#if folder.to === 'cloud'}<StatusMark status={folder.status} />{/if}
      <button aria-label={t('folder.changeLabel', { path: folder.path })} onclick={() => onsyncto(onDisk)}>
        {t('folder.change')}
      </button>
    </span>
  </div>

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

  {#if folder.problem}
    <ProblemText problem={folder.problem} />
    {#if folder.problem.code === 'folderMissing'}
      <button onclick={find}>{t('folder.find')}</button>
    {/if}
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
</div>

<style>
  .folder {
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
  }

  progress {
    width: 100%;
    accent-color: var(--accent);
  }
</style>
