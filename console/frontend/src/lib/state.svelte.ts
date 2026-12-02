// État partagé de la fenêtre.
import type { Init, JobView, Reference, RunEvent, RunStatus, Target } from './types'

export type View = 'home' | 'targets' | 'launch' | 'results' | 'dossiers' | 'tools' | 'settings'

export const app = $state({
  view: 'home' as View,
  init: null as Init | null,
  // Bilan en préparation.
  profile: '',
  targets: [] as Target[],
  ref: { client: '', site: '', ticket: '', technician: '' } as Reference,
  options: { report_lang: '', ntlm: false, keep_remote: false, no_pdf: false, parallel: 0, overrides: '', user: '', password: '' },
  // Bilan en cours.
  jobs: {} as Record<string, JobView>, // machine/step → étape
  machines: {} as Record<string, string>, // machine → statut
  log: [] as string[],
  status: null as RunStatus | null,
  // Dossier affiché dans Résultats.
  dossier: '',
  toast: '',
  error: '',
})

export function go(v: View) {
  app.error = ''
  app.view = v
}

export function toast(msg: string) {
  app.toast = msg
  setTimeout(() => {
    if (app.toast === msg) app.toast = ''
  }, 4000)
}

// newRun prépare un nouveau bilan : le suivi du bilan précédent (terminé)
// est effacé pour que l'écran Lancement montre la nouvelle confirmation.
export function newRun() {
  if (app.status?.running) return
  resetRun()
}

export function resetRun() {
  app.jobs = {}
  app.machines = {}
  app.log = []
  app.status = null
}

export function applyEvent(e: RunEvent, lang: string) {
  if (e.job) app.jobs[(e.job.machine || '·') + '/' + e.job.key] = e.job
  if (e.kind === 'machine_end' && e.machine) app.machines[e.machine] = e.status || ''
  if (e.kind === 'machine_start' && e.machine) app.machines[e.machine] = 'running'
  const k = (e.machine || '·') + '/' + (e.step || '')
  if (e.kind === 'tool' && e.event) {
    const x = e.event
    const j = app.jobs[k]
    if (j) {
      if (x.type === 'progress' && x.pct !== undefined) j.progress = x.pct
      if (x.type === 'finding') j.findings++
    }
    let line = ''
    if (x.type === 'phase' && x.label) line = (lang === 'nl' ? x.label.nl || x.label.en : lang === 'en' ? x.label.en : x.label.fr) ?? ''
    if (x.type === 'finding' && x.finding) line = '[' + x.finding.severity + '] ' + (lang === 'nl' ? x.finding.title.nl || x.finding.title.en : lang === 'en' ? x.finding.title.en : x.finding.title.fr)
    if (x.type === 'log' && (x.level === 'warn' || x.level === 'error')) line = x.msg || ''
    if (line) pushLog(`${e.machine || '·'} · ${e.tool}: ${line}`)
  }
}

export function pushLog(line: string) {
  app.log.push(new Date().toLocaleTimeString() + '  ' + line)
  if (app.log.length > 400) app.log.splice(0, app.log.length - 400)
}
