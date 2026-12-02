// Accès au backend Go (méthodes liées par Wails sur window.go.gui.App).
// Hors Wails (npm run dev), un backend de démonstration minimal est chargé.
import type { LauncherView, Config, DossierView, Entry, Group, Init, Prepared, Preflight, Profile, Request, RunStatus, Target, ToolsView } from './types'

export type Backend = {
  Init(): Promise<Init>
  Strings(lang: string): Promise<Record<string, string>>
  GetConfig(): Promise<Config>
  SaveConfig(c: Config): Promise<void>
  ChooseLogo(): Promise<string>
  Tools(verify: boolean): Promise<ToolsView>
  OpenTool(tool: string): Promise<void>
  Launchers(): Promise<LauncherView[] | null>
  Launch(id: string): Promise<void>
  Profiles(): Promise<Profile[]>
  ParseTargets(text: string): Promise<Target[]>
  LocalTarget(): Promise<Target>
  Groups(): Promise<Group[] | null>
  SaveGroup(g: Group): Promise<void>
  DeleteGroup(g: Group): Promise<void>
  Import(kind: string, ou: string): Promise<{ targets: Target[]; site?: string; file?: string } | null>
  Prepare(r: Request): Promise<Prepared>
  Start(r: Request, explicit: boolean): Promise<string>
  Cancel(machine: string): Promise<void>
  Status(): Promise<RunStatus>
  Preflight(targets: Target[], ntlm: boolean, user: string, pass: string): Promise<Preflight[]>
  Dossiers(): Promise<Entry[] | null>
  OpenDossier(id: string): Promise<DossierView>
  OpenInDossier(id: string, rel: string): Promise<void>
  Export(id: string, recipients: string[], passphrase: string): Promise<string>
  VerifyDossier(id: string): Promise<string[] | null>
  OpenDataDir(sub: string): Promise<void>
}

const w = window as any
export const isWails = typeof w.go?.gui?.App !== 'undefined'

let backend: Backend | null = null

export async function api(): Promise<Backend> {
  if (backend) return backend
  if (isWails) backend = w.go.gui.App as Backend
  else backend = (await import('./mock')).mock
  return backend!
}

const listeners: Record<string, ((d: any) => void)[]> = {}

export function onEvent(name: string, cb: (data: any) => void): () => void {
  if (w.runtime?.EventsOn) return w.runtime.EventsOn(name, cb)
  ;(listeners[name] ||= []).push(cb)
  return () => (listeners[name] = listeners[name].filter((x) => x !== cb))
}

export function mockEmit(name: string, data: unknown) {
  for (const cb of listeners[name] || []) cb(data)
}

export function emit(name: string, data?: unknown) {
  if (w.runtime?.EventsEmit) w.runtime.EventsEmit(name, data)
}

export async function copyText(text: string): Promise<boolean> {
  try {
    if (w.runtime?.ClipboardSetText) return await w.runtime.ClipboardSetText(text)
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}
