<script lang="ts">
  import { find, labelOf } from '../lib/accounts'
  import { app, type Account, type Suggestion } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  // Where folders could go, with the reason. Nothing changes until the user
  // accepts, all at once or one by one.
  interface Props {
    root: string
    suggestions: Suggestion[]
    accounts: Account[]
    onconnect: () => void
  }

  let { root, suggestions, accounts, onconnect }: Props = $props()

  /** Accounts that were chosen here in place of the suggested one, by path. */
  let chosen = $state<Record<string, string>>({})

  const accountOf = (s: Suggestion) => (s.to === 'cloud' ? chosen[s.path] || s.account || (accounts[0]?.name ?? '') : '')
  const isReady = (s: Suggestion) => s.to !== 'cloud' || find(accounts, accountOf(s)) !== undefined
  const ready = $derived(suggestions.filter(isReady))

  function reason(s: Suggestion): string {
    switch (s.why) {
      case 'program':
        return s.reason ? t('suggest.by', { name: s.by, reason: s.reason }) : s.by
      case 'madeAgain':
        return t('suggest.madeAgain')
      case 'tooLarge':
        return tn('suggest.large', s.large)
    }
    const kinds = [
      s.videos && tn('suggest.videos', s.videos),
      s.images && tn('suggest.images', s.images),
      s.sounds && tn('suggest.sounds', s.sounds),
    ].filter(Boolean)
    return [...(kinds.length > 0 ? kinds : [tn('files', s.files)]), formatBytes(s.bytes)].join(', ')
  }

  const accept = (some: Suggestion[]) =>
    attempt(() => app().Accept(root, some.map((s) => ({ ...s, account: accountOf(s) }))))
  const dismiss = (paths: string[]) => attempt(() => app().Dismiss(root, paths))
</script>

<section aria-label={t('suggest.title')}>
  <div class="row between">
    <h3>{t('suggest.title')}</h3>
    <span class="row">
      {#if ready.length > 1}
        <button class="primary" onclick={() => accept(ready)}>{t('suggest.acceptAll')}</button>
      {/if}
      {#if suggestions.length > 1}<button onclick={() => dismiss([])}>{t('suggest.dismissAll')}</button>{/if}
    </span>
  </div>
  <ul>
    {#each suggestions as s (s.path)}
      <li>
        <span class="what">
          <strong>{s.path}</strong>
          <span class="muted">{reason(s)}</span>
        </span>
        {#if s.to === 'cloud' && accounts.length === 0}
          <button onclick={onconnect}>{t('suggest.needsAccount')}</button>
        {:else if s.to === 'cloud'}
          <select
            value={accountOf(s)}
            aria-label={t('suggest.account', { path: s.path })}
            onchange={(event) => (chosen[s.path] = event.currentTarget.value)}
          >
            {#each accounts as one (one.name)}<option value={one.name}>{labelOf(one)}</option>{/each}
          </select>
        {:else}
          <span>{t(s.to === 'nowhere' ? 'to.nowhere' : 'to.default')}</span>
        {/if}
        <button disabled={!isReady(s)} aria-label={t('suggest.acceptLabel', { path: s.path })} onclick={() => accept([s])}>
          {t('suggest.accept')}
        </button>
        <button aria-label={t('suggest.dismissLabel', { path: s.path })} onclick={() => dismiss([s.path])}>
          {t('suggest.dismiss')}
        </button>
      </li>
    {/each}
  </ul>
  <p class="muted">{t('suggest.hint')}</p>
</section>

<style>
  section {
    padding: 12px 14px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--accent-glow-3);
  }

  h3 {
    font-size: 13.5px;
  }

  ul {
    margin: 8px 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 0;
    border-top: 1px solid var(--border-muted);
  }

  .what {
    display: grid;
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  select {
    max-width: 230px;
  }
</style>
