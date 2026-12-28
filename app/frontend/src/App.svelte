<script lang="ts">
  import { onMount } from 'svelte'
  import ConfirmDialog from './components/ConfirmDialog.svelte'
  import Toasts from './components/Toasts.svelte'
  import { app, onState, type AppState, type Request } from './lib/bridge'
  import { t } from './lib/i18n'
  import { attempt, showToast } from './lib/ui.svelte'
  import NoticeView from './views/NoticeView.svelte'
  import ProjectsView from './views/ProjectsView.svelte'
  import ProjectView from './views/ProjectView.svelte'
  import SettingsView from './views/SettingsView.svelte'
  import SyncToView from './views/SyncToView.svelte'

  type View =
    | { name: 'projects' }
    | { name: 'settings' }
    | { name: 'project'; root: string }
    | { name: 'syncTo'; folder: string }
    | { name: 'notice'; request: Request }

  let current = $state<AppState | null>(null)
  let view = $state<View>({ name: 'projects' })
  let handled = 0

  const project = $derived.by(() => {
    if (view.name !== 'project') return undefined
    const root = view.root.toLowerCase()
    return current?.projects.find((p) => p.root.toLowerCase() === root)
  })

  function receive(next: AppState): void {
    current = next
    if (next.request && next.request.id > handled) {
      handled = next.request.id
      view = viewFor(next.request)
    }
  }

  function viewFor(request: Request): View {
    switch (request.kind) {
      case 'syncTo':
        return { name: 'syncTo', folder: request.path }
      case 'project':
        return { name: 'project', root: request.path }
      case 'problem':
        showToast(request.detail, 'error')
        return { name: 'projects' }
      default:
        return { name: 'notice', request }
    }
  }

  const refresh = () => attempt(async () => receive(await app().State()))
  const openProject = (root: string) => (view = { name: 'project', root })
  const openProjects = () => (view = { name: 'projects' })
  const syncTo = (folder: string) => (view = { name: 'syncTo', folder })

  onMount(() => {
    void refresh()
    return onState(receive)
  })
</script>

<!-- Settings can change outside the window, such as a new google-client.json. -->
<svelte:window onfocus={refresh} />

<header>
  <strong>{t('title')}</strong>
  <nav>
    <button aria-current={view.name !== 'settings' ? 'page' : undefined} onclick={openProjects}>
      {t('nav.projects')}
    </button>
    <button aria-current={view.name === 'settings' ? 'page' : undefined} onclick={() => (view = { name: 'settings' })}>
      {t('nav.settings')}
    </button>
  </nav>
</header>

<main>
  {#if current}
    {#if view.name === 'settings'}
      <SettingsView state={current} />
    {:else if view.name === 'syncTo'}
      {#key view.folder}
        <SyncToView state={current} folder={view.folder} ondone={openProject} oncancel={openProjects} />
      {/key}
    {:else if view.name === 'notice'}
      <NoticeView request={view.request} onsyncto={syncTo} ondone={openProject} oncancel={openProjects} />
    {:else if project}
      {#key project.root}
        <ProjectView
          {project}
          accounts={current.accounts}
          onsettings={() => (view = { name: 'settings' })}
          onsyncto={syncTo}
          onback={openProjects}
        />
      {/key}
    {:else}
      <ProjectsView state={current} onopen={openProject} />
    {/if}
  {/if}
</main>

<ConfirmDialog />
<Toasts />

<style>
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 10px 20px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }

  nav button {
    border-color: transparent;
  }

  nav button[aria-current] {
    border-bottom-color: var(--accent);
    border-radius: 0;
    font-weight: 600;
  }

  main {
    max-width: 760px;
    margin: 0 auto;
    padding: 20px;
  }
</style>
