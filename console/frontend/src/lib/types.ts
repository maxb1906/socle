// Types échangés avec le backend Go (internal/gui).
export type Text = { fr: string; nl?: string; en: string }
export type Status = 'ok' | 'warn' | 'fail' | 'partial' | 'error' | ''

export type Init = {
  version: string
  lang: string
  langs: string[]
  data_dir: string
  tools_dir: string
  data_fallback: boolean
  remote_supported: boolean
  host: string
  running: boolean
  app?: string
  app_name?: string
  kind?: Text
  subtitle?: Text
  accent?: string
  remote_default?: boolean
}

export type LauncherView = { id: string; tool?: string; section: string; label: Text; desc: Text; available: boolean; reason?: string }

export type Target = { name: string; host?: string; local?: boolean; source?: string; note?: string }
export type Group = { name: string; client: string; site: string; targets: Target[]; updated?: string }
export type Reference = { client: string; site: string; ticket: string; technician: string }

export type Step = { tool: string; profile: string; params?: Record<string, unknown>; scope?: string }
export type Issue = { step: number; tool: string; key: string; detail?: string; blocking: boolean }
export type Profile = {
  id: string
  order: number
  label: Text
  description: Text
  duration: { min: number; max: number }
  targets: { exact: number; max: number }
  local_only: boolean
  confirm: boolean
  forensic: boolean
  post?: string
  steps: Step[]
  file: string
  builtin: boolean
  issues: Issue[] | null
}

export type ToolStatus = { tool: string; arch: string; path: string; state: string; reason?: string; detail?: string; entry?: { version: string; sha256: string; contract: string } }
export type ToolRow = {
  tool: string
  name: string
  domain: string
  statuses: ToolStatus[] | null
  manifest?: { version: string; contract: string; profiles: { id: string; label: Text; admin: string; remote: boolean }[] }
  present: boolean
  usable: boolean
  reasons?: string[] | null
  own?: boolean
  suite?: string
}
export type ToolsView = { dir: string; suite: string; manifest_error?: string; rows: ToolRow[] }

export type Line = { machine: string; host?: string; local: boolean; cells: string[] }
export type Confirmation = {
  profile: string
  label: Text
  steps: string[]
  matrix: Line[]
  rights: { tool: string; admin: string }[] | null
  footprint: { tool: string; text: Text }[] | null
  duration: { per_machine_min: number; per_machine_max: number; total_max: number }
  remote: number
  needs_reference: boolean
  needs_explicit: boolean
}
export type Prepared = { confirmation: Confirmation; blocked: boolean; texts: string[] | null }

export type Request = {
  profile: string
  targets: Target[]
  reference: Reference
  report_lang: string
  overrides: string[]
  parallel: number
  no_pdf: boolean
  ntlm: boolean
  keep_remote: boolean
  user: string
  password: string
}

export type JobView = { machine: string; key: string; tool: string; profile: string; state: string; status: Status; progress: number; findings: number; err?: string; detail?: string }
export type ToolEvent = { type: string; pct?: number; label?: Text; level?: string; msg?: string; finding?: Finding }
export type RunEvent = { kind: string; machine?: string; step?: string; tool?: string; status?: Status; event?: ToolEvent; job?: JobView; ts: string }
export type RunStatus = { running: boolean; err?: string; dir?: string; id?: string; exit_code: number; verdict?: Status }

export type Finding = { id: string; severity: string; title: Text; hint?: Text; ref?: string }
export type Counts = { critical: number; high: number; medium: number; low: number; info: number }
export type Summary = { machine: string; tool: string; step: string; status: Status; score?: number; text: Text; counts: Counts; reports?: { name: string; path: string }[] | null; err?: string; detail?: string; version?: string }
export type Synthesis = {
  run_id: string
  profile: string
  label: Text
  Reference: Reference
  started: string
  ended: string
  interrupted: boolean
  verdict: Status
  counts: Counts
  machines: number
  domains: string[] | null
  rows: { machine: string; host?: string; os?: string; status: Status; cells: { status: Status; tools?: string[] }[]; err?: string; detail?: string }[] | null
  domain_wide: Summary[] | null
  top: { machine: string; tool: string; finding: Finding; link?: string }[] | null
  summaries: Summary[] | null
  gaps: { machine: string; tool?: string; reason: string; impact: Text; key?: string; detail?: string }[] | null
  post?: Summary
}
export type DossierView = { id: string; dir: string; synthesis: Synthesis; has_pdf: boolean; ticket: string }
export type Entry = { id: string; dir: string; Intervention: { run_id: string; profile: string; reference: Reference; started: string; verdict: Status; targets: { machine: string }[] | null } }
export type Preflight = { machine: string; host: string; ok: boolean; texts: string[] | null }
export type Config = Record<string, any>
