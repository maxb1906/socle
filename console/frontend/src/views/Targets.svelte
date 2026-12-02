<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { t, tx } from '../lib/i18n.svelte'
  import { app, go, newRun, toast } from '../lib/state.svelte'
  import type { Group, Preflight, Profile, Target } from '../lib/types'

  let profiles = $state<Profile[]>([])
  let groups = $state<Group[]>([])
  let text = $state('')
  let ou = $state('')
  let groupName = $state('')
  let preflight = $state<Preflight[] | null>(null)
  let busy = $state(false)

  onMount(async () => {
    const b = await api()
    profiles = await b.Profiles()
    groups = (await b.Groups()) ?? []
    if (app.targets.length === 0) app.targets = [await b.LocalTarget()]
  })

  const profile = $derived(profiles.find((p) => p.id === app.profile))
  const remote = $derived(app.targets.filter((x) => !x.local).length)

  function add(list: Target[]) {
    const seen = new Set(app.targets.map((x) => (x.local ? '\u0000' : (x.host || '').toLowerCase())))
    for (const x of list) {
      const k = x.local ? '\u0000' : (x.host || '').toLowerCase()
      if (!seen.has(k)) {
        seen.add(k)
        app.targets.push(x)
      }
    }
  }

  async function addText() {
    try {
      add(await (await api()).ParseTargets(text))
      text = ''
    } catch (e) {
      app.error = String(e)
    }
  }

  async function addLocal() {
    add([await (await api()).LocalTarget()])
  }

  async function importFrom(kind: string) {
    try {
      const r = await (await api()).Import(kind, ou)
      if (!r) return
      add(r.targets)
      if (r.site && !app.ref.site) app.ref.site = r.site
      toast(t('targets.count', { n: r.targets.length }))
    } catch (e) {
      app.error = String(e)
    }
  }

  function loadGroup(g: Group) {
    add(g.targets)
    if (!app.ref.client) app.ref.client = g.client
    if (!app.ref.site) app.ref.site = g.site
    groupName = g.name
  }

  async function saveGroup() {
    try {
      const b = await api()
      await b.SaveGroup({ name: groupName, client: app.ref.client, site: app.ref.site, targets: app.targets.filter((x) => !x.local) })
      groups = (await b.Groups()) ?? []
      toast(t('targets.saved', { name: groupName, n: remote }))
    } catch (e) {
      app.error = String(e)
    }
  }

  async function runPreflight() {
    busy = true
    preflight = null
    try {
      const o = app.options
      preflight = await (await api()).Preflight(app.targets, o.ntlm, o.user, o.password)
    } catch (e) {
      app.error = String(e)
    } finally {
      busy = false
    }
  }
</script>

<h1>{t('gui.targets.title')}</h1>

