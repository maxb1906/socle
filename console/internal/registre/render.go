package registre

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/suite"
)

var texts = map[string]suite.Text{
	"title":      suite.T3("Registre des interventions — tendances", "Register van interventies — trends", "Intervention register — trends"),
	"client":     suite.T3("Client", "Klant", "Client"),
	"site":       suite.T3("Site", "Site", "Site"),
	"profile":    suite.T3("Profil", "Profiel", "Profile"),
	"date":       suite.T3("Date", "Datum", "Date"),
	"verdict":    suite.T3("Verdict", "Verdict", "Verdict"),
	"counts":     suite.T3("Critiques / élevés / moyens", "Kritiek / hoog / middel", "Critical / high / medium"),
	"cyfun":      suite.T3("CyFun (couverture · conformité)", "CyFun (dekking · conformiteit)", "CyFun (coverage · compliance)"),
	"new":        suite.T3("Nouveaux constats", "Nieuwe bevindingen", "New findings"),
	"resolved":   suite.T3("Constats résolus", "Opgeloste bevindingen", "Resolved findings"),
	"persistent": suite.T3("Constats persistants", "Aanhoudende bevindingen", "Persistent findings"),
	"since":      suite.T3("Depuis le bilan du", "Sinds de controle van", "Since the review of"),
	"single":     suite.T3("Un seul bilan : pas encore de tendance.", "Eén enkele controle: nog geen trend.", "Single review: no trend yet."),
	"other":      suite.T3("Profils différents : comparaison indicative.", "Verschillende profielen: indicatieve vergelijking.", "Different profiles: indicative comparison."),
	"planned":    suite.T3("planifié", "gepland", "scheduled"),
	"none":       suite.T3("aucun", "geen", "none"),
	"generated":  suite.T3("Page générée localement, sans connexion, le", "Pagina lokaal en zonder verbinding gegenereerd op", "Page generated locally, offline, on"),
	"versions":   suite.T3("Les identifiants de constat peuvent changer d'une version d'outil à l'autre : vérifier un « résolu » suivi d'un « nouveau » proche.", "Bevindings-ID's kunnen per toolversie wijzigen: controleer een 'opgelost' gevolgd door een gelijkaardige 'nieuwe'.", "Finding identifiers may change between tool versions: check a 'resolved' followed by a similar 'new' one."),
}

// T renvoie un texte du registre.
func T(key, lang string) string { return texts[key].In(lang) }

var statusText = map[suite.Status]suite.Text{
	suite.StatusOK: suite.T3("aucun problème", "geen problemen", "no issues"), suite.StatusWarn: suite.T3("points à surveiller", "aandachtspunten", "points to watch"),
	suite.StatusFail: suite.T3("problèmes critiques", "kritieke problemen", "critical issues"), suite.StatusPartial: suite.T3("résultat partiel", "gedeeltelijk resultaat", "partial result"),
	suite.StatusError: suite.T3("erreur", "fout", "error"), suite.StatusDenied: suite.T3("droits insuffisants", "onvoldoende rechten", "insufficient rights"),
	suite.StatusRefused: suite.T3("refusé", "geweigerd", "refused"),
}

// StatusText renvoie le verdict traduit.
func StatusText(s suite.Status, lang string) string {
	if t, ok := statusText[s]; ok {
		return t.In(lang)
	}
	return string(s)
}

