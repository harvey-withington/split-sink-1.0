<script lang="ts">
  import { app, type Question } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  // A field for each question of a recipe. The words are the recipe's own.
  interface Props {
    questions: Question[]
    /** By option; those without one have the question's default. */
    answers: Record<string, string>
    disabled: boolean
  }

  let { questions, answers = $bindable(), disabled }: Props = $props()

  const uid = $props.id()
  const answer = (q: Question) => answers[q.option] ?? q.default

  const browse = (q: Question) =>
    attempt(async () => {
      const found = await app().PickFolder(q.label, answer(q))
      if (found) answers[q.option] = found
    })
</script>

{#each questions as q, i (q.option)}
  {const hint = $derived(q.hint ? `${uid}-${i}` : undefined)}
  <div class="question">
    {#if q.kind === 'check'}
      <label class="check">
        <input
          type="checkbox"
          checked={answer(q) === 'true'}
          {disabled}
          aria-describedby={hint}
          onchange={(event) => (answers[q.option] = String(event.currentTarget.checked))}
        />
        {q.label}
      </label>
    {:else}
      <label for="{uid}-{i}-field">{q.optional ? t('account.optional', { label: q.label }) : q.label}</label>
      <div class="row field">
        {#if q.kind === 'choice'}
          <select
            id="{uid}-{i}-field"
            value={answer(q)}
            {disabled}
            aria-describedby={hint}
            onchange={(event) => (answers[q.option] = event.currentTarget.value)}
          >
            {#each q.choices ?? [] as choice (choice)}<option>{choice}</option>{/each}
          </select>
        {:else}
          <input
            id="{uid}-{i}-field"
            type={q.kind === 'secret' ? 'password' : 'text'}
            value={answer(q)}
            {disabled}
            required={!q.optional}
            autocomplete="off"
            spellcheck="false"
            aria-describedby={hint}
            oninput={(event) => (answers[q.option] = event.currentTarget.value)}
          />
        {/if}
        {#if q.kind === 'folder'}
          <button type="button" {disabled} onclick={() => browse(q)}>{t('account.browse')}</button>
        {/if}
      </div>
    {/if}
    {#if q.hint}<p class="muted" id={hint}>{q.hint}</p>{/if}
  </div>
{/each}

<style>
  .question {
    display: grid;
    gap: 4px;
  }

  .question p {
    margin: 0;
  }

  .field {
    flex-wrap: nowrap;
  }

  .field input {
    flex: 1;
    min-width: 0;
  }
</style>
