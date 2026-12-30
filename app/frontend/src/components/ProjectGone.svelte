<script lang="ts">
  import { app, type Problem, type Project } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'
  import ProblemText from './ProblemText.svelte'

  // In place of a project that isn't where it was: moved, decoupled or deleted.
  // Only the user knows what was meant by it.
  interface Props {
    project: Project
    problem: Problem
  }

  let { project, problem }: Props = $props()

  const moved = $derived(problem.code === 'projectMoved')
  const forget = () => attempt(() => app().Forget(project.root))
  const repair = () => attempt(() => app().Repair(project.root))
  const useNewPlace = () =>
    attempt(async () => {
      await app().AddProject(problem.detail)
    })
</script>

<div>
  <ProblemText {problem} />
  <div class="row">
    {#if moved}<button class="primary" onclick={useNewPlace}>{t('gone.useNewPlace')}</button>{/if}
    <button onclick={forget}>{t('gone.remove')}</button>
    {#if problem.code === 'projectMissing'}<button onclick={repair}>{t('gone.repair')}</button>{/if}
  </div>
  <p class="muted">{t(problem.code === 'projectMissing' ? 'gone.repairHint' : 'gone.hint')}</p>
</div>
