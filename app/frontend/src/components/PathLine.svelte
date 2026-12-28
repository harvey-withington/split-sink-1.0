<script lang="ts">
  import PathActions from './PathActions.svelte'

  interface Props {
    /** The full path of a folder or file. */
    path: string
    label?: string
  }

  let { path, label }: Props = $props()
</script>

<p>{#if label}{label}{' '}{/if}<strong class="path">{path}</strong> <PathActions {path} /></p>