const page = `<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{t "title"}}</title>
<style>
body{font-family:Segoe UI,system-ui,sans-serif;margin:0;background:#f6f7f9;color:#1d2330}main{max-width:1100px;margin:auto;padding:24px}
h1{font-size:22px}h2{font-size:18px;margin:0 0 8px}h3{font-size:14px;margin:12px 0 4px}
.card{background:#fff;border:1px solid #dde1e7;border-radius:8px;padding:16px;margin:16px 0}
table{border-collapse:collapse;width:100%;font-size:13px}th,td{text-align:left;padding:4px 8px;border-bottom:1px solid #eef0f3}
.s-ok{color:#1a7f37}.s-warn{color:#9a6700}.s-fail,.s-error{color:#cf222e}.mut{color:#667085;font-size:12px}
.trend{display:flex;gap:6px;align-items:flex-end;height:60px;margin:8px 0}.trend span{display:inline-block;width:18px;background:#1f5f8b;border-radius:3px 3px 0 0}
ul{margin:4px 0 8px 18px;padding:0;font-size:13px}
@media print{body{background:#fff}.card{break-inside:avoid}}
</style></head><body><main>
<h1>{{t "title"}}</h1>
{{range .Series}}<section class="card">
<h2>{{.Client}}{{with .Site}} — {{.}}{{end}} · <span class="mut">{{t "profile"}} {{.Profile}}</span></h2>
<div class="trend" title="{{t "counts"}}">{{range .Entries}}<span style="height:{{bar .}}px" title="{{date .Started}} : {{.Counts.Critical}}/{{.Counts.High}}/{{.Counts.Medium}}"></span>{{end}}</div>
<table><thead><tr><th>{{t "date"}}</th><th>{{t "verdict"}}</th><th>{{t "counts"}}</th><th>{{t "cyfun"}}</th><th></th></tr></thead><tbody>
{{range .Entries}}<tr><td>{{date .Started}}{{with .Planned}} <span class="mut">({{t "planned"}})</span>{{end}}</td><td class="s-{{.Verdict}}">{{st .Verdict}}</td>
<td>{{.Counts.Critical}} / {{.Counts.High}} / {{.Counts.Medium}}</td><td>{{with .CyFun}}{{.CoveragePct}} % · {{.CompliancePct}} %{{else}}–{{end}}</td><td class="mut">{{.ID}}</td></tr>
{{end}}</tbody></table>
{{with .Last}}<h3>{{t "since"}} {{date .From.Started}}{{if not .SameProfile}} — {{t "other"}}{{end}}</h3>
{{template "items" (pair "resolved" .Resolved)}}{{template "items" (pair "new" .New)}}{{template "items" (pair "persistent" .Persistent)}}
{{else}}<p class="mut">{{t "single"}}</p>{{end}}
</section>{{end}}
<p class="mut">{{t "versions"}}</p>
<p class="mut">{{t "generated"}} {{date .Now}}.</p>
</main></body></html>
{{define "items"}}<p><strong>{{t .K}}</strong> ({{len .V}})</p>{{if .V}}<ul>{{range $i, $x := .V}}{{if lt $i 30}}<li>{{sev $x.Severity}} — {{$x.Machine}} · {{$x.Tool}} — {{txt $x.Title}} <span class="mut">{{$x.ID}}</span></li>{{end}}{{end}}</ul>{{end}}{{end}}`

var sevText = map[suite.Severity]suite.Text{
	suite.SevCritical: suite.T3("critique", "kritiek", "critical"), suite.SevHigh: suite.T3("élevé", "hoog", "high"),
	suite.SevMedium: suite.T3("moyen", "middel", "medium"), suite.SevLow: suite.T3("faible", "laag", "low"), suite.SevInfo: suite.T3("info", "info", "info"),
}

// HTML rend les séries en page autonome (aucune ressource externe).
func HTML(series []Series, lang string, now time.Time) ([]byte, error) {
	maxC := 1
	for _, s := range series {
		for _, e := range s.Entries {
			if v := weight(e); v > maxC {
				maxC = v
			}
		}
	}
	tpl, err := template.New("r").Funcs(template.FuncMap{
		"t":    func(k string) string { return T(k, lang) },
		"st":   func(s suite.Status) string { return StatusText(s, lang) },
		"sev":  func(s suite.Severity) string { return sevText[s].In(lang) },
		"txt":  func(t suite.Text) string { return t.In(lang) },
		"date": func(t time.Time) string { return t.Local().Format("2006-01-02") },
		"bar":  func(e Entry) int { return 4 + weight(e)*56/maxC },
		"pair": func(k string, v []Item) map[string]any { return map[string]any{"K": k, "V": v} },
	}).Parse(page)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = tpl.Execute(&b, map[string]any{"Lang": lang, "Series": series, "Now": now})
	return b.Bytes(), err
}

