<script lang="ts">
  import Copy from '@lucide/svelte/icons/copy'
  import { app } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt, showToast } from '../lib/ui.svelte'

  interface Props {
    text: string
    /** What the text is; picks the button's words. */
    kind: 'path' | 'address'
    tabbable?: boolean
  }

  let { text, kind, tabbable = true }: Props = $props()

  const copy = () =>
    attempt(async () => {
      await app().CopyText(text)
      showToast(t(`${kind}.copied`))
    })
</script>

<button
  type="button"
  class="icon"
  tabindex={tabbable ? 0 : -1}
  title={t(`${kind}.copy`)}
  aria-label={t(`${kind}.copyLabel`, { [kind]: text })}
  onclick={copy}><Copy size={14} /></button
>
