<script lang="ts">
  import { t } from '../lib/i18n'

  // Files that need a mention, folded under a line that says why.
  interface Props {
    title: string
    /** Paths, each one once. */
    files: string[]
  }

  let { title, files }: Props = $props()

  /** More would slow the window down, and nobody reads that far. */
  const listed = 200
</script>

<details>
  <summary>{title}</summary>
  <ul>
    {#each files.slice(0, listed) as file (file)}<li class="path">{file}</li>{/each}
  </ul>
  {#if files.length > listed}<p class="muted">{t('version.more', { count: files.length - listed })}</p>{/if}
</details>
