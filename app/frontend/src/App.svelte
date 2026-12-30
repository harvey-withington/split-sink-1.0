<script lang="ts">
  import { onMount } from 'svelte'
  import ConfirmDialog from './components/ConfirmDialog.svelte'
  import Rail from './components/Rail.svelte'
  import Toasts from './components/Toasts.svelte'
  import { Accordion } from './lib/accordion.svelte'
  import { app, onFolderDrop, onState, type AppState, type Request } from './lib/bridge'
  import { pathKey } from './lib/tree'
  import { attempt, showToast } from './lib/ui.svelte'
  import AddView from './views/AddView.svelte'
  import NoticeView from './views/NoticeView.svelte'
  import ProjectsView from './views/ProjectsView.svelte'
  import SettingsDialog, { type SettingsTab } from './views/SettingsDialog.svelte'
  import SyncToView from './views/SyncToView.svelte'

  type View =
    | { name: 'projects'; target: string | null }
    | { name: 'add'; folder: string }
    | { name: 'syncTo'; folder: string }
    | { name: 'notice'; request: Request }

  let current = $state<AppState | null>(null)
  let view = $state<View>({ name: 'projects', target: null })
  let settings = $state<SettingsTab | null>(null)
  let handled = 0

  const folds = new Accordion('split-sink-project-fold-mode')

  function receive(next: AppState): void {
    current = next
    if (next.request && next.request.id > handled) {
      handled = next.request.id
      settings = null
      answer(next.request)
    }
  }

  function answer(request: Request): void {
    switch (request.kind) {
      case 'add':
        view = { name: 'add', folder: request.path }
        return
      case 'syncTo':
        return syncTo(request.path)
      case 'project':
      case 'problem':
        if (request.detail) showToast(request.detail, request.kind === 'problem' ? 'error' : 'info')
        return request.path ? openProject(request.path) : openProjects()
      default:
        view = { name: 'notice', request }
    }
  }

  const refresh = () => attempt(async () => receive(await app().State()))

  function openProject(root: string): void {
    folds.open(pathKey(root), current?.projects.map((project) => pathKey(project.root)) ?? [])
    view = { name: 'projects', target: root }
  }

  function openProjects(): void {
    view = { name: 'projects', target: null }
  }

  function syncTo(folder: string): void {
    view = { name: 'syncTo', folder }
  }

  const addDropped = (folders: string[]) =>
    attempt(async () => {
      for (const folder of folders) openProject(await app().AddProject(folder))
    })

  onMount(() => {
    void refresh()
    const stops = [onState(receive), onFolderDrop(addDropped)]
    return () => stops.forEach((stop) => stop())
  })
</script>

<!-- Settings can change outside the window, such as a new google-client.json. -->
<svelte:window onfocus={refresh} />

<div class="shell">
  <Rail settingsOpen={settings !== null} onprojects={openProjects} onsettings={() => (settings = 'general')} />
  <main>
    {#if current}
      {#if view.name === 'syncTo'}
        {#key view.folder}
          <SyncToView state={current} folder={view.folder} ondone={openProject} oncancel={openProjects} />
        {/key}
      {:else if view.name === 'add'}
        {#key view.folder}
          <AddView initial={view.folder} accounts={current.accounts} ondone={openProject} oncancel={openProjects} />
        {/key}
      {:else if view.name === 'notice'}
        <NoticeView request={view.request} onsyncto={syncTo} ondone={openProject} oncancel={openProjects} />
      {:else}
        <ProjectsView
          state={current}
          {folds}
          target={view.target}
          onadd={() => (view = { name: 'add', folder: '' })}
          onsettings={(tab) => (settings = tab)}
        />
      {/if}
    {/if}
  </main>
</div>

<!-- Outside an open dialog nothing can be clicked, so messages go in it. -->
{#if current && settings}
  <SettingsDialog state={current} tab={settings} onclose={() => (settings = null)}><Toasts /></SettingsDialog>
{:else}
  <Toasts />
{/if}
<ConfirmDialog />

<style>
  .shell {
    display: flex;
    height: 100vh;
  }

  main {
    flex: 1;
    min-width: 0;
    border-left: 1px solid var(--border-muted);
    background: var(--bg-surface);
  }
</style>
