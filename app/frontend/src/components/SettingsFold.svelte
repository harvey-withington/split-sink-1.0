<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import { untrack, type Snippet } from 'svelte'
  import { settingsFolds } from '../lib/settingsFolds.svelte'

  // A section of a settings tab. Folded, its heading says how it is set. Its
  // fields are made when it first opens and only hidden after that, so nothing
  // half done in them is lost.
  interface Props {
    id: string
    title: string
    /** How the section is set now, in a few words. */
    summary: string
    /** Something in it needs the user. */
    warn?: boolean
    children: Snippet
  }

  let { id, title, summary, warn = false, children }: Props = $props()

  const uid = $props.id()
  const folds = settingsFolds()
  const open = $derived(folds.isOpen(id))
  let made = $state(false)

  $effect(() => untrack(() => folds.add(id)))
  $effect(() => {
    if (open) made = true
  })
</script>

<section aria-labelledby="{uid}-title">
  <div class="head">
    <h2 id="{uid}-title">
      <button aria-expanded={open} aria-describedby={open ? undefined : `${uid}-summary`} onclick={() => folds.toggle(id)}>
        <span class={['chevron', { open }]}><ChevronRight size={15} /></span>{title}
      </button>
    </h2>
    {#if !open}<span class={['summary', { warn }]} id="{uid}-summary" title={summary}>{summary}</span>{/if}
  </div>
  {#if open || made}<div class="body" hidden={!open}>{@render children()}</div>{/if}
</section>

<style>
  section + :global(section) {
    border-top: 1px solid var(--border-muted);
  }

  .head {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--gap);
    min-height: 44px;
    border-radius: var(--radius);
  }

  .head:hover {
    background: var(--bg-subtle);
  }

  h2 {
    flex: none;
    font-size: 14px;
  }

  button {
    gap: 8px;
    padding: 0;
    border: none;
    background: none;
    font-weight: 600;
  }

  button:hover:not(:disabled) {
    background: none;
  }

  /* The whole row is the button's. */
  button::after {
    position: absolute;
    inset: 0;
    border-radius: var(--radius);
    content: '';
  }

  button:focus-visible {
    outline: none;
  }

  button:focus-visible::after {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  .chevron {
    display: flex;
    color: var(--text-muted);
    transition: transform var(--duration);
  }

  .chevron.open {
    transform: rotate(90deg);
  }

  .summary {
    flex: 1;
    min-width: 0;
    padding-right: 8px;
    overflow: hidden;
    color: var(--text-secondary);
    font-size: 12.5px;
    text-align: right;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .warn {
    color: var(--warning-text);
  }

  /* Under the title, past the chevron. */
  .body {
    padding: 0 0 16px 23px;
  }

  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
