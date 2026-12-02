<script lang="ts">
  import { onMount } from 'svelte'
  import { api, emit, onEvent } from './lib/api'
  import { i18n, t, tx } from './lib/i18n.svelte'
  import { app, applyEvent, go, pushLog, type View } from './lib/state.svelte'
  import type { RunEvent, RunStatus } from './lib/types'
  import Home from './views/Home.svelte'
  import Targets from './views/Targets.svelte'
  import Launch from './views/Launch.svelte'
  import Results from './views/Results.svelte'
  import Dossiers from './views/Dossiers.svelte'
  import Tools from './views/Tools.svelte'
  import Settings from './views/Settings.svelte'

  let ready = $state(false)

  const nav: { id: View; key: string }[] = [
    { id: 'home', key: 'gui.nav.home' },
    { id: 'targets', key: 'gui.nav.targets' },
    { id: 'launch', key: 'gui.nav.launch' },
    { id: 'results', key: 'gui.nav.results' },
    { id: 'dossiers', key: 'gui.nav.dossiers' },
    { id: 'tools', key: 'gui.nav.tools' },
    { id: 'settings', key: 'gui.nav.settings' },
  ]

  async function setLang(l: string) {
    const b = await api()
    i18n.cat = await b.Strings(l)
    i18n.lang = l
  }

  onMount(async () => {
    const b = await api()
    app.init = await b.Init()
    // Édition : nom et couleur d'accent (Géomètre, Casse, Établi).
    if (app.init.accent) document.documentElement.style.setProperty('--accent', app.init.accent)
    if (app.init.app_name) document.title = app.init.app_name
    await setLang(app.init.lang)
    const cfg = await b.GetConfig()
    if (cfg.technician) app.ref.technician = cfg.technician
    onEvent('run:event', (e: RunEvent) => applyEvent(e, i18n.lang))
    onEvent('run:done', (s: RunStatus) => {
      app.status = s
      if (s.err) pushLog('✗ ' + s.err)
      else if (s.id) {
        app.dossier = s.id
        go('results')
      }
    })
    if (app.init.running) {
      app.status = await b.Status()
      go('launch')
    }
    ready = true
    emit('gui:ready')
  })
</script>

{#if ready}
  <div class="shell">
    <nav class="side">
      <div class="brand">
        <svg viewBox="0 0 64 64" width="30" height="30" aria-hidden="true"><rect x="4" y="4" width="56" height="56" rx="14" fill="var(--accent)" /><path d="M14 46 L32 16 L50 46 Z" fill="none" stroke="#fff" stroke-width="4" stroke-linejoin="round" /><circle cx="32" cy="36" r="4" fill="#fff" /></svg>
        <div><strong>{app.init?.app_name ?? 'Géomètre'}</strong><div class="mut small">{app.init?.kind ? tx(app.init.kind) + ' · ' : ''}{app.init?.version}</div></div>
      </div>
      {#each nav as n}
        <button class:active={app.view === n.id} onclick={() => go(n.id)}>{t(n.key)}{#if n.id === 'launch' && app.status?.running}<span class="pulse"></span>{/if}</button>
      {/each}
      <div class="grow"></div>
      <div class="langs">
        {#each app.init?.langs ?? [] as l}
          <button class="link" class:active={i18n.lang === l} onclick={() => setLang(l)}>{l.toUpperCase()}</button>
        {/each}
      </div>
    </nav>
    <main>
      {#if app.init?.data_fallback}<div class="banner warn">{t('cli.data_fallback', { dir: app.init.data_dir })}</div>{/if}
      {#if app.error}<div class="banner bad">{app.error}</div>{/if}
      {#if app.view === 'home'}<Home />
      {:else if app.view === 'targets'}<Targets />
      {:else if app.view === 'launch'}<Launch />
      {:else if app.view === 'results'}<Results />
      {:else if app.view === 'dossiers'}<Dossiers />
      {:else if app.view === 'tools'}<Tools />
      {:else if app.view === 'settings'}<Settings />{/if}
    </main>
    {#if app.toast}<div class="toast">{app.toast}</div>{/if}
  </div>
{/if}
