<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { fmtDate, t } from '../lib/i18n.svelte'
  import { app, go, toast } from '../lib/state.svelte'
  import type { Entry } from '../lib/types'

  let list = $state<Entry[]>([])
  let filter = $state('')
  let recipients = $state('')
  let passphrase = $state('')
  let selected = $state('')

  onMount(async () => {
    list = (await (await api()).Dossiers()) ?? []
  })

  const shown = $derived(list.filter((d) => !filter || (d.id + ' ' + d.Intervention.reference.ticket).toLowerCase().includes(filter.toLowerCase())))

  async function exportOne(id: string) {
    try {
      const p = await (await api()).Export(id, recipients.split(/[\s,]+/).filter(Boolean), passphrase)
      passphrase = ''
      if (p) toast(t('dossiers.exported', { path: p }))
    } catch (e) {
      app.error = String(e)
    }
  }
  async function verify(id: string) {
    try {
      const bad = (await (await api()).VerifyDossier(id)) ?? []
      toast(bad.length ? t('dossiers.altered', { list: bad.join(', ') }) : t('dossiers.verified'))
    } catch (e) {
      app.error = String(e)
    }
  }
</script>

<h1>{t('gui.dossiers.title')}</h1>
<div class="row">
  <input bind:value={filter} placeholder={t('gui.dossiers.filter')} />
  <button onclick={() => api().then((b) => b.OpenDataDir('dossiers'))}>{t('gui.results.open_folder')}</button>
</div>
<section class="card">
  {#if shown.length === 0}<p class="mut">{t('dossiers.none')}</p>{/if}
  <table>
    <thead><tr><th>{t('gui.dossiers.date')}</th><th>{t('syn.client')}</th><th>{t('syn.site')}</th><th>{t('gui.dossiers.profile')}</th><th>{t('syn.ticket')}</th><th>{t('syn.verdict')}</th><th></th></tr></thead>
    <tbody>
      {#each shown as d}
        {@const iv = d.Intervention}
        <tr class:selected={selected === d.id}>
          <td>{fmtDate(iv.started)}</td><td>{iv.reference.client}</td><td>{iv.reference.site}</td><td>{iv.profile}</td><td>{iv.reference.ticket}</td>
          <td><span class="dot d-{iv.verdict}"></span>{t('status.' + iv.verdict)}</td>
          <td class="right">
            <button class="link" onclick={() => { app.dossier = d.id; go('results') }}>{t('gui.open')}</button>
            <button class="link" onclick={() => verify(d.id)}>{t('gui.dossiers.verify')}</button>
            <button class="link" onclick={() => (selected = d.id)}>{t('gui.results.export')}</button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
</section>
{#if selected}
  <section class="card">
    <h2>{t('gui.dossiers.export_title')}</h2>
    <p class="small mut">{t('gui.dossiers.export_note')}</p>
    <div class="grid2">
      <label>{t('flag.dossiers.age')}<input bind:value={recipients} placeholder="age1…" /></label>
      <label>{t('flag.dossiers.passphrase')}<input type="password" bind:value={passphrase} autocomplete="off" /></label>
    </div>
    <div class="row"><button onclick={() => (selected = '')}>{t('gui.back')}</button><button class="primary" onclick={() => exportOne(selected)}>{t('gui.results.export')}</button></div>
  </section>
{/if}
