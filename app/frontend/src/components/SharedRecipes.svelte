<script lang="ts">
  import { onMount } from 'svelte'
  import type { Recipe } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { approveRecipe, loadRecipes, recipes } from '../lib/recipes.svelte'
  import PathLine from './PathLine.svelte'

  // Recipes from others, each with everything it does. None can be used before
  // the user has allowed it, and again after it has changed.
  const shared = $derived(recipes.all.filter((recipe) => !recipe.builtIn))

  const settings = (recipe: Recipe) => Object.entries(recipe.options ?? {}).map(([name, value]) => `${name}: ${value}`)
  const asks = (recipe: Recipe) => (recipe.ask ?? []).map((question) => `${question.label} (${question.option})`)

  onMount(loadRecipes)
</script>

<!-- Files are put in the folder while the window is in the background. -->
<svelte:window onfocus={loadRecipes} />

<p class="muted">{t('recipes.hint')}</p>
{#if recipes.folder}<PathLine path={recipes.folder} />{/if}

<ul>
  {#each shared as recipe (recipe.file)}
    <li>
      <div class="row between">
        <strong>{recipe.name}</strong>
        {#if recipe.problem}
          <span></span>
        {:else if recipe.approved}
          <span class="muted">{t('recipes.allowed')}</span>
        {:else}
          <button aria-label={t('recipes.allowLabel', { name: recipe.name })} onclick={() => approveRecipe(recipe)}>
            {t('recipes.allow')}
          </button>
        {/if}
      </div>
      {#if recipe.problem}
        <p class="error">{t('recipes.problem', { detail: recipe.problem })}</p>
      {:else}
        {#if recipe.about}<p>{recipe.about}</p>{/if}
        <dl class="muted">
          <dt>{t('recipes.uses')}</dt>
          <dd>{recipe.backend}</dd>
          {#if settings(recipe).length > 0}
            <dt>{t('recipes.sets')}</dt>
            <dd>{#each settings(recipe) as line (line)}<div class="path">{line}</div>{/each}</dd>
          {/if}
          <dt>{t('recipes.asks')}</dt>
          <dd>{asks(recipe).join(', ')}</dd>
        </dl>
      {/if}
    </li>
  {:else}
    <li class="muted">{t('recipes.none')}</li>
  {/each}
</ul>

<style>
  ul {
    display: grid;
    gap: var(--gap);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li:not(.muted) {
    padding: 8px 12px;
    border: 1px solid var(--border-muted);
    border-radius: var(--radius);
  }

  p {
    margin: 4px 0;
  }

  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 2px var(--gap);
    margin: 4px 0 0;
  }

  dd {
    min-width: 0;
    margin: 0;
  }
</style>
