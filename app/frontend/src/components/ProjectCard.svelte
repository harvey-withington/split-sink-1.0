<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import { find } from '../lib/accounts'
  import { app, type Account, type Project, type Suggestion } from '../lib/bridge'
  import { onScreen } from '../lib/attachments'
  import { formatTime } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { attempt, confirmAction, showToast } from '../lib/ui.svelte'
  import Conflicts from './Conflicts.svelte'
  import FileList from './FileList.svelte'
  import FolderTree from './FolderTree.svelte'
  import GitChanges from './GitChanges.svelte'
  import PathActions from './PathActions.svelte'
  import ProblemText from './ProblemText.svelte'
  import ProjectGone from './ProjectGone.svelte'
  import Suggestions from './Suggestions.svelte'
  import StatusMark from './StatusMark.svelte'

  // One project: a line that sums it up, and all of it once it is open. The
  // rest is made when it is first seen open, and only hidden after that, so
  // hundreds of projects cost no more than their lines.
  interface Props {
    project: Project
    accounts: Account[]
    suggestions: Suggestion[]
    open: boolean
    /** Bring it into view. */
    reveal: boolean
    ontoggle: () => void
    onsettings: (tab: 'accounts' | 'git') => void
  }

  let { project, accounts, suggestions, open, reveal, ontoggle, onsettings }: Props = $props()

  const uid = $props.id()
  let card = $state<HTMLElement | null>(null)
  let visible = $state(false)
  let made = $state(false)
  let note = $state('')

  const active = $derived(open && visible)
  const busy = $derived(project.status === 'syncing')
  /** Accounts that the project names and this PC has no login for. */
  const unconnected = $derived([
    ...new Set(project.folders.filter((f) => f.to === 'cloud' && !find(accounts, f.account)).map((f) => f.account)),
  ])
  /** It isn't where it was, so there is nothing else to show or set. */
  const gone = $derived(
    project.problems.find(({ code }) => code === 'projectMissing' || code === 'projectGone' || code === 'projectMoved'),
  )
  const lastSync = $derived(formatTime(project.lastSync))
  const summary = $derived.by(() => {
    const counts = new Map<string, number>()
    for (const { to, account } of project.folders) {
      const service = to === 'cloud' ? (find(accounts, account)?.service ?? account) : ''
      counts.set(service, (counts.get(service) ?? 0) + 1)
    }
    const nowhere = counts.get('') ?? 0
    counts.delete('')
    const parts = [...counts].map(([service, count]) => tn('summary.cloud', count, { service }))
    if (nowhere > 0) parts.push(tn('summary.nowhere', nowhere))
    return parts.join(' · ') || t('summary.none')
  })

  const recheck = () => attempt(() => app().Recheck(project.root))

  $effect(() => {
    if (!active) return
    made = true
    void recheck()
  })

  $effect(() => {
    if (reveal) card?.scrollIntoView?.({ block: 'start' })
  })

  async function sync(): Promise<void> {
    if (await attempt(() => app().Sync(project.root, note.trim()))) note = ''
  }

  const suggest = () =>
    attempt(async () => {
      if ((await app().Suggest(project.root)) === 0) showToast(t('suggest.none'))
    })

  async function forget(): Promise<void> {
    const yes = await confirmAction({
      title: t('project.forgetTitle', { name: project.name }),
      message: t('project.forgetMessage'),
      confirmLabel: t('project.forget'),
    })
    if (yes) await attempt(() => app().Forget(project.root))
  }
</script>

<!-- Folders are moved and deleted while the window is in the background. -->
<svelte:window onfocus={() => active && recheck()} />

