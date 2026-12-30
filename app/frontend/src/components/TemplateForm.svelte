<script lang="ts">
  import { labelOf } from '../lib/accounts'
  import { app, errorText, type Account, type Template, type TemplatePlan } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'
  import PathLine from './PathLine.svelte'

  // Makes a new project from a Folder Templates template, and says first which
  // folder that will be.
  interface Props {
    /** The template's folder. */
    folder: string
    template: Template
    accounts: Account[]
    ondone: (root: string) => void
    oncancel: () => void
  }

  let { folder, template, accounts, ondone, oncancel }: Props = $props()

  /** By the question's name. */
  let answers = $state<Record<string, string>>({})
  let moved = $state('')
  /** Accounts to use in place of those that this PC doesn't have. */
  let instead = $state<Record<string, string>>({})
  let plan = $state<TemplatePlan | null>(null)
  let problem = $state('')
  let making = $state(false)

  const parent = $derived(moved || template.parent)
  const given = $derived(Object.fromEntries(template.questions.map((q) => [q.name, (answers[q.name] ?? q.default).trim()])))
  const complete = $derived(template.questions.every((q) => !q.required || given[q.name]))

  $effect(() => {
    const [to, values] = [parent, given]
    const isLatest = () => to === parent && values === given
    if (!complete) {
      plan = null
      problem = ''
      return
    }
    app()
      .PlanTemplate(folder, to, values)
      .then(
        (found) => isLatest() && ([plan, problem] = [found, '']),
        (err: unknown) => isLatest() && ([plan, problem] = [null, errorText(err)]),
      )
  })

  const pick = () =>
    attempt(async () => {
      moved = (await app().PickFolder(t('template.parentTitle'), parent)) || moved
    })

  async function make(event: SubmitEvent): Promise<void> {
    event.preventDefault()
    making = true
    let root = ''
    await attempt(async () => {
      root = await app().AddFromTemplate(folder, parent, given, $state.snapshot(instead))
      await app().Suggest(root)
    })
    making = false
    if (root) ondone(root)
  }
</script>

<form aria-label={t('template.title', { name: template.name })} onsubmit={make}>
  <h2>{t('template.title', { name: template.name })}</h2>
  {#if template.description}<p class="muted">{template.description}</p>{/if}

  {#each template.questions as q (q.name)}
    <label>
      {q.label}
      <input
        value={answers[q.name] ?? q.default}
        placeholder={q.placeholder}
        required={q.required}
        disabled={making}
        spellcheck="false"
        oninput={(event) => (answers[q.name] = event.currentTarget.value)}
      />
    </label>
  {/each}

  <label>
    {t('template.parent')}
    <span class="row">
      <input class="wide" value={parent} readonly />
      <button type="button" disabled={making} onclick={pick}>{t('add.choose')}</button>
    </span>
  </label>

  {#each plan?.missing ?? [] as missing (missing)}
    <label>
      {t('template.missing', { account: missing })}
      <select
        value={instead[missing] ?? ''}
        disabled={making}
        onchange={(event) => (instead[missing] = event.currentTarget.value)}
      >
        <option value="">{t('template.connectLater', { account: missing })}</option>
        {#each accounts as one (one.name)}<option value={one.name}>{labelOf(one)}</option>{/each}
      </select>
    </label>
  {/each}

  <div role="status">
    {#if plan}<PathLine label={t('add.target')} path={plan.project} />{/if}
    {#if plan?.exists}<p class="error">{t('template.exists')}</p>{/if}
    {#if problem}<p class="error">{problem}</p>{/if}
  </div>

  <div class="row">
    <button class="primary" disabled={making || !plan || plan.exists}>{t('template.make')}</button>
    <button type="button" disabled={making} onclick={oncancel}>{t('cancel')}</button>
  </div>
</form>

<style>
  form {
    display: grid;
    gap: var(--gap);
  }

  h2,
  p {
    margin: 0;
  }

  h2 {
    font-size: 15px;
  }

  label {
    display: grid;
    gap: 4px;
  }

  .wide {
    flex: 1;
    min-width: 0;
  }
</style>
