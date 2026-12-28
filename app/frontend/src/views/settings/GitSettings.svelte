<script lang="ts">
  import { onMount } from 'svelte'
  import SettingsFold from '../../components/SettingsFold.svelte'
  import { app, type GitIdentity } from '../../lib/bridge'
  import { t } from '../../lib/i18n'
  import { attempt, showToast } from '../../lib/ui.svelte'

  let identity = $state<GitIdentity | null>(null)
  let name = $state('')
  let email = $state('')

  const changed = $derived(identity !== null && (name !== identity.name || email !== identity.email))
  const summary = $derived.by(() => {
    if (!identity) return ''
    if (identity.gitMissing) return t('settings.identityNoGit')
    return identity.name && identity.email ? `${identity.name}, ${identity.email}` : t('settings.identityUnset')
  })

  const load = () =>
    attempt(async () => {
      identity = await app().GetGitIdentity()
      name = identity.name
      email = identity.email
    })

  onMount(() => void load())

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    if (!(await attempt(() => app().SetGitIdentity(name, email)))) return
    showToast(t('settings.identitySaved'))
    await load()
  }
</script>

<SettingsFold id="identity" title={t('settings.identity')} {summary} warn={!identity?.name || !identity.email}>
  <p class="muted">{t('settings.identityHint')}</p>
  {#if identity?.gitMissing}
    <p>{t('version.gitMissing')}</p>
    <button onclick={() => attempt(() => app().DownloadGit())}>{t('version.downloadGit')}</button>
  {/if}
  <form onsubmit={save}>
    <fieldset disabled={!identity || identity.gitMissing}>
      <label>{t('version.name')} <input bind:value={name} required /></label>
      <label>{t('version.email')} <input type="email" bind:value={email} required /></label>
      <button class="primary" disabled={!changed}>{t('syncTo.save')}</button>
    </fieldset>
  </form>
</SettingsFold>

<style>
  fieldset {
    display: grid;
    justify-items: start;
    gap: var(--gap);
    margin: 0;
    padding: 0;
    border: none;
  }

  label {
    display: grid;
    gap: 4px;
    width: min(320px, 100%);
  }
</style>
