<script lang="ts">
  import CopyButton from '../../components/CopyButton.svelte'
  import PathLine from '../../components/PathLine.svelte'
  import SettingsFold from '../../components/SettingsFold.svelte'
  import { app, type AppState } from '../../lib/bridge'
  import { t } from '../../lib/i18n'
  import { attempt } from '../../lib/ui.svelte'

  interface Props {
    state: AppState
  }

  let { state: current }: Props = $props()

  const command = $derived(`claude mcp add --scope user split-sink -- "${current.commandLine}" mcp`)

  async function toggle(box: HTMLInputElement): Promise<void> {
    if (!(await attempt(() => app().SetAIAccess(box.checked)))) box.checked = current.aiAccess
  }
</script>

<SettingsFold id="aiAccess" title={t('settings.aiAccess')} summary={t(current.aiAccess ? 'on' : 'off')}>
  <label class="check">
    <input type="checkbox" checked={current.aiAccess} onchange={(event) => toggle(event.currentTarget)} />
    {t('settings.aiAccessLabel')}
  </label>
  <p class="muted">{t('settings.aiAccessHint')}</p>
  {#if current.commandLine}
    <p>{t('settings.aiAccessSetup')}</p>
    <p><code>{command}</code> <CopyButton text={command} kind="command" /></p>
    <p>{t('settings.aiAccessOther')}</p>
    <PathLine path={current.commandLine} />
  {:else}
    <p class="error">{t('settings.aiAccessMissing')}</p>
  {/if}
</SettingsFold>

<style>
  code {
    color: var(--text-primary);
    overflow-wrap: anywhere;
    user-select: text;
  }
</style>
