<script lang="ts">
  import FolderGit from '@lucide/svelte/icons/folder-git-2'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Pause from '@lucide/svelte/icons/pause'
  import Play from '@lucide/svelte/icons/play'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Search from '@lucide/svelte/icons/search'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import FoldToolbar from '../components/FoldToolbar.svelte'
  import ProjectCard from '../components/ProjectCard.svelte'
  import type { Accordion } from '../lib/accordion.svelte'
  import { app, type AppState, type Project } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { pathKey } from '../lib/tree'
  import { attempt } from '../lib/ui.svelte'

  interface Props {
    state: AppState
    /** Which projects are open, by the pathKey of their folder. */
    folds: Accordion
    /** The project to bring into view. */
    target: { root: string; at: 'project' | 'version' } | null
    onadded: (root: string) => void
    onclone: () => void
    onconnect: () => void
  }

  let { state: current, folds, target, onadded, onclone, onconnect }: Props = $props()

  let query = $state('')
  let onlyProblems = $state(false)

  const needsAttention = (project: Project) => project.status === 'failed' || project.problems.length > 0

  const none = $derived(current.projects.length === 0)
  const troubled = $derived(current.projects.filter(needsAttention).length)
  const shown = $derived.by(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean)
    return current.projects
      .filter((project) => !(onlyProblems && troubled > 0) || needsAttention(project))
      .filter((project) => words.every((word) => `${project.name} ${project.root}`.toLowerCase().includes(word)))
      .sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }))
  })
  const ids = $derived(shown.map((project) => pathKey(project.root)))

  $effect(() => {
    if (!target) return
    query = ''
    onlyProblems = false
  })

  const pick = () =>
    attempt(async () => {
      const folder = await app().PickFolder(t('projects.pickTitle'), '')
      if (folder) onadded(await app().AddProject(folder))
    })
</script>

<div class="view">
  <header>
    <div class="row between">
      <h1>{t('nav.projects')}</h1>
      <div class="row">
        <button disabled={none} onclick={() => attempt(() => app().SyncAll())}>
          <RefreshCw size={15} />{t('projects.syncAll')}
        </button>
        <button onclick={() => attempt(() => app().SetPaused(!current.paused))}>
          {#if current.paused}<Play size={15} />{t('projects.resume')}{:else}<Pause size={15} />{t('projects.pause')}{/if}
        </button>
        <button onclick={onclone}><FolderGit size={15} />{t('projects.clone')}</button>
        <button class="primary" onclick={pick}><FolderPlus size={15} />{t('projects.add')}</button>
      </div>
    </div>
    <div class="tools">
      <label class="search">
        <Search size={15} />
        <input
          type="search"
          aria-label={t('projects.search')}
          placeholder={t('projects.search')}
          disabled={none}
          bind:value={query}
        />
      </label>
      <button
        class="filter"
        disabled={troubled === 0}
        aria-pressed={onlyProblems && troubled > 0}
        title={troubled === 0 ? t('projects.noAttention') : undefined}
        onclick={() => (onlyProblems = !onlyProblems)}
      >
        <TriangleAlert size={15} />{t('projects.attention', { count: troubled })}
      </button>
      <span class="spacer"></span>
      <FoldToolbar
        single={folds.single}
        disabled={shown.length === 0}
        onexpand={() => folds.expandAll(ids)}
        oncollapse={() => folds.collapseAll(ids)}
        ontogglemode={() => folds.toggleMode(ids)}
      />
    </div>
    {#if current.paused}<p role="status">{t('projects.paused')}</p>{/if}
  </header>

  <div class="scroll">
    {#each shown as project (project.root)}
      <ProjectCard
        {project}
        accounts={current.accounts}
        open={folds.isOpen(pathKey(project.root))}
        reveal={target && pathKey(target.root) === pathKey(project.root) ? target.at : undefined}
        ontoggle={() => folds.toggle(pathKey(project.root), ids)}
        {onconnect}
      />
    {:else}
      <div class="empty">
        {#if none}
          <h2>{t('projects.emptyTitle')}</h2>
          <p class="muted">{t('projects.empty')}</p>
          <p class="muted">{t(current.features.explorerMenu ? 'projects.emptyMenuOn' : 'projects.emptyMenu')}</p>
        {:else}
          <p class="muted">{t('projects.noMatch')}</p>
        {/if}
      </div>
    {/each}
  </div>
</div>

<style>
  .view {
    display: flex;
    flex-direction: column;
    height: 100%;
  }

  header {
    padding: 22px 28px 14px;
  }

  .tools {
    display: flex;
    align-items: center;
    gap: var(--gap);
    margin-top: 14px;
  }

  .search {
    position: relative;
    flex: 0 1 420px;
    color: var(--text-secondary);
  }

  .search > :global(svg) {
    position: absolute;
    top: 50%;
    left: 11px;
    transform: translateY(-50%);
  }

  .search input {
    width: 100%;
    padding-left: 36px;
    border-radius: 8px;
    background: var(--bg-elevated);
  }

  .filter {
    white-space: nowrap;
  }

  .filter[aria-pressed='true'] {
    border-color: var(--accent);
    background: var(--accent-glow-3);
    color: var(--accent-light);
  }

  .spacer {
    flex: 1;
  }

  .scroll {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 8px;
    min-height: 0;
    padding: 2px 28px 28px;
    overflow-y: auto;
  }

  .scroll > :global(section) {
    flex: none;
  }

  .empty {
    max-width: 440px;
    margin: auto;
    text-align: center;
  }
</style>
