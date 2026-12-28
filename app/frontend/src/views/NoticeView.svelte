<script lang="ts">
  import PathLine from '../components/PathLine.svelte'
  import { app, type Request } from '../lib/bridge'
  import { t } from '../lib/i18n'
  import { attempt } from '../lib/ui.svelte'

  interface Props {
    /** One of kind notProject or copied. */
    request: Request
    onsyncto: (folder: string) => void
    ondone: (root: string) => void
    oncancel: () => void
  }

  let { request, onsyncto, ondone, oncancel }: Props = $props()

  async function separate(): Promise<void> {
    if (await attempt(() => app().Separate(request.path))) ondone(request.path)
  }

  const makeProject = () => attempt(async () => ondone(await app().AddProject(request.path)))
</script>

<div class="page">
  {#if request.kind === 'copied'}
    <h1>{t('notice.copiedTitle')}</h1>
    <PathLine label={t('notice.copy')} path={request.path} />
    <PathLine label={t('notice.original')} path={request.detail} />
    <p>{t('notice.copied')}</p>
  {:else}
    <h1>{t('notice.notProjectTitle')}</h1>
    <PathLine path={request.path} />
    <p>{t('notice.notProject')}</p>
  {/if}
  <div class="row">
    {#if request.kind === 'copied'}
      <button class="primary" onclick={separate}>{t('notice.separate')}</button>
    {:else}
      <button class="primary" onclick={makeProject}>{t('notice.makeProject')}</button>
      <button onclick={() => onsyncto(request.path)}>{t('notice.partOfProject')}</button>
    {/if}
    <button onclick={oncancel}>{t('cancel')}</button>
  </div>
</div>
