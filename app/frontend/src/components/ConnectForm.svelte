<script lang="ts">
  import { onMount } from 'svelte'
  import { find } from '../lib/accounts'
  import { app, type AppState } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { loadRecipes, recipes } from '../lib/recipes.svelte'
  import { attempt, showToast } from '../lib/ui.svelte'
  import GoogleClient from './GoogleClient.svelte'
  import PlaceFields from './PlaceFields.svelte'
  import ServiceTried from './ServiceTried.svelte'

  // Connects Google Drive, which signs in in the browser, or another service by
  // its recipe.
  interface Props {
    state: AppState
    /** The nickname to suggest. */
    suggested?: string
    onconnected?: (nickname: string) => void
  }

  let { state: current, suggested, onconnected }: Props = $props()

  const google = 'google'

  let service = $state(google)
  /** What the user typed, if anything. */
  let typed = $state<string | null>(null)
  let answers = $state<Record<string, string>>({})
  let connecting = $state(false)

  const recipe = $derived(recipes.all.find(({ id }) => id === service))
  /** Which kind of the service, by the recipe's question for it. */
  const variant = $derived.by(() => {
    const question = recipe?.ask?.find(({ option }) => option === 'provider' || option === 'vendor')
    return question ? (answers[question.option] ?? question.default) : ''
  })
  const nickname = $derived(typed ?? suggested ?? (recipe ? recipe.id : 'personal'))
  const blocked = $derived(!recipe && !current.googleReady)

  onMount(loadRecipes)

  async function connect(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    const name = nickname.trim()
    const place = recipe
    connecting = true
    const worked = await attempt(() =>
      place ? app().ConnectPlace(name, place.id, $state.snapshot(answers)) : app().Connect(name),
    )
    connecting = false
    // Cancelling isn't an error, so look whether the account is there.
    if (!worked || !find((await app().State()).accounts, name)) return
    answers = {}
    typed = null
    showToast(t('account.connected', { name }))
    onconnected?.(name)
  }

  function choose(id: string): void {
    service = id
    answers = {}
  }
</script>

<form onsubmit={connect}>
  <label>
    {t('account.service')}
    <select value={service} disabled={connecting} onchange={(event) => choose(event.currentTarget.value)}>
      <option value={google}>{t('account.google')}</option>
      {#each recipes.all.filter((one) => !one.problem) as one (one.id)}
        <option value={one.id} disabled={!one.approved}>
          {one.approved ? one.name : t('account.notApproved', { name: one.name })}
        </option>
      {/each}
    </select>
  </label>
  {#if recipe?.about}<p class="muted">{recipe.about}</p>{/if}
  <label>
    {t('account.nickname')}
    <input value={nickname} oninput={(event) => (typed = event.currentTarget.value)} disabled={blocked || connecting} required />
  </label>
  <p class="muted">{t('account.nicknameHint')}</p>
  {#if recipe}
    {#key recipe.id}<PlaceFields questions={recipe.ask ?? []} bind:answers disabled={connecting} />{/key}
  {/if}
  <ServiceTried {service} {variant} />
  <div class="row">
    <button disabled={blocked || connecting}>
      {connecting ? t(recipe ? 'account.connecting' : 'account.waiting') : t('account.connectNow')}
    </button>
    {#if connecting && !recipe}
      <button type="button" onclick={() => attempt(() => app().CancelConnect())}>{t('cancel')}</button>
    {/if}
  </div>
</form>

{#if blocked}<GoogleClient state={current} />{/if}

<style>
  form {
    display: grid;
    gap: var(--gap);
    width: min(420px, 100%);
  }

  label {
    display: grid;
    gap: 4px;
  }

  p {
    margin: 0;
  }

  .row {
    justify-self: start;
  }
</style>
