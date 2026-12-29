<script lang="ts">
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import { app } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'
  import CopyButton from './CopyButton.svelte'

  // Goes beside every path on screen: shows it in Explorer, or copies it.
  interface Props {
    /** The full path of a folder or file. */
    path: string
    /** Off for all but one row of a tree, where the arrow keys lead to them. */
    tabbable?: boolean
  }

  let { path, tabbable = true }: Props = $props()
</script>

<span>
  <button
    type="button"
    class="icon"
    tabindex={tabbable ? 0 : -1}
    title={t('path.open')}
    aria-label={t('path.openLabel', { path })}
    onclick={() => attempt(() => app().ShowInExplorer(path))}><FolderOpen size={14} /></button
  ><CopyButton text={path} kind="path" {tabbable} />
</span>

<style>
  span {
    position: relative;
    display: inline-flex;
    flex: none;
    vertical-align: middle;
  }
</style>
