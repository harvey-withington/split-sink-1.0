<script lang="ts">
  import { t } from '../lib/i18n'
  import { serviceName, services } from '../lib/services.svelte'
  import ServiceTried from './ServiceTried.svelte'

  // Every service that Split Sink supports, and how it went for people.
</script>

<p class="muted">{t('services.hint')}</p>
<p class="muted">{t('services.private')}</p>
<ul>
  {#each services.all as one (`${one.id}/${one.variant}`)}
    <li>
      <strong>{serviceName(one)}</strong>
      <ServiceTried service={one.id} variant={one.variant} ask />
    </li>
  {/each}
</ul>

<style>
  p {
    margin: 0 0 8px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: grid;
    grid-template-columns: 190px 1fr;
    align-items: center;
    gap: var(--gap);
    padding: 6px 0;
  }

  li + li {
    border-top: 1px solid var(--border-muted);
  }
</style>
