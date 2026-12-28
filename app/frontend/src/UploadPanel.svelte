<script lang="ts">
  import { app, type Upload } from './lib/bridge'
  import { formatBytes } from './lib/format'
  import { t } from './lib/i18n'

  interface Props {
    accounts: string[]
    upload: Upload | null
    attempt: (action: () => Promise<void>) => Promise<void>
  }

  let { accounts, upload, attempt }: Props = $props()

  let picked = $state('')
  // Falls back when the picked account has been disconnected.
  const account = $derived(accounts.includes(picked) ? picked : (accounts[0] ?? ''))
  const running = $derived(upload?.status === 'running')
  const progress = $derived(upload?.progress ?? { bytes: 0, totalBytes: 0, files: 0, totalFiles: 0 })

  const start = () =>
    attempt(async () => {
      const folder = await app().PickFolder(t('upload.pickTitle'))
      if (folder) await app().StartUpload(account, folder)
    })
</script>

<section>
  <h2>{t('upload.title')}</h2>
  <div class="row">
    <label>
      {t('upload.to')}
      <select value={account} onchange={(e) => (picked = e.currentTarget.value)} disabled={!account || running}>
        {#each accounts as name (name)}
          <option value={name}>{name}</option>
        {/each}
      </select>
    </label>
    <button onclick={start} disabled={!account || running}>{t('upload.pick')}</button>
    {#if running}
      <button onclick={() => attempt(() => app().CancelUpload())}>{t('cancel')}</button>
    {/if}
  </div>
  {#if !account}
    <p class="muted">{t('upload.needsAccount')}</p>
  {/if}

  {#if upload}
    <p class="status">{t(`upload.${upload.status}`, { folder: upload.folder, account: upload.account })}</p>
    {#if running || progress.totalFiles > 0}
      <progress
        aria-label={t('upload.title')}
        value={progress.totalBytes ? progress.bytes / progress.totalBytes : undefined}
      ></progress>
      <p class="muted">
        {t('upload.progress', {
          files: progress.files,
          totalFiles: progress.totalFiles,
          bytes: formatBytes(progress.bytes),
          totalBytes: formatBytes(progress.totalBytes),
        })}
      </p>
    {:else if upload.status === 'done'}
      <p class="muted">{t('upload.upToDate')}</p>
    {/if}
    {#if upload.error}
      <p class="error" role="alert">{upload.error}</p>
    {/if}
  {/if}
</section>

<style>
  .status {
    margin: 12px 0 4px;
    overflow-wrap: anywhere;
  }

  progress {
    width: 100%;
    accent-color: var(--accent);
  }
</style>
