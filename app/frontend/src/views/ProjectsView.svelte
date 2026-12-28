<script lang="ts">
  import StatusMark from '../components/StatusMark.svelte'
  import { app, type AppState } from '../lib/bridge'
  import { formatTime } from '../lib/format'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  interface Props {
    state: AppState
    onopen: (root: string) => void
    onsyncto: (folder: string) => void
  }

  let { state: current, onopen, onsyncto }: Props = $props()

  const none = $derived(current.projects.length === 0)

  const pick = () =>
    attempt(async () => {
      const folder = await app().PickFolder(t('projects.pickTitle'), '')
      if (folder) onsyncto(folder)
    })
</script>

<div class="row between">
  <h1>{t('nav.projects')}</h1>
  <div class="row">
    <button disabled={none} onclick={() => attempt(() => app().SyncAll())}>{t('projects.syncAll')}</button>
    <button onclick={() => attempt(() => app().SetPaused(!current.paused))}>
      {current.paused ? t('projects.resume') : t('projects.pause')}
    </button>
    <button class="primary" onclick={pick}>{t('projects.add')}</button>
  </div>
</div>

{#if current.paused}
  <p role="status">{t('projects.paused')}</p>
{/if}

{#if none}
  <section>
    <h2>{t('projects.emptyTitle')}</h2>
    <p class="muted">{t('projects.empty')}</p>
    {#if !current.features.explorerMenu}
      <p class="muted">{t('projects.emptyMenu')}</p>
    {/if}
  </section>
{:else}
  <ul>
    {#each current.projects as project (project.root)}
      <li>
        <button class="project" onclick={() => onopen(project.root)}>
          <span class="row between">
            <strong>{project.name}</strong>
            <StatusMark status={project.status} />
          </span>
          <span class="row between muted">
            <span class="path">{project.root}</span>
            <span>{formatTime(project.lastSync) || t('projects.never')}</span>
          </span>
        </button>
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul {
    display: grid;
    gap: 8px;
    margin: var(--gap) 0 0;
    padding: 0;
    list-style: none;
  }

  .project {
    display: grid;
    gap: 4px;
    width: 100%;
    padding: 12px 16px;
    text-align: left;
  }

  .project:hover {
    border-color: var(--accent);
  }
</style>