// weight pondère les constats pour l'histogramme (critique 3, élevé 2, moyen 1).
func weight(e Entry) int { return e.Counts.Critical*3 + e.Counts.High*2 + e.Counts.Medium }

// Markdown rend les séries en Markdown.
func Markdown(series []Series, lang string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", T("title", lang))
	for _, s := range series {
		fmt.Fprintf(&b, "\n## %s", s.Client)
		if s.Site != "" {
			fmt.Fprintf(&b, " — %s", s.Site)
		}
		fmt.Fprintf(&b, " · %s %s\n\n| %s | %s | %s | %s |\n|---|---|---|---|\n", T("profile", lang), s.Profile, T("date", lang), T("verdict", lang), T("counts", lang), T("cyfun", lang))
		for _, e := range s.Entries {
			cy := "–"
			if e.CyFun != nil {
				cy = fmt.Sprintf("%d %% · %d %%", e.CyFun.CoveragePct(), e.CyFun.CompliancePct())
			}
			fmt.Fprintf(&b, "| %s | %s | %d / %d / %d | %s |\n", e.Started.Local().Format("2006-01-02"), StatusText(e.Verdict, lang), e.Counts.Critical, e.Counts.High, e.Counts.Medium, cy)
		}
		if t := s.Last(); t != nil {
			fmt.Fprintf(&b, "\n%s %s : %s %d · %s %d · %s %d\n", T("since", lang), t.From.Started.Local().Format("2006-01-02"),
				T("resolved", lang), len(t.Resolved), T("new", lang), len(t.New), T("persistent", lang), len(t.Persistent))
		}
	}
	return b.String()
}

// Remise écrit l'archive de remise au client d'un dossier : synthèse
// (HTML, PDF s'il existe, Markdown), ticket, page de tendances depuis le
// dossier précédent du même client/site/profil (s'il existe) et empreintes
// SHA-256 des fichiers remis. Renvoie le chemin de l'archive.
func Remise(e Entry, series *Series, outDir, lang string, now time.Time) (string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	name := strings.NewReplacer("/", "_", "\\", "_", ":", "_", " ", "_").Replace(e.ID)
	dst := filepath.Join(outDir, "remise_"+name+".zip")
	f, err := os.Create(dst) //nolint:gosec // G304 : dossier de remises de la console
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	var sums []string
	add := func(name string, b []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		if _, err := w.Write(b); err != nil {
			return err
		}
		h := sha256.Sum256(b)
		sums = append(sums, hex.EncodeToString(h[:])+"  "+name)
		return nil
	}
	fail := func(err error) (string, error) {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(dst)
		return "", err
	}
	for _, n := range []string{dossier.FileHTML, dossier.FilePDF, dossier.FileMD, dossier.FileTicket, dossier.FileCyFun} {
		b, err := os.ReadFile(filepath.Join(e.Dir, filepath.FromSlash(n)))
		if err != nil {
			continue // fichier facultatif (PDF, CyFun)
		}
		if err := add(filepath.ToSlash(n), b); err != nil {
			return fail(err)
		}
	}
	if series != nil {
		// Série tronquée au dossier remis (pas de bilan postérieur).
		s := *series
		var es []Entry
		for _, x := range s.Entries {
			if !x.Started.After(e.Started) {
				es = append(es, x)
			}
		}
		s.Entries = es
		var ts []Trend
		for _, t := range s.Trends {
			if !t.To.Started.After(e.Started) {
				ts = append(ts, t)
			}
		}
		s.Trends = ts
		if len(ts) > 0 {
			h, err := HTML([]Series{s}, lang, now)
			if err != nil {
				return fail(err)
			}
			if err := add("tendances.html", h); err != nil {
				return fail(err)
			}
			j, _ := json.MarshalIndent(ts[len(ts)-1], "", "  ")
			if err := add("tendances.json", j); err != nil {
				return fail(err)
			}
		}
	}
	sort.Strings(sums)
	if err := add("SHA256SUMS", []byte(strings.Join(sums, "\n")+"\n")); err != nil {
		return fail(err)
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return "", err
	}
	return dst, f.Close()
}
