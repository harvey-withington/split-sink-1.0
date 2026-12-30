<script lang="ts">
  import ConnectForm from '../components/ConnectForm.svelte'
  import PathActions from '../components/PathActions.svelte'
  import PathLine from '../components/PathLine.svelte'
  import { find, labelOf, placeOf } from '../lib/accounts'
  import { app, errorText, type AppState, type Destination, type FolderInfo } from '../lib/bridge'
  import { formatBytes } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt } from '../lib/ui.svelte'

  interface Props {
    state: AppState
    folder: string
    ondone: (root: string) => void
    oncancel: () => void
  }

  let { state: current, folder, ondone, oncancel }: Props = $props()

  /** A destination and its account as one value: "cloud:personal", "git". */
  type Pick = Exclude<Destination, 'cloud'> | `cloud:${string}`

  let info = $state<FolderInfo | null>(null)
  let error = $state('')
  let picked = $state<Pick>('git')
  let makeRepo = $state(false)
  let stopTracking = $state(false)
  let saving = $state(false)
  let latest = 0

  const to = $derived<Destination>(picked === 'git' || picked === 'nowhere' ? picked : 'cloud')
  const account = $derived(to === 'cloud' ? picked.slice('cloud:'.length) : '')
  const size = $derived(info ? `${tn('files', info.files)}, ${formatBytes(info.bytes)}` : '')
  // The project may name an account that this PC has no login for.
  const missingAccount = $derived(info?.account && !find(current.accounts, info.account) ? info.account : '')
  const connected = $derived(to !== 'cloud' || find(current.accounts, account) !== undefined)

  async function inspect(root: string): Promise<void> {
    const turn = ++latest
    error = ''
    try {
      const found = await app().Inspect(folder, root)
      if (turn !== latest) return // another project folder was chosen since
      if (found.isProject && !found.path) return ondone(found.root)
      const first = info === null
      info = found
      if (first || found.isProject) picked = found.to === 'cloud' ? `cloud:${found.account}` : found.to
    } catch (err) {
      if (turn === latest) error = errorText(err)
    }
  }

  $effect(() => {
    void inspect('')
  })

  async function apply(sync: boolean): Promise<void> {
    if (!info) return
    const { root, path } = info
    saving = true
    const done = await attempt(() =>
      app().Route({ root, path, to, account, makeRepo, stopTracking: stopTracking && to === 'nowhere', sync }),
    )
    saving = false
    if (done) ondone(root)
  }

  const separate = (root: string) =>
    attempt(async () => {
      await app().Separate(root)
      await inspect(root)
    })
</script>

<div class="page">
<h1>{t('syncTo.title')}</h1>
<PathLine path={folder} />

{#if error}
  <p class="error" role="alert">{error}</p>
{:else if !info}
  <p class="muted" role="status">{t('syncTo.looking')}</p>
{:else if info.copyOf}
  <PathLine label={t('notice.copy')} path={info.root} />
  <PathLine label={t('notice.original')} path={info.copyOf} />
  <p>{t('notice.copied')}</p>
  <button onclick={() => info && separate(info.root)}>{t('notice.separate')}</button>
{:else}
  <p class="muted">{size}</p>

  <section class="card">
    {#if info.isProject}
      <PathLine label={t('syncTo.project')} path={info.root} />
    {:else}
      <label>
        {t('syncTo.chooseProject')}
        <select value={info.root} onchange={(event) => inspect(event.currentTarget.value)}>
          {#each info.parents as parent (parent)}<option value={parent}>{parent}</option>{/each}
        </select>
      </label>
      <p class="muted">{t('syncTo.chooseProjectHint')}</p>
    {/if}
    {#if info.gitMissing}
      <p class="muted">{t('git.missing')}</p>
      <button onclick={() => attempt(() => app().DownloadGit())}>{t('git.download')}</button>
    {:else if !info.repo}
      <label class="check"><input type="checkbox" bind:checked={makeRepo} /> {t('syncTo.makeRepo')}</label>
    {/if}
  </section>

  <section class="card">
    <fieldset>
      <legend>{t('syncTo.where')}</legend>
      {#each current.accounts as one (one.name)}
        <label class="check"><input type="radio" bind:group={picked} value={`cloud:${one.name}`} /> {labelOf(one)}</label>
      {/each}
      {#if missingAccount}
        <label class="check">
          <input type="radio" bind:group={picked} value={`cloud:${missingAccount}`} />
          {t('syncTo.notConnected', { account: missingAccount })}
        </label>
      {/if}
      <label class="check"><input type="radio" bind:group={picked} value="git" /> {t('syncTo.git')}</label>
      <label class="check"><input type="radio" bind:group={picked} value="nowhere" /> {t('syncTo.nowhere')}</label>
    </fieldset>
    <details open={current.accounts.length === 0 || missingAccount !== ''}>
      <summary>{t('account.connect')}</summary>
      {#key missingAccount}
        <ConnectForm
          state={current}
          suggested={missingAccount || undefined}
          onconnected={(name) => (picked = `cloud:${name}`)}
        />
      {/key}
    </details>
  </section>

  {#if to !== 'git' && info.tracked > 0}
    <section class="card">
      <p>{tn('folder.tracked', info.tracked)}</p>
      {#if to === 'cloud'}
        <p class="muted">{t('folder.trackedCloud', { place: placeOf(current.accounts, account) })}</p>
      {:else}
        <label class="check"><input type="checkbox" bind:checked={stopTracking} /> {t('folder.stopTracking')}</label>
        <p class="muted">{t('folder.stopTrackingMessage')}</p>
      {/if}
    </section>
  {/if}

  {#if to === 'git' && info.large.length > 0}
    <section class="card">
      <p class="error">{tn('syncTo.large', info.large.length)}</p>
      <ul>
        {#each info.large.slice(0, 20) as file (file.path)}
          <li>
            <span class="path">{file.path}</span> <span class="muted">{formatBytes(file.size)}</span>
            <PathActions path={fullPath(info.root, file.path)} />
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <p role="status">
    {#if to === 'cloud'}
      {t(connected ? 'syncTo.summaryCloud' : 'syncTo.connectFirst', { size, account, place: placeOf(current.accounts, account) })}
    {:else}
      {t(to === 'git' ? 'syncTo.summaryGit' : 'syncTo.summaryNowhere')}
    {/if}
  </p>
{/if}

<div class="row">
  {#if info?.path && !info.copyOf && !error}
    {#if to === 'cloud'}
      <button class="primary" disabled={saving || !connected} onclick={() => apply(true)}>{t('project.sync')}</button>
      <button disabled={saving || !connected} onclick={() => apply(false)}>{t('syncTo.later')}</button>
    {:else}
      <button class="primary" disabled={saving} onclick={() => apply(false)}>{t('syncTo.save')}</button>
    {/if}
  {/if}
  <button onclick={oncancel}>{t('cancel')}</button>
</div>
</div>

<style>
  fieldset {
    margin: 0;
    padding: 0;
    border: none;
  }

  legend {
    padding: 0;
    font-weight: 600;
  }

  select {
    max-width: 100%;
  }

  details {
    margin-top: 8px;
  }
</style>