<div class="cols">
  <section class="card">
    <h2>{t('gui.targets.profile')}</h2>
    <select bind:value={app.profile}>
      <option value="">—</option>
      {#each profiles as p}<option value={p.id}>{tx(p.label)}</option>{/each}
    </select>
    {#if profile}<p class="small mut">{tx(profile.description)}</p>{/if}

    <h2>{t('gui.targets.selection', { n: app.targets.length })}</h2>
    <table>
      <tbody>
        {#each app.targets as x, i}
          <tr>
            <td><strong>{x.name}</strong></td>
            <td class="mut small">{x.local ? t('confirm.local') : x.host}{#if x.note} · {x.note}{/if}</td>
            <td class="right"><button class="link" onclick={() => app.targets.splice(i, 1)}>{t('gui.remove')}</button></td>
          </tr>
        {/each}
      </tbody>
    </table>
    <div class="row">
      <button onclick={addLocal}>{t('gui.targets.add_local')}</button>
      <button onclick={() => (app.targets = [])}>{t('gui.targets.clear')}</button>
    </div>
    <label>{t('gui.targets.manual')}<textarea rows="3" bind:value={text} placeholder="PC-01, srv.client.local, 10.0.0.10-20"></textarea></label>
    <button onclick={addText} disabled={!text.trim()}>{t('gui.add')}</button>
  </section>

  <section class="card">
    <h2>{t('gui.targets.sources')}</h2>
    <div class="row">
      <button onclick={() => importFrom('arpent')}>{t('gui.targets.import_arpent')}</button>
      <button onclick={() => importFrom('trousseau')}>{t('gui.targets.import_trousseau')}</button>
    </div>
    <label>{t('flag.targets.ou')}<input bind:value={ou} placeholder="OU=Postes" /></label>
    <h3>{t('gui.targets.groups')}</h3>
    {#if groups.length === 0}<p class="mut small">{t('targets.none')}</p>{/if}
    <ul class="list">
      {#each groups as g}
        <li><button class="link" onclick={() => loadGroup(g)}>{g.client || '—'} · {g.site || '—'} · <strong>{g.name}</strong> ({g.targets.length})</button></li>
      {/each}
    </ul>
    <div class="row"><input bind:value={groupName} placeholder={t('flag.targets.name')} /><button onclick={saveGroup} disabled={!groupName || remote === 0}>{t('gui.targets.save_group')}</button></div>

    <h3>{t('gui.targets.reference')}</h3>
    <p class="small mut">{remote > 0 ? t('confirm.block.reference') : t('gui.targets.reference_local')}</p>
    <div class="grid2">
      <label>{t('syn.client')}<input bind:value={app.ref.client} /></label>
      <label>{t('syn.site')}<input bind:value={app.ref.site} /></label>
      <label>{t('syn.ticket')}<input bind:value={app.ref.ticket} /></label>
      <label>{t('syn.technician')}<input bind:value={app.ref.technician} /></label>
    </div>
  </section>
</div>

<section class="card">
  <h2>{t('gui.targets.options')}</h2>
  <div class="grid3">
    <label>{t('flag.run.report-lang')}<select bind:value={app.options.report_lang}><option value="">—</option><option value="fr">FR</option><option value="nl">NL</option><option value="en">EN</option></select></label>
    <label>{t('flag.run.parallel')}<input type="number" min="0" max="64" bind:value={app.options.parallel} /></label>
    <label class="check"><input type="checkbox" bind:checked={app.options.no_pdf} />{t('flag.run.no-pdf')}</label>
    <label class="check"><input type="checkbox" bind:checked={app.options.ntlm} />{t('flag.run.ntlm')}</label>
    <label class="check"><input type="checkbox" bind:checked={app.options.keep_remote} />{t('flag.run.keep-remote')}</label>
  </div>
  <div class="grid3">
    <label>{t('gui.targets.user')}<input bind:value={app.options.user} placeholder="DOMAINE\utilisateur" autocomplete="off" /></label>
    <label>{t('gui.targets.password')}<input type="password" bind:value={app.options.password} autocomplete="off" /></label>
    <label>{t('gui.targets.overrides')}<input bind:value={app.options.overrides} placeholder="jalon.cibles=https://erp.client.local" /></label>
  </div>
  <p class="small mut">{t('gui.targets.password_note')}</p>
  <div class="row">
    <button onclick={runPreflight} disabled={busy || remote === 0 || !app.init?.remote_supported}>{busy ? t('gui.busy') : t('gui.targets.preflight')}</button>
    <button class="primary" onclick={() => { newRun(); go('launch') }} disabled={!app.profile || app.targets.length === 0}>{t('gui.targets.next')}</button>
  </div>
  {#if remote > 0 && !app.init?.remote_supported}<p class="bad small">{t('confirm.block.no_remote')}</p>{/if}
  {#if preflight}
    {#each preflight as r}
      <div class="pre"><strong>{r.machine}</strong> ({r.host}) — <span class:ok={r.ok} class:bad={!r.ok}>{r.ok ? t('preflight.ready') : t('preflight.not_ready')}</span>
        <ul>{#each r.texts ?? [] as l}<li class="small">{l}</li>{/each}</ul></div>
    {/each}
  {/if}
</section>
