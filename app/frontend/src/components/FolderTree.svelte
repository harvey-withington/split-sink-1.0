<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import FolderIcon from '@lucide/svelte/icons/folder'
  import { untrack } from 'svelte'
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { app, errorText, type Folder, type Project, type Subfolder } from '../lib/bridge'
  import { t, tn } from '../lib/i18n'
  import { ancestors, fullPath, missingFolders, parentOf, pathKey, treeRows, type TreeRow } from '../lib/tree'
  import { showToast } from '../lib/ui.svelte'
  import DestinationSelect from './DestinationSelect.svelte'
  import FolderStatus from './FolderStatus.svelte'
  import PathActions from './PathActions.svelte'
  import StatusMark from './StatusMark.svelte'

  // A project's folders, each loaded when the one above it is opened, with
  // where it goes at the right.
  interface Props {
    project: Project
    accounts: string[]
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
  const missing = $derived(missingFolders(children, project.folders))
  const tabStop = $derived(rows.some((row) => row.path === focused) ? focused : rows[0]?.path)
  const isOpen = (row: TreeRow) => open.has(pathKey(row.path))

  async function load(path: string): Promise<void> {
    try {
      children.set(pathKey(path), await app().Subfolders(project.root, path))
    } catch (err) {
      children.set(pathKey(path), [])
      // A folder with a destination in it is reported as missing instead.
      if (!revealed.has(pathKey(path))) showToast(errorText(err), 'error')
    }
  }

  // Folders come and go while the window is in the background.
  const refresh = () => {
    if (active) for (const path of ['', ...open]) void load(path)
  }

  $effect(() => {
    if (active && !children.has('')) void load('')
  })

  // A sync makes folders one after another, and each is shown as missing until
  // the tree has looked again.
  const progress = $derived([project.status, ...project.folders.map((folder) => folder.status)].join())
  let seen = ''
  $effect(() => {
    if (seen && seen !== progress) untrack(refresh)
    seen = progress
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
    if (!row.hasFolders) return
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
    folder.to === 'cloud' ? t('to.cloud', { account: folder.account }) : t('to.nowhere')
  const hasStatus = (f: Folder) =>
    f.status === 'syncing' || f.problem !== null || f.emptied !== '' || f.tracked + f.inUse.length + f.conflicts.length > 0
</script>

<svelte:window onfocus={refresh} />

{#each missing as folder (folder.path)}
  <div class="missing">
    <div class="line">
      <span class="name path">{folder.path}</span>
      {#if folder.to === 'cloud' && folder.status !== 'idle'}<StatusMark status={folder.status} />{/if}
      <DestinationSelect {project} {accounts} path={folder.path} to={folder.to} account={folder.account} />
      <PathActions path={fullPath(project.root, folder.path)} />
    </div>
    <FolderStatus root={project.root} {folder} missing />
  </div>
{/each}

<div role="tree" aria-label={t('tree.label', { name: project.name })} bind:this={tree}>
  {#each rows as row, index (row.path)}
    <div
      class="item"
      role="treeitem"
      aria-label={row.name}
      aria-level={row.depth + 1}
      aria-expanded={row.hasFolders ? isOpen(row) : undefined}
      aria-selected={row.path === focused}
      tabindex={row.path === tabStop ? 0 : -1}
      style:--depth={row.depth}
      onclick={(event) => click(event, row)}
      onkeydown={(event) => keydown(event, row, index)}
      onfocus={() => (focused = row.path)}
    >
      <div class="line">
        <span class={['chevron', { open: isOpen(row) }]}>{#if row.hasFolders}<ChevronRight size={14} />{/if}</span>
        <span class={['folder', { routed: row.route }]}><FolderIcon size={15} /></span>
        <span class="name">{row.name}</span>
        {#if row.inherits}
          <span class="fixed" title={t('tree.inherits', { path: row.inherits.path })}>{goesTo(row.inherits)}</span>
        {:else if row.inside > 0}
          <span class="fixed" title={t('tree.insideHint')}>{tn('tree.inside', row.inside)}</span>
        {:else}
          {#if row.route?.to === 'cloud'}<StatusMark status={row.route.status} />{/if}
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
      {#if row.route && hasStatus(row.route)}
        <div class="status"><FolderStatus root={project.root} folder={row.route} /></div>
      {/if}
    </div>
  {/each}
</div>
{#if children.get('')?.length === 0 && missing.length === 0}<p class="muted">{t('project.noFolders')}</p>{/if}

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

  .missing {
    margin-bottom: 8px;
    padding: 4px 6px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
