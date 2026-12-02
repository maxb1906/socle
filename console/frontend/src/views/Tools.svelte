<script lang="ts">
  import { onMount } from 'svelte'
  import { api } from '../lib/api'
  import { t, tx } from '../lib/i18n.svelte'
  import { app } from '../lib/state.svelte'
  import type { LauncherView, ToolsView } from '../lib/types'

  let view = $state<ToolsView | null>(null)
  let busy = $state(false)
  let launchers = $state<LauncherView[]>([])

  async function load(verify: boolean) {
    busy = true
    try {
      view = await (await api()).Tools(verify)
    } finally {
      busy = false
    }
  }
  onMount(async () => {
    load(true)
    launchers = (await (await api()).Launchers()) ?? []
  })

  async function launch(id: string) {
    try {
      await (await api()).Launch(id)
    } catch (e) {
      app.error = String(e)
    }
  }

  async function openTool(id: string) {
    try {
      await (await api()).OpenTool(id)
    } catch (e) {
      app.error = String(e)
    }
  }
</script>

<h1>{t('gui.tools.title')}</h1>
{#if view}
  <p class="mut">{t('tools.dir', { dir: view.dir })}{#if view.suite} · {t('tools.suite', { version: view.suite, n: (view.rows ?? []).reduce((n, r) => n + (r.statuses?.length ?? 0), 0) })}{/if}</p>
  {#if view.manifest_error}<p class="bad">{t('tools.no_manifest', { error: view.manifest_error })}</p>{/if}
  <div class="row"><button onclick={() => load(true)} disabled={busy}>{busy ? t('gui.busy') : t('gui.tools.verify')}</button>
    <button onclick={() => api().then((b) => b.OpenDataDir('outils'))}>{t('gui.results.open_folder')}</button></div>
  <section class="card">
    <table>
      <thead><tr><th>{t('syn.tool')}</th><th>{t('gui.tools.domain')}</th><th>{t('gui.tools.versions')}</th><th>{t('gui.tools.profiles')}</th><th>{t('gui.tools.state')}</th><th></th></tr></thead>
      <tbody>
        {#each view.rows as r}
          <tr>
            <td><strong>{r.name}</strong>{#if r.own === false}<div class="mut small">{t('gui.tools.other_suite', { suite: r.suite ?? '' })}</div>{/if}</td>
            <td>{t('domain.' + r.domain)}</td>
            <td class="small">{#each r.statuses ?? [] as s}<div>{s.arch} · {s.entry?.version ?? '?'} · {t('catalog.state.' + s.state)}</div>{/each}{#if !r.present}<span class="mut">{t('gui.tools.absent')}</span>{/if}</td>
            <td class="small">{#each r.manifest?.profiles ?? [] as p}<div>{p.id} — {tx(p.label)}{#if !p.remote} ({t('confirm.cell.not_remote')}){/if}</div>{/each}</td>
            <td class="small">{#if r.usable}<span class="ok">{t('catalog.state.ok')}</span>{/if}{#each r.reasons ?? [] as x}<div class="bad">{x}</div>{/each}</td>
            <td class="right">{#if r.usable}<button class="link" onclick={() => openTool(r.tool)}>{t('gui.tools.open', { tool: r.name })}</button>{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </section>
{/if}

{#if launchers.length}
  <h2>{t('gui.launchers.title')}</h2>
  <section class="card">
    <table>
      <tbody>
        {#each launchers as l}
          <tr>
            <td><strong>{tx(l.label)}</strong><div class="mut small">{tx(l.desc)}</div></td>
            <td class="right">{#if l.available}<button class="link" onclick={() => launch(l.id)}>{t('gui.launchers.open')}</button>{:else}<span class="mut small">{t('gui.launchers.absent')}</span>{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </section>
{/if}
