import { app, type Recipe, type RecipeList } from './bridge'
import { attempt } from './ui.svelte'

// What this PC can connect to, apart from Google Drive. A form and the list of
// recipes from others show the same.

let list = $state<RecipeList>({ recipes: [], folder: '' })

export const recipes = {
  get all(): Recipe[] {
    return list.recipes
  },
  get folder(): string {
    return list.folder
  },
}

export const loadRecipes = (): Promise<boolean> =>
  attempt(async () => {
    list = await app().Recipes()
  })

export const approveRecipe = async (recipe: Recipe): Promise<void> => {
  await attempt(() => app().ApproveRecipe(recipe.id, recipe.hash))
  await loadRecipes() // also if it had changed
}
