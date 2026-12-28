<script lang="ts">
  import FolderRow from '../components/FolderRow.svelte'
  import ProblemText from '../components/ProblemText.svelte'
  import SaveVersion from '../components/SaveVersion.svelte'
  import StatusMark from '../components/StatusMark.svelte'
  import { app, type Project } from '../lib/bridge'
  import { formatTime } from '../lib/format'
  import { t } from '../lib/i18n'
  import { attempt, confirmAction } from '../lib/ui.svelte'

  interface Props {
    project: Project
    onsyncto: (folder: string) => void
    onback: () => void
  }

  let { project, onsyncto, onback }: Props = $props()

  const busy = $derived(project.status === 'syncing')
  const lastSync = $derived(formatTime(project.lastSync))

  const pick = () =>
    attempt(async () => {
      const folder = await app().PickFolder(t('projects.pickTitle'), project.root)
      if (folder) onsyncto(folder)
    })

  async function forget(): Promise<void> {
    const yes = await confirmAction({
      title: t('project.forgetTitle', { name: project.name }),
      message: t('project.forgetMessage'),
      confirmLabel: t('project.forget'),
    })
    if (yes && (await attempt(() => app().Forget(project.root)))) onback()
  }
</script>

<div class="row between">
  <h1>{project.name}</h1>
  <button class="primary" onclick={() => attempt(() => app().Sync(project.root))}>{t('project.syncNow')}</button>
</div>
<p class="muted path">{project.root}</p>
<p class="row">
  <StatusMark status={project.status} />
  <span class="muted">{lastSync ? t('project.lastSync', { time: lastSync }) : t('projects.never')}</span>
</p>

{#each project.problems as problem (problem.code + problem.detail)}
  <ProblemText {problem} />
{/each}

<section>
  <div class="row between">
    <h2>{t('project.folders')}</h2>
    <button onclick={pick}>{t('project.addFolder')}</button>
  </div>
  {#each project.folders as folder (folder.path)}
    <FolderRow {project} {folder} {onsyncto} />
  {:else}
    <p class="muted">{t('project.noFolders')}</p>
  {/each}
  <p class="muted">{t('project.restToGit')}</p>
</section>

<SaveVersion root={project.root} folders={project.folders} />

<div class="row">
  <button disabled={busy} onclick={forget}>{t('project.forgetEllipsis')}</button>
  {#if busy}<span class="muted">{t('project.forgetBusy')}</span>{/if}
</div>
