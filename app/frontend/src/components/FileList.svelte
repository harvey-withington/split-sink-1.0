<script lang="ts">
  import { t } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import PathActions from './PathActions.svelte'

  // Files that need a mention, folded under a line that says why.
  interface Props {
    title: string
    /** The folder they are in. */
    folder: string
    /** Paths in it, each one once. */
    files: string[]
  }

  let { title, folder, files }: Props = $props()

  /** More would slow the window down, and nobody reads that far. */
  const listed = 200
</script>

<details>
  <summary>{title}</summary>
  <ul>
    {#each files.slice(0, listed) as file (file)}<li><span class="path">{file}</span> <PathActions path={fullPath(folder, file)} /></li>{/each}
  </ul>
  {#if files.length > listed}<p class="muted">{t('version.more', { count: files.length - listed })}</p>{/if}
</details>
