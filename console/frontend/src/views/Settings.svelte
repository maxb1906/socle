<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import { app, toast } from '../lib/state.svelte'
  import type { Config } from '../lib/types'

  let cfg = $state<Config | null>(null)
  let recipients = $state('')
  let toolTimeout = $state(0)
  let budget = $state(0)
  const NS = 60_000_000_000

  onMount(async () => {
    const c = await (await api()).GetConfig()
    c.issuer ||= {}
    cfg = c
    recipients = (c.scelle_recipients ?? []).join('\n')
    toolTimeout = Math.round((c.tool_timeout ?? 0) / NS)
    budget = Math.round((c.budget ?? 0) / NS)
  })

  async function save() {
    if (!cfg) return
    try {
      const c = $state.snapshot(cfg)
      c.scelle_recipients = recipients.split(/\s+/).filter(Boolean)
      c.tool_timeout = toolTimeout * NS
      c.budget = budget * NS
      c.parallel = Number(c.parallel) || 8
      await (await api()).SaveConfig(c)
      toast(t('gui.settings.saved'))
    } catch (e) {
      app.error = String(e)
    }
  }
  async function logo() {
    try {
      const n = await (await api()).ChooseLogo()
      if (n && cfg) cfg.issuer.logo = n
    } catch (e) {
      app.error = String(e)
    }
  }
</script>

<h1>{t('gui.settings.title')}</h1>
{#if cfg}
  <div class="cols">
    <section class="card">
      <h2>{t('gui.settings.common')}</h2>
      <p class="small mut">{t('gui.settings.common_note')}</p>
      <label>{t('syn.technician')}<input bind:value={cfg.technician} /></label>
      <div class="grid2">
        <label>{t('gui.settings.lang')}<select bind:value={cfg.lang}><option value="">—</option><option value="fr">FR</option><option value="nl">NL</option><option value="en">EN</option></select></label>
        <label>{t('flag.run.report-lang')}<select bind:value={cfg.report_lang}><option value="">—</option><option value="fr">FR</option><option value="nl">NL</option><option value="en">EN</option></select></label>
      </div>
      <h3>{t('gui.settings.issuer')}</h3>
      <div class="grid2">
        <label>{t('gui.settings.company')}<input bind:value={cfg.issuer.company} /></label>
        <label>{t('gui.settings.name')}<input bind:value={cfg.issuer.name} /></label>
        <label>{t('gui.settings.contact')}<input bind:value={cfg.issuer.contact} /></label>
        <label>{t('gui.settings.color')}<input bind:value={cfg.issuer.color} placeholder="#1f5f8b" /></label>
      </div>
      <label>{t('gui.settings.legal')}<textarea rows="3" bind:value={cfg.issuer.legal}></textarea></label>
      <div class="row"><span class="small">{t('gui.settings.logo')} : {cfg.issuer.logo || '—'}</span><button onclick={logo}>{t('gui.settings.choose')}</button></div>
    </section>
    <section class="card">
      <h2>{t('gui.settings.console')}</h2>
      <div class="grid2">
        <label>{t('flag.run.parallel')}<input type="number" min="1" max="64" bind:value={cfg.parallel} /></label>
        <label>{t('gui.settings.tool_timeout')}<input type="number" min="0" bind:value={toolTimeout} /></label>
        <label>{t('gui.settings.budget')}<input type="number" min="0" bind:value={budget} /></label>
        <label>{t('gui.settings.browser')}<input bind:value={cfg.browser} /></label>
      </div>
      <h3>{t('gui.settings.remote')}</h3>
      <label class="check"><input type="checkbox" bind:checked={cfg.ntlm} />{t('flag.run.ntlm')}</label>
      <label class="check"><input type="checkbox" bind:checked={cfg.https_only} />{t('gui.settings.https_only')}</label>
      <label>{t('gui.settings.remote_dir')}<input bind:value={cfg.remote_dir} /></label>
      <label>{t('gui.settings.recipients')}<textarea rows="3" bind:value={recipients} placeholder="age1…"></textarea></label>
      <p class="small mut">{t('gui.settings.recipients_note')}</p>
      <div class="row">
        <button onclick={() => api().then((b) => b.OpenDataDir('profils'))}>{t('gui.settings.profiles')}</button>
        <button onclick={() => api().then((b) => b.OpenDataDir(''))}>{t('gui.settings.data')}</button>
      </div>
    </section>
  </div>
  <div class="row"><button class="primary" onclick={save}>{t('gui.save')}</button></div>
{/if}
