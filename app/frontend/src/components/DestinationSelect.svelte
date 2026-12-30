<script lang="ts">
  import { find, labelOf } from '../lib/accounts'
  import { app, type Account, type Destination, type Project } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt, confirmAction } from '../lib/ui.svelte'

  interface Props {
    project: Project
    path: string
    to: Destination
    account: string
    accounts: Account[]
  }

  let { project, path, to, account, accounts }: Props = $props()

  const value = $derived(to === 'cloud' ? `cloud:${account}` : to)
  // The project may name an account that this PC has no login for.
  const missing = $derived(to === 'cloud' && !find(accounts, account))

  /** Git hosts refuse very large files, so ask before they go to git. */
  async function acceptsLargeFiles(): Promise<boolean> {
    const { large } = await app().Inspect(fullPath(project.root, path), project.root)
    if (large.length === 0) return true
    return confirmAction({
      title: t('destination.largeTitle', { path }),
      message: `${tn('syncTo.large', large.length)} ${large
        .slice(0, 5)
        .map((file) => `${file.path} (${formatBytes(file.size)})`)
        .join(', ')}`,
      confirmLabel: t('destination.largeConfirm'),
    })
  }

  async function choose(select: HTMLSelectElement): Promise<void> {
    const picked = select.value
    let changed = false
    await attempt(async () => {
      if (picked === 'git' && !(await acceptsLargeFiles())) return
      const cloud = picked.startsWith('cloud:')
      await app().Route({
        root: project.root,
        path,
        to: cloud ? 'cloud' : (picked as Destination),
        account: cloud ? picked.slice('cloud:'.length) : '',
        makeRepo: false,
        stopTracking: false,
        sync: false,
      })
      changed = true
    })
    if (!changed) select.value = value
  }
</script>

<select class={{ quiet: to === 'git' }} {value} aria-label={t('destination.label', { path })} onchange={(event) => choose(event.currentTarget)}>
  <option value="git">{t('to.default')}</option>
  {#each accounts as one (one.name)}
    <option value={`cloud:${one.name}`}>{labelOf(one)}</option>
  {/each}
  {#if missing}
    <option value={`cloud:${account}`}>{t('syncTo.notConnected', { account })}</option>
  {/if}
  {#if accounts.length === 0}
    <option disabled>{t('destination.noAccount')}</option>
  {/if}
  <option value="nowhere">{t('to.nowhere')}</option>
</select>

<style>
  /* As wide as what is chosen, not as the longest choice. */
  select {
    flex: none;
    field-sizing: content;
    max-width: 260px;
    padding: 3px 6px;
    border-color: transparent;
    background-color: var(--accent-glow-3);
    color: var(--accent-light);
  }

  select:hover {
    border-color: var(--border-hover);
  }

  /* The default is nothing to look at: only the exceptions stand out. */
  .quiet {
    background-color: transparent;
    color: var(--text-secondary);
  }
</style>
