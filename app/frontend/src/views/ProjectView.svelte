<script lang="ts">
  import { onMount } from 'svelte'
  import DestinationSelect from '../components/DestinationSelect.svelte'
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
    accounts: string[]
    onsettings: () => void
    onsyncto: (folder: string) => void
    onback: () => void
  }

  let { project, accounts, onsettings, onsyncto, onback }: Props = $props()

  let subfolders = $state<string[]>([])

  const routed = $derived(new Set(project.folders.map((folder) => folder.path.toLowerCase())))
  const inGit = $derived(subfolders.filter((path) => !routed.has(path.toLowerCase())))
  const toCloud = $derived(project.folders.some((folder) => folder.to === 'cloud'))

  const load = () =>
    attempt(async () => {
      subfolders = await app().Subfolders(project.root)
    })

  onMount(() => void load())

  const busy = $derived(project.status === 'syncing')
  const lastSync = $derived(formatTime(project.lastSync))

  const pick = () =>
    attempt(async () => {
      const folder = await app().PickFolder(t('project.deeperTitle'), project.root)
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

<!-- Folders come and go while the window is in the background. -->
<svelte:window onfocus={load} />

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
  <h2>{t('project.folders')}</h2>
  <p class="muted">{t('project.foldersHint')}</p>
  {#each project.folders as folder (folder.path)}
    <FolderRow {project} {folder} {accounts} />
  {/each}
  {#each inGit as path (path)}
    <div class="row between folder">
      <strong class="path">{path}</strong>
      <DestinationSelect {project} {accounts} {path} to="git" account="" />
    </div>
  {/each}
  {#if project.folders.length + inGit.length === 0}
    <p class="muted">{t('project.noFolders')}</p>
  {/if}
  <p class="muted">{t('project.restToGit')}</p>
  <div class="row">
    <button onclick={pick}>{t('project.deeper')}</button>
    {#if accounts.length === 0}
      <button onclick={onsettings}>{t('account.connect')}</button>
    {/if}
  </div>
  {#if toCloud}<p class="muted">{t('project.syncHint')}</p>{/if}
</section>
<SaveVersion root={project.root} folders={project.folders} />

<div class="row">
  <button disabled={busy} onclick={forget}>{t('project.forgetEllipsis')}</button>
  {#if busy}<span class="muted">{t('project.forgetBusy')}</span>{/if}
</div>

<style>
  .folder {
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
  }
</style>
