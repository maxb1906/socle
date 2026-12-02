<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { fmtDate, t, tx } from '../lib/i18n.svelte'
  import { app, go, newRun } from '../lib/state.svelte'
  import type { Entry, Profile, ToolsView } from '../lib/types'

  let profiles = $state<Profile[]>([])
  let recent = $state<Entry[]>([])
  let tools = $state<ToolsView | null>(null)

  onMount(async () => {
    const b = await api()
    profiles = await b.Profiles()
    recent = ((await b.Dossiers()) ?? []).slice(0, 6)
    tools = await b.Tools(false)
  })

  function pick(p: Profile) {
    newRun()
    app.profile = p.id
    go('targets')
  }
  const usable = $derived(tools ? tools.rows.filter((r) => r.usable).length : 0)
</script>

<h1>{t('gui.home.title')}</h1>
{#if app.init?.subtitle}<p><strong>{tx(app.init.subtitle)}</strong></p>{/if}
<p class="mut">{t('gui.home.lead')}</p>

<section class="tiles">
  {#each profiles as p}
    {@const blocking = (p.issues ?? []).filter((i) => i.blocking).length}
    <button class="tile" class:selected={app.profile === p.id} onclick={() => pick(p)}>
      <div class="tile-title">{tx(p.label)}</div>
      <div class="small">{tx(p.description)}</div>
      <div class="tile-foot">
        <span class="chip">{t('profiles.duration', { min: Math.round(p.duration.min / 60), max: Math.ceil(p.duration.max / 60) })}</span>
        {#if p.local_only}<span class="chip warn">{t('gui.home.local_only')}</span>{/if}
        {#if blocking}<span class="chip bad">{t('gui.home.unavailable', { n: blocking })}</span>{/if}
      </div>
    </button>
  {/each}
</section>

<div class="cols">
  <section class="card">
    <h2>{t('gui.home.recent')}</h2>
    {#if recent.length === 0}<p class="mut">{t('dossiers.none')}</p>{/if}
    <ul class="list">
      {#each recent as d}
        <li>
          <button class="link" onclick={() => { app.dossier = d.id; go('results') }}>
            <span class="dot d-{d.Intervention.verdict}"></span>{fmtDate(d.Intervention.started)} — {d.Intervention.reference.client || '—'} · {d.Intervention.profile}
          </button>
        </li>
      {/each}
    </ul>
  </section>
  <section class="card">
    <h2>{t('gui.home.suite')}</h2>
    {#if tools}
      <p>{t('gui.home.tools_ready', { n: usable, total: tools.rows.length })}</p>
      {#if tools.manifest_error}<p class="bad small">{t('tools.no_manifest', { error: tools.manifest_error })}</p>{/if}
      <div class="chips">
        {#each tools.rows as r}<span class="chip" class:ok={r.usable} class:bad={r.present && !r.usable}>{r.name}</span>{/each}
      </div>
      <button class="link" onclick={() => go('tools')}>{t('gui.home.see_tools')}</button>
    {/if}
  </section>
</div>
