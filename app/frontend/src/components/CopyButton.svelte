<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import Copy from '@lucide/svelte/icons/copy'
  import { app } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  interface Props {
    text: string
    /** What the text is; picks the button's words. */
    kind: 'path' | 'address' | 'command'
    tabbable?: boolean
  }

  let { text, kind, tabbable = true }: Props = $props()

  const copiedMs = 1400

  let copied = $state(false)
  let timer: ReturnType<typeof setTimeout> | undefined

  async function copy(): Promise<void> {
    if (!(await attempt(() => app().CopyText(text)))) return
    copied = true
    clearTimeout(timer)
    timer = setTimeout(() => (copied = false), copiedMs)
  }
</script>

<button
  type="button"
  class={['icon', { copied }]}
  tabindex={tabbable ? 0 : -1}
  title={t(copied ? `${kind}.copied` : `${kind}.copy`)}
  aria-label={copied ? t(`${kind}.copied`) : t(`${kind}.copyLabel`, { [kind]: text })}
  onclick={copy}>{#if copied}<Check size={14} />{:else}<Copy size={14} />{/if}</button
>

<style>
  button.copied,
  button.copied:hover:not(:disabled) {
    color: var(--success-text);
  }
</style>
