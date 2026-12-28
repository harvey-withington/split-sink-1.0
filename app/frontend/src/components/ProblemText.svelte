<script lang="ts">
  import type { Problem } from '../lib/bridge'
  import { t } from '../lib/i18n'

  interface Props {
    problem: Problem
  }

  let { problem }: Props = $props()
</script>

<p class="error" role="alert">{t(`problem.${problem.code}`, { detail: problem.detail })}</p>
