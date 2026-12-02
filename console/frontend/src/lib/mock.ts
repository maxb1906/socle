// Backend de démonstration (npm run dev, hors Wails) : l'interface s'affiche
// sans données réelles ; aucune exécution.
import type { Backend } from './api'

const notAvailable = async (): Promise<never> => {
  throw new Error('Démonstration : backend indisponible hors de la fenêtre de la console.')
}

export const mock: Backend = {
  Init: async () => ({ version: 'dev', lang: 'fr', langs: ['en', 'fr', 'nl'], app: 'geometre', app_name: 'Géomètre', data_dir: 'geometre-data', tools_dir: 'outils', data_fallback: false, remote_supported: false, host: 'DEMO', running: false }),
  Strings: async () => ({}),
  GetConfig: async () => ({ parallel: 8, issuer: {} }),
  SaveConfig: notAvailable,
  ChooseLogo: notAvailable,
  Tools: async () => ({ dir: 'outils', suite: '', rows: [] }),
  OpenTool: notAvailable,
  Launchers: async () => [],
  Launch: notAvailable,
  Profiles: async () => [],
  ParseTargets: async (t: string) => t.split(/[\n,]/).map((s) => s.trim()).filter(Boolean).map((s) => ({ name: s.toUpperCase(), host: s })),
  LocalTarget: async () => ({ name: 'DEMO', local: true }),
  Groups: async () => [],
  SaveGroup: notAvailable,
  DeleteGroup: notAvailable,
  Import: notAvailable,
  Prepare: notAvailable,
  Start: notAvailable,
  Cancel: async () => {},
  Status: async () => ({ running: false, exit_code: 0 }),
  Preflight: notAvailable,
  Dossiers: async () => [],
  OpenDossier: notAvailable,
  OpenInDossier: notAvailable,
  Export: notAvailable,
  VerifyDossier: notAvailable,
  OpenDataDir: notAvailable,
}
