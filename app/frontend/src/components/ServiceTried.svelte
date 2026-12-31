<script lang="ts">
  import { onMount } from 'svelte'
  import { app } from '../lib/bridge'
  import { formatDate } from '../lib/format'
  import { t } from '../lib/i18n'
  import { findService, loadServices, serviceName } from '../lib/services.svelte'
  import { attempt } from '../lib/ui.svelte'

  // Whether anybody has said that a service works, and buttons to say so. Shows
  // nothing for a service that isn't Split Sink's own.
  interface Props {
    service: string
    /** Which kind of it, or ''. */
    variant: string
    /** Offer the buttons, to someone who can have tried it. */
    ask?: boolean
  }

  let { service, variant, ask = false }: Props = $props()

  const found = $derived(findService(service, variant))

  onMount(loadServices)

  const said = $derived.by(() => {
    if (!found) return ''
    if (found.date) return t(`services.${found.status}`, { date: formatDate(found.date) })
    return t(ask ? 'services.untested' : 'services.untestedLong')
  })

  const report = (works: boolean) => attempt(() => app().ReportService(service, variant, works))
</script>

{#if found}
  {const name = $derived(serviceName(found))}
  <div class="row tried">
    <span class={found.status}>{said}</span>
    {#if ask}
      <span class="row">
        <button aria-label={t('services.workedLabel', { name })} onclick={() => report(true)}>{t('services.worked')}</button>
        <button aria-label={t('services.hasIssuesLabel', { name })} onclick={() => report(false)}>{t('services.hasIssues')}</button>
      </span>
    {/if}
  </div>
{/if}

<style>
  .tried {
    justify-content: space-between;
    font-size: 12.5px;
  }

  .tried > span:first-child {
    flex: 1;
  }

  .untested {
    color: var(--text-secondary);
  }

  .works {
    color: var(--success-text);
  }

  .issues {
    color: var(--warning-text);
  }

  button {
    padding: 2px 8px;
    font-size: 12px;
  }
</style>
