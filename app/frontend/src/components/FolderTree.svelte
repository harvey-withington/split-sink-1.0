<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import FolderIcon from '@lucide/svelte/icons/folder'
  import { untrack } from 'svelte'
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { placeOf } from '../lib/accounts'
  import { app, errorText, type Account, type Folder, type Project, type Subfolder } from '../lib/bridge'
  import { t, tn } from '../lib/i18n'
  import { ancestors, fullPath, parentOf, pathKey, treeRows, type TreeRow } from '../lib/tree'
  import { showToast } from '../lib/ui.svelte'
  import DestinationSelect from './DestinationSelect.svelte'
  import FolderStatus from './FolderStatus.svelte'
  import PathActions from './PathActions.svelte'
  import StatusMark from './StatusMark.svelte'

  // A project's folders, each loaded when the one above it is opened, with
  // where it goes at the right. One that isn't on this PC keeps its place.
  interface Props {
    project: Project
    accounts: Account[]
    /** On screen, so worth keeping up to date. */
    active: boolean
  }

  let { project, accounts, active }: Props = $props()

  const children = new SvelteMap<string, Subfolder[]>()
  const open = new SvelteSet<string>()
  /** Folders opened to show a destination inside them. That happens once. */
  const revealed = new Set<string>()

  let focused = $state('')
  let tree = $state<HTMLElement | null>(null)

  const rows = $derived(treeRows(children, open, project.folders))
  const tabStop = $derived(rows.some((row) => row.path === focused) ? focused : rows[0]?.path)
  const isOpen = (row: TreeRow) => open.has(pathKey(row.path))

  /** Counts the times a folder was looked at, as an early answer may come late. */
  const looks = new Map<string, number>()

  async function load(path: string): Promise<void> {
    const look = (looks.get(pathKey(path)) ?? 0) + 1
    looks.set(pathKey(path), look)
    const isLatest = () => looks.get(pathKey(path)) === look
    try {
      const found = await app().Subfolders(project.root, path)
      if (isLatest()) children.set(pathKey(path), found)
    } catch (err) {
      if (!isLatest()) return
      children.set(pathKey(path), [])
      // One that isn't on this PC says so in its row.
      const missing = rows.some((row) => row.missing && pathKey(row.path) === pathKey(path))
      if (!missing && !revealed.has(pathKey(path))) showToast(errorText(err), 'error')
    }
  }

  // Folders come and go while the window is in the background.
  const refresh = () => {
    if (active) for (const path of ['', ...open]) void load(path)
  }

  // A sync makes folders one after another, also while the tree is out of
  // sight, and each is dimmed until the tree has looked again.
  const progress = $derived([project.status, ...project.folders.map((folder) => folder.status)].join())
  $effect(() => {
    if (active && progress) untrack(refresh)
  })

  $effect(() => {
    if (!active) return
    for (const path of project.folders.flatMap((folder) => ancestors(folder.path))) {
      if (revealed.has(pathKey(path))) continue
      revealed.add(pathKey(path))
      open.add(pathKey(path))
      void load(path)
    }
  })

  function toggle(row: TreeRow): void {
    if (!canOpen(row)) return
    if (open.delete(pathKey(row.path))) return
    open.add(pathKey(row.path))
    void load(row.path)
  }

  function focusRow(index: number): void {
    const row = rows[Math.max(0, Math.min(index, rows.length - 1))]
    if (!row) return
    focused = row.path
    tree?.querySelectorAll<HTMLElement>('[role="treeitem"]')[rows.indexOf(row)]?.focus()
  }

  function click(event: MouseEvent, row: TreeRow): void {
    const target = event.target
    if (target instanceof Element && target.closest('select, button, .status')) return
    toggle(row)
  }

  function keydown(event: KeyboardEvent, row: TreeRow, index: number): void {
    if (event.target !== event.currentTarget) return // it is for a control in the row
    switch (event.key) {
      case 'Enter':
      case ' ':
        toggle(row)
        break
      case 'ArrowDown':
        focusRow(index + 1)
        break
      case 'ArrowUp':
        focusRow(index - 1)
        break
      case 'Home':
        focusRow(0)
        break
      case 'End':
        focusRow(rows.length - 1)
        break
      case 'ArrowRight':
        if (!isOpen(row)) toggle(row)
        else if (rows[index + 1]?.depth > row.depth) focusRow(index + 1)
        break
      case 'ArrowLeft': {
        const parent = rows.findIndex((other) => other.path === parentOf(row.path))
        if (isOpen(row)) toggle(row)
        else if (parent >= 0) focusRow(parent)
        break
      }
      default:
        return
    }
    event.preventDefault()
  }

  const goesTo = (folder: Folder) =>
    folder.to === 'cloud' ? placeOf(accounts, folder.account) : t('to.nowhere')
  /** No sync is about to deal with it. */
  const settled = (f: Folder) => f.status === 'idle' || f.status === 'synced'
  /** It isn't on this PC, and nothing is wrong: opening it says why. */
  const explains = (row: TreeRow) =>
    row.missing && row.route !== undefined && !hasStatus(row.route) && (row.route.to === 'nowhere' || settled(row.route))
  const canOpen = (row: TreeRow) => row.hasFolders || explains(row)
  const hasStatus = (f: Folder) =>
    f.status === 'syncing' || f.problem !== null || f.emptied !== '' || f.tracked + f.inUse.length + f.conflicts.length > 0
