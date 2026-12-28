<script lang="ts">
  import ChevronsDownUp from '@lucide/svelte/icons/chevrons-down-up'
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down'
  import ListCollapse from '@lucide/svelte/icons/list-collapse'
  import ListTree from '@lucide/svelte/icons/list-tree'
  import { t } from '../lib/i18n'

  interface Props {
    /** Only one open at a time. */
    single: boolean
    disabled?: boolean
    onexpand: () => void
    oncollapse: () => void
    ontogglemode: () => void
  }

  let { single, disabled = false, onexpand, oncollapse, ontogglemode }: Props = $props()
</script>

<div role="toolbar" aria-label={t('fold.label')}>
  <button class="icon" {disabled} title={t('fold.expandAll')} aria-label={t('fold.expandAll')} onclick={onexpand}>
    <ChevronsUpDown size={15} />
  </button>
  <button class="icon" {disabled} title={t('fold.collapseAll')} aria-label={t('fold.collapseAll')} onclick={oncollapse}>
    <ChevronsDownUp size={15} />
  </button>
  <button
    class="icon"
    title={t(single ? 'fold.singleHint' : 'fold.multiHint')}
    aria-label={t('fold.single')}
    aria-pressed={single}
    onclick={ontogglemode}
  >
    {#if single}<ListCollapse size={15} />{:else}<ListTree size={15} />{/if}
  </button>
</div>

<style>
  div {
    display: flex;
    flex: none;
    gap: 2px;
  }
</style>
