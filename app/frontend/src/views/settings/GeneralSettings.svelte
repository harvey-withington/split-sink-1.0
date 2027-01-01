<script lang="ts">
  import AISettings from './AISettings.svelte'
  import VSCodeSettings from './VSCodeSettings.svelte'
  import SettingsFold from '../../components/SettingsFold.svelte'
  import { app, type AppState, type Feature } from '../../lib/bridge'
  import { t } from '../../lib/i18n'
  import { appearance, setTheme, themes } from '../../lib/theme.svelte'
  import { attempt } from '../../lib/ui.svelte'

  interface Props {
    state: AppState
  }

  let { state: current }: Props = $props()

  const features: Feature[] = ['explorerMenu', 'startWithWindows']

  async function toggle(feature: Feature, box: HTMLInputElement): Promise<void> {
    if (!(await attempt(() => app().SetFeature(feature, box.checked)))) box.checked = current.features[feature]
  }
</script>

<SettingsFold id="appearance" title={t('settings.appearance')} summary={t(`theme.${appearance.theme}`)}>
  <div class="segment" role="group" aria-label={t('settings.appearance')}>
    {#each themes as theme (theme)}
      <button aria-pressed={appearance.theme === theme} onclick={() => setTheme(theme)}>{t(`theme.${theme}`)}</button>
    {/each}
  </div>
</SettingsFold>

{#each features as feature (feature)}
  <SettingsFold id={feature} title={t(`settings.${feature}`)} summary={t(current.features[feature] ? 'on' : 'off')}>
    <label class="check">
      <input type="checkbox" checked={current.features[feature]} onchange={(event) => toggle(feature, event.currentTarget)} />
      {t(`settings.${feature}Label`)}
    </label>
    <p class="muted">{t(`settings.${feature}Hint`)}</p>
  </SettingsFold>
{/each}

<AISettings state={current} />

<VSCodeSettings />

<p class="muted">{t('settings.version', { version: current.version })}</p>

<style>
  .segment {
    display: inline-flex;
    padding: 3px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-base);
  }

  .segment button {
    padding: 4px 13px;
    border: none;
    background: none;
    color: var(--text-secondary);
  }

  .segment [aria-pressed='true'],
  .segment [aria-pressed='true']:hover:not(:disabled) {
    background: var(--accent);
    color: var(--on-color);
  }
</style>
