<script lang="ts">
  import { app, type Conflict, type Keep, type Version } from '../lib/bridge'
  import { formatBytes, formatTime } from '../lib/format'
  import { t, tn } from '../lib/i18n'
  import { fullPath } from '../lib/tree'
  import { attempt } from '../lib/ui.svelte'
  import PathActions from './PathActions.svelte'

  // Files that changed on this PC and somewhere else since the last sync. Only
  // the user knows which to keep.
  interface Props {
    root: string
    /** The routed folder the files are in; "" for those in git. */
    folder: string
    files: Conflict[]
    /** The other side, in words. */
    place: string
  }

  let { root, folder, files, place }: Props = $props()

  /** More would slow the window down; "all" is for those. */
  const listed = 100

  const answers = $derived<[Keep, string][]>([
    ['here', t('conflict.keepHere')],
    ['there', t('conflict.keepThere', { place })],
    ['both', t('conflict.keepBoth')],
  ])

  const isThere = (version: Version) => version.size > 0 || formatTime(version.time) !== ''
  const describe = (version: Version) =>
    isThere(version)
      ? [formatTime(version.time), formatBytes(version.size)].filter(Boolean).join(', ')
      : t('conflict.deleted')
  const newer = (a: Version, b: Version) => isThere(a) && isThere(b) && Date.parse(a.time) > Date.parse(b.time)

  const keep = (paths: string[], what: Keep) => attempt(() => app().Resolve(root, folder, paths, what))
</script>

{#snippet version(where: string, one: Version, other: Version)}
  <span>{where}: {describe(one)}{#if newer(one, other)}{' '}<strong>{t('conflict.newer')}</strong>{/if}</span>
{/snippet}

<div class="conflicts" role="group" aria-label={tn('conflict.title', files.length, { place })}>
  <p><strong>{tn('conflict.title', files.length, { place })}</strong></p>
  <ul>
    {#each files.slice(0, listed) as file (file.path)}
      <li>
        <div><span class="path">{file.path}</span> <PathActions path={fullPath(root, folder ? `${folder}/${file.path}` : file.path)} /></div>
        <div class="versions muted">
          {@render version(t('place.here'), file.here, file.there)}
          {@render version(place, file.there, file.here)}
        </div>
        <div class="row">
          {#each answers as [what, label] (what)}
            {#if what !== 'both' || (isThere(file.here) && isThere(file.there))}
              <button aria-label={t('conflict.keepLabel', { answer: label, path: file.path })} onclick={() => keep([file.path], what)}>
                {label}
              </button>
            {/if}
          {/each}
        </div>
      </li>
    {/each}
  </ul>
  {#if files.length > listed}<p class="muted">{t('files.more', { count: files.length - listed })}</p>{/if}
  {#if files.length > 1}
    <div class="row all">
      <span>{t('conflict.all', { count: files.length })}</span>
      {#each answers as [what, label] (what)}
        <button aria-label={t('conflict.allLabel', { answer: label })} onclick={() => keep(files.map((file) => file.path), what)}>{label}</button>
      {/each}
    </div>
  {/if}
  <p class="muted">{t(folder ? 'conflict.safeAccount' : 'conflict.safeGit', { place })}</p>
</div>

<style>
  .conflicts {
    margin: 4px 0;
    padding: 10px 12px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
  }

  p {
    margin: 0;
  }

  ul {
    display: grid;
    gap: 12px;
    margin: 8px 0;
    padding: 0;
    list-style: none;
  }

  .versions {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 20px;
    margin: 2px 0 6px;
  }

  .all {
    margin-bottom: 8px;
    padding-top: 8px;
    border-top: 1px solid var(--border-muted);
  }
</style>
