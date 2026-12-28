<script lang="ts">
  import Copy from '@lucide/svelte/icons/copy'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import { app } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt, showToast } from '../lib/ui.svelte'

  // Goes beside every path on screen: shows it in Explorer, or copies it.
  interface Props {
    /** The full path of a folder or file. */
    path: string
    /** Off for all but one row of a tree, where the arrow keys lead to them. */
    tabbable?: boolean
  }

  let { path, tabbable = true }: Props = $props()

  const tabindex = $derived(tabbable ? 0 : -1)

  const copy = () =>
    attempt(async () => {
      await app().CopyText(path)
      showToast(t('path.copied'))
    })
</script>

<span>
  <button
    type="button"
    class="icon"
    {tabindex}
    title={t('path.open')}
    aria-label={t('path.openLabel', { path })}
    onclick={() => attempt(() => app().ShowInExplorer(path))}><FolderOpen size={14} /></button
  ><button
    type="button"
    class="icon"
    {tabindex}
    title={t('path.copy')}
    aria-label={t('path.copyLabel', { path })}
    onclick={copy}><Copy size={14} /></button
  >
</span>

<style>
  span {
    position: relative;
    display: inline-flex;
    flex: none;
    vertical-align: middle;
  }
</style>
