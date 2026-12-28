<script lang="ts">
  import { onMount } from 'svelte'
  import AccountsPanel from './AccountsPanel.svelte'
  import UploadPanel from './UploadPanel.svelte'
  import { app, errorText, onState, type AppState } from './lib/bridge'
  import { t } from './lib/i18n'

  let current = $state<AppState | null>(null)
  let error = $state('')

  /** Runs a call to Go, showing its error in the window. */
  async function attempt(action: () => Promise<void>): Promise<void> {
    error = ''
    try {
      await action()
    } catch (err) {
      error = errorText(err)
    }
  }

  const refresh = () =>
    attempt(async () => {
      current = await app().State()
    })

  onMount(() => {
    void refresh()
    return onState((next) => (current = next))
  })
</script>

<main>
  <h1>{t('title')}</h1>
  <p class="muted">{t('prototype')}</p>
  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}

  {#if current}
    <AccountsPanel state={current} {attempt} {refresh} />
    <UploadPanel accounts={current.accounts} upload={current.upload} {attempt} />
    <section>
      <h2>{t('launch.title')}</h2>
      <ul>
        {#each current.launches as launch (launch.id)}
          <li>
            <time datetime={launch.time}>{new Date(launch.time).toLocaleTimeString()}</time>
            <strong>{t(`launch.${launch.action}`)}</strong>
            <span class="path">{launch.path}</span>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
</main>

<style>
  main {
    max-width: 760px;
    margin: 0 auto;
    padding: 20px;
  }

  h1 {
    margin: 0;
    font-size: 22px;
  }

  main :global(section) {
    margin-top: var(--gap);
    padding: 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  main :global(h2) {
    margin: 0 0 8px;
    font-size: 15px;
  }

  main :global(.row) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--gap);
  }

  main :global(.muted) {
    margin: 4px 0;
    color: var(--text-muted);
  }

  main :global(.error) {
    color: var(--danger);
    overflow-wrap: anywhere;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  time {
    color: var(--text-muted);
  }

  .path {
    overflow-wrap: anywhere;
  }
</style>
