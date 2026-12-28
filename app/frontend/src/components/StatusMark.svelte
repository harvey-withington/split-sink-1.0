<script lang="ts">
  import type { Status } from '../lib/bridge'
  import { t } from '../lib/i18n'

  interface Props {
    status: Status
  }

  let { status }: Props = $props()

  const symbols: Record<Status, string> = {
    idle: '○',
    queued: '…',
    syncing: '↑',
    synced: '✓',
    willRetry: '↻',
    failed: '!',
    downloading: '↓',
    downloaded: '✓',
  }
</script>

<span class={status}><span class="symbol" aria-hidden="true">{symbols[status]}</span> {t(`status.${status}`)}</span>

<style>
  span {
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .symbol {
    display: inline-block;
    width: 1em;
    color: inherit;
    font-weight: 700;
    text-align: center;
  }

  .syncing,
  .downloading {
    color: var(--accent-light);
  }

  .failed {
    color: var(--danger-text);
  }
</style>
