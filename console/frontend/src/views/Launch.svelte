<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { t, tx } from '../lib/i18n.svelte'
  import { app, go, newRun, pushLog, resetRun } from '../lib/state.svelte'
  import type { Prepared, Request } from '../lib/types'

  let prep = $state<Prepared | null>(null)
  let explicit = $state(false)
  let starting = $state(false)

  function request(): Request {
    const o = app.options
    return {
      profile: app.profile,
      targets: $state.snapshot(app.targets),
      reference: $state.snapshot(app.ref),
      report_lang: o.report_lang,
      overrides: o.overrides.split(/[\n;]/).map((s) => s.trim()).filter(Boolean),
      parallel: Number(o.parallel) || 0,
      no_pdf: o.no_pdf,
      ntlm: o.ntlm,
      keep_remote: o.keep_remote,
      user: o.user,
      password: o.password,
    }
  }

  onMount(async () => {
    if (app.status?.running) return
    if (!app.profile || app.targets.length === 0) return
    try {
      prep = await (await api()).Prepare(request())
    } catch (e) {
      app.error = String(e)
    }
  })

  async function start() {
    starting = true
    app.error = ''
    try {
      resetRun()
      app.status = { running: true, exit_code: 0 }
      await (await api()).Start(request(), explicit)
      pushLog(t('gui.launch.started'))
      // Le mot de passe n'est plus utile : il est effacé de la fenêtre.
      app.options.password = ''
    } catch (e) {
      app.status = null
      app.error = String(e)
    } finally {
      starting = false
    }
  }

  async function cancel(machine: string) {
    await (await api()).Cancel(machine)
  }

  // Suivi affiché pendant le bilan, puis jusqu'à la préparation d'un nouveau bilan.
  const running = $derived(app.status?.running === true || (app.status !== null && Object.keys(app.jobs).length > 0))
  const machines = $derived([...new Set(Object.values(app.jobs).map((j) => j.machine || '·'))])
  function jobsOf(m: string) {
    return Object.values(app.jobs).filter((j) => (j.machine || '·') === m)
  }
</script>

<h1>{t('gui.launch.title')}</h1>

{#if running}
  <section class="card">
    <div class="row space">
      <h2>{app.status?.running ? t('gui.launch.running') : t('gui.launch.finished')}</h2>
      {#if app.status?.running}<button class="danger" onclick={() => cancel('')}>{t('gui.launch.cancel_all')}</button>{/if}
      {#if app.status && !app.status.running}
        <div class="row">
          {#if app.status.id}<button class="primary" onclick={() => { app.dossier = app.status!.id!; go('results') }}>{t('gui.launch.see_results')}</button>{/if}
          <button onclick={() => { newRun(); go('home') }}>{t('gui.launch.new')}</button>
        </div>
      {/if}
    </div>
    <table class="live">
      <tbody>
        {#each machines as m}
          <tr>
            <td class="machine"><strong>{m === '·' ? t('run.console') : m}</strong>{#if app.machines[m]}<div class="small mut">{app.machines[m] === 'running' ? t('gui.launch.in_progress') : t('status.' + app.machines[m])}</div>{/if}
              {#if app.status?.running && m !== '·' && app.machines[m] === 'running'}<button class="link small" onclick={() => cancel(m)}>{t('gui.launch.cancel')}</button>{/if}</td>
            {#each jobsOf(m) as j}
              <td class="cell s-{j.status || j.state}">
                <div><strong>{j.key}</strong></div>
                <div class="bar"><span style="width:{j.state === 'running' ? j.progress : j.status ? 100 : 0}%"></span></div>
                <div class="small">{j.status ? t('status.' + j.status) : t('gui.state.' + j.state)}{#if j.findings} · {j.findings} ⚑{/if}</div>
                {#if j.err}<div class="small bad">{t(j.err, { detail: j.detail ?? '' })}</div>{/if}
              </td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
    {#if app.status?.err}<p class="bad">{app.status.err}</p>{/if}
  </section>
  <section class="card">
    <h2>{t('gui.launch.log')}</h2>
    <pre class="log">{app.log.join('\n')}</pre>
  </section>
{:else if prep}
  {@const c = prep.confirmation}
  <section class="card">
    <h2>{t('confirm.title', { profile: tx(c.label) })}</h2>
    <table>
      <thead><tr><th>{t('syn.machine')}</th>{#each c.steps as s}<th>{s}</th>{/each}</tr></thead>
      <tbody>
        {#each c.matrix as l}
          <tr><td><strong>{l.machine}</strong><div class="small mut">{l.local ? t('confirm.local') : l.host}</div></td>
            {#each l.cells as cell}<td class="cell c-{cell}">{t('confirm.cell.' + cell)}</td>{/each}</tr>
        {/each}
      </tbody>
    </table>
    <div class="cols">
      <div>
        <h3>{t('gui.launch.rights')}</h3>
        <ul>{#each c.rights ?? [] as r}<li>{r.tool} : {t('admin.' + r.admin)}</li>{/each}</ul>
        <h3>{t('gui.launch.duration')}</h3>
        <p>{t('confirm.duration', { min: Math.round(c.duration.per_machine_min / 60), max: Math.ceil(c.duration.per_machine_max / 60), total: Math.ceil(c.duration.total_max / 60) })}</p>
      </div>
      <div>
        <h3>{t('confirm.footprint')}</h3>
        <ul>{#each c.footprint ?? [] as f}<li class="small"><strong>{f.tool}</strong> : {tx(f.text)}</li>{/each}</ul>
      </div>
    </div>
    {#if c.needs_reference}<p>{t('confirm.reference', { client: app.ref.client, site: app.ref.site, ticket: app.ref.ticket, technician: app.ref.technician })}</p>{/if}
    <ul class="warnings">{#each prep.texts ?? [] as w}<li class:bad={w.startsWith('✗')}>{w}</li>{/each}</ul>
    {#if c.needs_explicit}<label class="check strong"><input type="checkbox" bind:checked={explicit} />{t('gui.launch.explicit')}</label>{/if}
    <div class="row">
      <button onclick={() => go('targets')}>{t('gui.back')}</button>
      <button class="primary" disabled={prep.blocked || starting || (c.needs_explicit && !explicit)} onclick={start}>{t('gui.launch.start')}</button>
    </div>
    {#if prep.blocked}<p class="bad">{t('confirm.blocked')}</p>{/if}
  </section>
{:else}
  <section class="card"><p class="mut">{t('gui.launch.nothing')}</p><button onclick={() => go('targets')}>{t('gui.nav.targets')}</button></section>
{/if}
