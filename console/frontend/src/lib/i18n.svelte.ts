// Traductions : le catalogue vient de Go (assets/i18n), une seule source pour
// la ligne de commande, la synthèse et la fenêtre. Variables {nom}.
import type { Text } from './types'

export const i18n = $state({ lang: 'fr', cat: {} as Record<string, string> })

export function t(key: string, vars: Record<string, string | number> = {}): string {
  let s = i18n.cat[key] ?? key
  for (const [k, v] of Object.entries(vars)) s = s.split('{' + k + '}').join(String(v))
  return s
}

export function tx(x: Text | undefined | null): string {
  if (!x) return ''
  return (i18n.lang === 'nl' ? x.nl || x.en || x.fr : i18n.lang === 'en' ? x.en || x.fr : x.fr || x.en) || ''
}

export function fmtDate(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  return d.toLocaleString(i18n.lang === 'en' ? 'en-GB' : i18n.lang === 'nl' ? 'nl-BE' : 'fr-BE', { dateStyle: 'short', timeStyle: 'short' })
}