</script>

<svelte:window onfocus={refresh} />

<div role="tree" aria-label={t('tree.label', { name: project.name })} bind:this={tree}>
  {#each rows as row, index (row.path)}
    <div
      class="item"
      role="treeitem"
      aria-label={row.name}
      aria-level={row.depth + 1}
      aria-expanded={canOpen(row) ? isOpen(row) : undefined}
      aria-selected={row.path === focused}
      tabindex={row.path === tabStop ? 0 : -1}
      style:--depth={row.depth}
      onclick={(event) => click(event, row)}
      onkeydown={(event) => keydown(event, row, index)}
      onfocus={() => (focused = row.path)}
    >
      <div class={['line', { missing: row.missing }]}>
        <span class={['chevron', { open: isOpen(row) }]}>{#if canOpen(row)}<ChevronRight size={14} />{/if}</span>
        <span class={['folder', { routed: row.route }]}><FolderIcon size={15} /></span>
        <span class="name">{row.name}</span>
        {#if row.missing && row.route?.status !== 'syncing'}<span class="fixed">{t('tree.missing')}</span>{/if}
        {#if row.inherits}
          <span class="fixed" title={t('tree.inherits', { path: row.inherits.path })}>{goesTo(row.inherits)}</span>
        {:else if row.inside > 0}
          <span class="fixed" title={t('tree.insideHint')}>{tn('tree.inside', row.inside)}</span>
        {:else}
          {#if row.route?.to === 'cloud' && !(row.missing && settled(row.route))}<StatusMark status={row.route.status} />{/if}
          <DestinationSelect
            {project}
            {accounts}
            path={row.path}
            to={row.route?.to ?? 'git'}
            account={row.route?.account ?? ''}
          />
        {/if}
        <PathActions path={fullPath(project.root, row.path)} tabbable={row.path === tabStop} />
      </div>
      {#if row.route && (hasStatus(row.route) || (explains(row) && isOpen(row)))}
        <div class="status"><FolderStatus root={project.root} folder={row.route} {accounts} missing={row.missing} /></div>
      {/if}
    </div>
  {/each}
</div>
{#if children.has('') && rows.length === 0}<p class="muted">{t('project.noFolders')}</p>{/if}

<style>
  .item {
    border-radius: var(--radius);
    cursor: default;
    user-select: none;
  }

  .item:hover {
    background: var(--bg-subtle);
  }

  .item:focus-visible {
    outline-offset: -2px;
  }

  .line {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 30px;
    padding: 1px 4px 1px calc(var(--depth, 0) * 16px + 4px);
  }

  .chevron,
  .folder {
    display: inline-flex;
    flex: none;
    justify-content: center;
    width: 16px;
    color: var(--text-muted);
  }

  .chevron {
    transition: transform var(--duration);
  }

  .chevron.open {
    transform: rotate(90deg);
  }

  .routed {
    color: var(--accent-light);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .fixed {
    flex: none;
    padding: 0 7px;
    color: var(--text-muted);
  }

  .status {
    padding: 0 10px 8px calc(var(--depth) * 16px + 48px);
    user-select: text;
  }

  .missing .name {
    color: var(--text-muted);
  }

  .missing .folder {
    opacity: 0.5;
  }

  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