<section bind:this={card} class={{ open }} aria-labelledby="{uid}-name">
  <div class="head">
    <h2 id="{uid}-name">
      <button aria-expanded={open} aria-describedby="{uid}-summary" title={project.root} onclick={ontoggle}>
        <span class="chevron"><ChevronRight size={15} /></span><span class="name">{project.name}</span>
      </button>
    </h2>
    <span class="summary" id="{uid}-summary">{summary}</span>
    <span class="time">{lastSync || t('projects.never')}</span>
    <span class="status"><StatusMark status={project.status} /></span>
    <button class="sync" aria-label={t('project.syncLabel', { name: project.name })} onclick={sync}>
      <RefreshCw size={15} />{t('project.sync')}
    </button>
    <PathActions path={project.root} />
  </div>

  <div class={['body', { made }]} hidden={!open} {@attach onScreen((now) => (visible = now))}>
    {#if made && gone}
      <ProjectGone {project} problem={gone} />
    {:else if made}
      {#each project.problems as problem (problem.code + problem.detail)}
        <div>
          <ProblemText {problem} />
          {#if problem.code === 'noIdentity'}<button onclick={() => onsettings('git')}>{t('git.setIdentity')}</button>{/if}
        </div>
      {/each}

      {#if project.conflicts.length > 0}<Conflicts root={project.root} folder="" files={project.conflicts} place={t('place.git')} />{/if}

      {#if project.tooLarge.length > 0}
        <div>
          <p class="error" role="alert">{tn('git.tooLarge', project.tooLarge.length)}</p>
          <FileList title={tn('files', project.tooLarge.length)} folder={project.root} files={project.tooLarge} />
        </div>
      {/if}

      {#if unconnected.length > 0}
        <div>
          <p>{tn('project.unconnected', unconnected.length, { accounts: unconnected.join(', ') })}</p>
          <button onclick={() => onsettings('accounts')}>{t('account.connect')}</button>
        </div>
      {/if}

      {#if project.startedBy}
        <p class="muted">{t(busy ? 'project.startedByNow' : 'project.startedBy', { name: project.startedBy })}</p>
      {/if}

      {#if suggestions.length > 0}
        <Suggestions root={project.root} {suggestions} {accounts} onconnect={() => onsettings('accounts')} />
      {/if}

      <div>
        <FolderTree {project} {accounts} {active} />
        <p class="muted">{t('project.foldersHint')}</p>
        {#if accounts.length === 0 && unconnected.length === 0}
          <button onclick={() => onsettings('accounts')}>{t('account.connect')}</button>
        {/if}
        {#if suggestions.length === 0}<button onclick={suggest}>{t('suggest.look')}</button>{/if}
      </div>

      <GitChanges {project} {active} bind:note onsync={sync} />

      <div class="row between foot">
        <span class="muted"><span class="path">{project.root}</span> <PathActions path={project.root} /></span>
        <span class="row">
          {#if busy}<span class="muted">{t('project.forgetBusy')}</span>{/if}
          <button disabled={busy} onclick={forget}>{t('project.forgetEllipsis')}</button>
        </span>
      </div>
    {/if}
  </div>
</section>

<style>
  section {
    border: 1px solid var(--border-muted);
    border-radius: var(--radius-card);
    background: var(--bg-elevated);
  }

  section:hover,
  .open {
    border-color: var(--border);
  }

  .head {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--gap);
    min-height: 44px;
    padding: 0 10px 0 14px;
  }

  h2 {
    flex: 1;
    min-width: 0;
    font-size: 14px;
  }

  h2 button {
    max-width: 100%;
    gap: 8px;
    padding: 0;
    border: none;
    background: none;
    font-weight: 600;
  }

  h2 button:hover:not(:disabled) {
    background: none;
  }

  /* The whole line is the button's. */
  h2 button::after {
    position: absolute;
    inset: 0;
    border-radius: var(--radius-card);
    content: '';
  }

  h2 button:focus-visible {
    outline: none;
  }

  h2 button:focus-visible::after {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  .name,
  .summary {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .summary,
  .time {
    color: var(--text-secondary);
    font-size: 12.5px;
  }

  /* Set widths, so that these line up from card to card. */
  .time {
    flex: 0 0 150px;
    white-space: nowrap;
  }

  .status {
    flex: 0 0 120px;
  }

  .chevron {
    display: flex;
    flex: none;
    color: var(--text-muted);
    transition: transform var(--duration);
  }

  .open .chevron {
    transform: rotate(90deg);
  }

  .sync {
    position: relative;
  }

  .body {
    display: grid;
    gap: 16px;
    padding: 4px 16px 16px;
  }

  /* Room for what is to come, so that few cards are on screen until then. */
  .body:not(.made) {
    min-height: 260px;
  }

  .foot {
    padding-top: var(--gap);
    border-top: 1px solid var(--border-muted);
  }

  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
