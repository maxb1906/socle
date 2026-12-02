<script lang="ts">
  import { api, copyText } from '../lib/api'
  import { fmtDate, t, tx } from '../lib/i18n.svelte'
  import { app, go, newRun, toast } from '../lib/state.svelte'
  import type { DossierView, Summary } from '../lib/types'

  let view = $state<DossierView | null>(null)

  $effect(() => {
    const id = app.dossier
    if (!id) return
    api().then((b) => b.OpenDossier(id)).then((v) => {
      if (typeof (v.synthesis as unknown) === 'string') v.synthesis = JSON.parse(v.synthesis as unknown as string)
      view = v
    }).catch((e) => (app.error = String(e)))
  })

  async function open(rel: string) {
    try {
      await (await api()).OpenInDossier(app.dossier, rel)
    } catch (e) {
      app.error = String(e)
    }
  }
  async function copyTicket() {
    if (view && (await copyText(view.ticket))) toast(t('gui.results.copied'))
  }
  const toolName: Record<string, string> = { aplomb: 'Aplomb', arpent: 'Arpent', jalon: 'Jalon', releve: 'Relevé', cadastre: 'Cadastre', rodage: 'Rodage', tamis: 'Tamis', scelle: 'Scellé', trousseau: 'Trousseau' }
  const all = $derived(view ? [...(view.synthesis.domain_wide ?? []), ...(view.synthesis.summaries ?? []), ...(view.synthesis.post ? [view.synthesis.post] : [])] as Summary[] : [])
</script>

{#if !app.dossier}
  <h1>{t('gui.results.title')}</h1>
  <p class="mut">{t('gui.results.none')}</p>
  <button onclick={() => go('dossiers')}>{t('gui.nav.dossiers')}</button>
{:else if view}
  {@const s = view.synthesis}
  <h1>{tx(s.label)} — {s.Reference.client || t('gui.results.no_client')}</h1>
  <p class="mut">{fmtDate(s.started)} · {s.machines} {t('syn.machines').toLowerCase()}{#if s.Reference.ticket} · {s.Reference.ticket}{/if}</p>
  <div class="row">
    <button class="primary" onclick={() => open('synthese.html')}>{t('gui.results.open_html')}</button>
    {#if view.has_pdf}<button onclick={() => open('synthese.pdf')}>PDF</button>{/if}
    <button onclick={() => open('')}>{t('gui.results.open_folder')}</button>
    <button onclick={copyTicket}>{t('gui.results.copy_ticket')}</button>
    <button onclick={() => go('dossiers')}>{t('gui.results.export')}</button>
    <button onclick={() => { newRun(); go('home') }}>{t('gui.launch.new')}</button>
  </div>

  <section class="card">
    <div class="verdict v-{s.verdict}">{t('syn.verdict')} : {t('verdict.' + s.verdict)}</div>
    {#if s.interrupted}<p><strong>{t('syn.interrupted')}</strong></p>{/if}
    <div class="chips">
      <span class="chip bad">{s.counts.critical} {t('sev.critical')}</span><span class="chip bad">{s.counts.high} {t('sev.high')}</span>
      <span class="chip warn">{s.counts.medium} {t('sev.medium')}</span><span class="chip">{s.counts.low} {t('sev.low')}</span><span class="chip">{s.counts.info} {t('sev.info')}</span>
    </div>
  </section>

  <section class="card">
    <h2>{t('syn.matrix')}</h2>
    <table>
      <thead><tr><th>{t('syn.machine')}</th>{#each s.domains ?? [] as d}<th class="center">{t('domain.' + d)}</th>{/each}</tr></thead>
      <tbody>
        {#each s.rows ?? [] as r}
          <tr><td><strong>{r.machine}</strong>{#if r.os}<div class="small mut">{r.os}</div>{/if}{#if r.err}<div class="small bad">{t(r.err, { detail: r.detail ?? '' })}</div>{/if}</td>
            {#each r.cells as c}<td class="center">{#if c.status}<span class="dot d-{c.status}"></span>{t('status.' + c.status)}{:else}<span class="mut">–</span>{/if}</td>{/each}</tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section class="card">
    <h2>{t('syn.top', { n: (s.top ?? []).length })}</h2>
    {#if (s.top ?? []).length === 0}<p>{t('syn.no_finding')}</p>{/if}
    <table>
      <tbody>
        {#each s.top ?? [] as p}
          <tr><td class="sev sev-{p.finding.severity}">{t('sev.' + p.finding.severity)}</td><td>{p.machine || t('run.console')}</td><td>{toolName[p.tool] ?? p.tool}</td>
            <td>{#if p.link}<button class="link" onclick={() => open(p.link!)}>{tx(p.finding.title)}</button>{:else}{tx(p.finding.title)}{/if}{#if p.finding.hint}<div class="small mut">{tx(p.finding.hint)}</div>{/if}</td></tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section class="card">
    <h2>{t('syn.summaries')}</h2>
    {#each all as m}
      <div class="summary">
        <h3><span class="dot d-{m.status}"></span>{m.machine || t('run.console')} · {toolName[m.tool] ?? m.tool} — {t('status.' + m.status)}{#if m.score !== undefined && m.score !== null} · {t('syn.score', { score: m.score })}{/if}</h3>
        <div class="pre-line">{tx(m.text)}</div>
        {#if m.err}<div class="small bad">{t(m.err, { detail: m.detail ?? '' })}</div>{/if}
        <div class="small">{#each m.reports ?? [] as rp}<button class="link" onclick={() => open(rp.path)}>{rp.name}</button> {/each}</div>
      </div>
    {/each}
  </section>

  <section class="card">
    <h2>{t('syn.gaps')}</h2>
    {#if (s.gaps ?? []).length === 0}<p>{t('syn.no_gap')}</p>{/if}
    <ul>{#each s.gaps ?? [] as g}<li><strong>{g.machine || t('run.console')}{#if g.tool} · {toolName[g.tool] ?? g.tool}{/if}</strong> — {g.key ? t(g.key, { detail: g.detail ?? '' }) : tx(g.impact)}</li>{/each}</ul>
  </section>
{/if}
