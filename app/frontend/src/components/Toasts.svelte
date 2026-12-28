<script lang="ts">
  import { t } from '../lib/i18n'
  import { dismissToast, toasts } from '../lib/ui.svelte'
</script>

<div class="toasts">
  {#each toasts.items as toast (toast.id)}
    <div class="toast {toast.kind}" role={toast.kind === 'error' ? 'alert' : 'status'}>
      <span>{toast.message}</span>
      <button aria-label={t('dismiss')} onclick={() => dismissToast(toast.id)}>×</button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    right: 16px;
    bottom: 16px;
    z-index: 10;
    display: grid;
    gap: 8px;
    max-width: min(440px, calc(100vw - 32px));
  }

  .toast {
    display: flex;
    align-items: start;
    gap: var(--gap);
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-elevated);
    box-shadow: var(--shadow);
  }

  .error {
    border-color: var(--danger);
    color: var(--danger-text);
  }

  span {
    flex: 1;
    overflow-wrap: anywhere;
  }

  button {
    padding: 0 6px;
    border: none;
    color: inherit;
  }
</style>
