<script lang="ts">
  import { t } from '../lib/i18n'
  import { confirmation } from '../lib/ui.svelte'

  let dialog = $state<HTMLDialogElement | null>(null)
  const question = $derived(confirmation.current)

  $effect(() => {
    if (question) dialog?.showModal()
  })
</script>

{#if question}
  <!-- A modal <dialog> keeps focus inside and gives it back by itself. -->
  <dialog
    bind:this={dialog}
    aria-labelledby="confirm-title"
    aria-describedby="confirm-message"
    oncancel={(event) => {
      event.preventDefault()
      question.answer(false)
    }}
  >
    <h2 id="confirm-title">{question.title}</h2>
    <p id="confirm-message">{question.message}</p>
    <div class="row end">
      <button onclick={() => question.answer(false)}>{t('cancel')}</button>
      <!-- svelte-ignore a11y_autofocus -->
      <button autofocus class={question.danger ? 'danger' : 'primary'} onclick={() => question.answer(true)}>
        {question.confirmLabel}
      </button>
    </div>
  </dialog>
{/if}

<style>
  dialog {
    width: min(420px, calc(100vw - 32px));
    padding: 20px;
    border: 1px solid var(--border);
    border-radius: var(--radius-card);
    background: var(--bg-elevated);
    box-shadow: var(--shadow);
    color: var(--text-body);
  }

  dialog::backdrop {
    background: var(--bg-overlay);
  }
</style>
