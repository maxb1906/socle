package dossier

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/referentiel"
	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/assets"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/i18n"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
)

// Fichiers du dossier.
const (
	FileHTML         = "synthese.html"
	FileMD           = "synthese.md"
	FilePDF          = "synthese.pdf"
	FileTicket       = "ticket.txt"
	FileJSON         = "synthese.json"
	FileIntervention = "intervention.json"
	FileHashes       = "annexes/empreintes.txt"
	FilePreflight    = "annexes/preflight.json"
	FileJournal      = "annexes/journal.jsonl"
	FileCyFun        = "annexes/cyfun.json"
)

// MaxLogo borne la taille du logo intégré à la synthèse.
const MaxLogo = 512 << 10

type view struct {
	S          *Synthesis
	Lang       string
	Palette    template.CSS
	Logo       template.URL
	Technician string
}

func funcs(tr *i18n.Translator, lang string) template.FuncMap {
	return template.FuncMap{
		"t": func(key string, pairs ...string) string { return tr.T(key, pairs...) },
		"tk": func(key, detail string) string {
			k, n, _ := strings.Cut(key, ":")
			return tr.T(k, "detail", detail, "n", n)
		},
		"txt":      func(t suite.Text) string { return t.In(lang) },
		"date":     func(t time.Time) string { return t.Local().Format("2006-01-02") },
		"datetime": func(t time.Time) string { return t.Local().Format("2006-01-02 15:04") },
		"elapsed":  func(a, b time.Time) string { return b.Sub(a).Round(time.Second).String() },
		"css":      func(s string) template.CSS { return template.CSS(s) }, //nolint:gosec // G203 : HTML produit par la console à partir de textes échappés
		"tool": func(id string) string {
			if in := catalog.Lookup(id); in != nil {
				return in.Name
			}
			return id
		},
		"args":  func(r any, x any) map[string]any { return map[string]any{"R": r, "X": x} },
		"lvl":   func(l referentiel.Level) string { return referentiel.LevelName(l, lang) },
		"cst":   func(s referentiel.Status) string { return referentiel.StatusName(s, lang) },
		"cyh":   func(k string) string { return referentiel.Head(k, lang) },
		"cysum": func(c *referentiel.Coverage) string { return c.SummaryLine(lang) },
		"cydis": func(c *referentiel.Coverage) []string { return c.Disclaimer(lang) },
		"cyev":  func(e []referentiel.Evidence) string { return referentiel.EvidenceText(e, lang) },
		"join":  func(a []string) string { return strings.Join(a, ", ") },
	}
}

// Logo renvoie le logo de l'émetteur en URI data (vide si absent ou trop gros).
func Logo(dataDir, rel string) string {
	if rel == "" || dataDir == "" {
		return ""
	}
	p := filepath.Join(dataDir, filepath.FromSlash(rel))
	fi, err := os.Stat(p)
	if err != nil || fi.Size() > MaxLogo {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	mt := mime.TypeByExtension(strings.ToLower(filepath.Ext(p)))
	switch mt {
	case "image/png", "image/jpeg", "image/svg+xml", "image/gif", "image/webp":
	default:
		return ""
	}
	return "data:" + mt + ";base64," + base64.StdEncoding.EncodeToString(b)
}

// HTML rend la synthèse.
func HTML(s *Synthesis, lang string) ([]byte, error) {
	tr := i18n.T(lang)
	raw, err := fs.ReadFile(assets.FS, "templates/synthese.html.tmpl")
	if err != nil {
		return nil, err
	}
	pal, _ := fs.ReadFile(assets.FS, "templates/palette.css")
	tpl, err := template.New("s").Funcs(funcs(tr, lang)).Parse(string(raw))
	if err != nil {
		return nil, err
	}
	tech := s.Reference.Technician
	if tech == "" {
		tech = s.Common.Technician
	}
	v := view{S: s, Lang: lang, Palette: template.CSS(pal), Logo: template.URL(s.LogoURI), Technician: tech} //nolint:gosec // G203 : idem
	var b bytes.Buffer
	if err := tpl.Execute(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func name(tr *i18n.Translator, machine string) string {
	if machine == "" {
		return tr.T("run.console")
	}
	return machine
}

func toolName(id string) string {
	if in := catalog.Lookup(id); in != nil {
		return in.Name
	}
	return id
}

// Markdown rend la synthèse en Markdown.
func Markdown(s *Synthesis, lang string) []byte {
	tr := i18n.T(lang)
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("# %s — %s\n\n", tr.T("syn.title"), s.Label.In(lang))
	r := s.Reference
	for _, kv := range [][2]string{{"syn.client", r.Client}, {"syn.site", r.Site}, {"syn.ticket", r.Ticket}, {"syn.technician", firstNonEmpty(r.Technician, s.Common.Technician)}} {
		if kv[1] != "" {
			w("- **%s** : %s\n", tr.T(kv[0]), kv[1])
		}
	}
	w("- **%s** : %s → %s\n- **%s** : %d\n\n", tr.T("syn.period"), s.Started.Local().Format("2006-01-02 15:04"), s.Ended.Local().Format("2006-01-02 15:04"), tr.T("syn.machines"), s.Machines)
	w("**%s : %s**", tr.T("syn.verdict"), tr.T("verdict."+string(s.Verdict)))
	if s.Interrupted {
		w(" — %s", tr.T("syn.interrupted"))
	}
	c := s.Counts
	w("\n\n%d %s · %d %s · %d %s · %d %s · %d %s\n\n", c.Critical, tr.T("sev.critical"), c.High, tr.T("sev.high"), c.Medium, tr.T("sev.medium"), c.Low, tr.T("sev.low"), c.Info, tr.T("sev.info"))
	w("## %s\n\n| %s |", tr.T("syn.matrix"), tr.T("syn.machine"))
	for _, d := range s.Domains {
		w(" %s |", tr.T("domain."+d))
	}
	w("\n|---|%s\n", strings.Repeat("---|", len(s.Domains)))
	for _, row := range s.Rows {
		w("| %s |", row.Machine)
		for _, cell := range row.Cells {
			if cell.Status == "" {
				w(" – |")
			} else {
				w(" %s %s |", icon(cell.Status), tr.T("status."+string(cell.Status)))
			}
		}
		w("\n")
	}
	w("\n## %s\n\n", tr.T("syn.top", "n", fmt.Sprint(len(s.Top))))
	if len(s.Top) == 0 {
		w("%s\n", tr.T("syn.no_finding"))
	}
	for i, p := range s.Top {
		title := p.Finding.Title.In(lang)
		if p.Link != "" {
			title = "[" + mdEscape(title) + "](" + p.Link + ")"
		}
		if p.Doc != "" {
			title += " ([" + p.Finding.ID + "](" + p.Doc + "))"
		}
		w("%d. **%s** — %s · %s — %s\n", i+1, tr.T("sev."+string(p.Finding.Severity)), name(tr, p.Machine), toolName(p.Tool), title)
	}
	w("\n## %s\n\n", tr.T("syn.summaries"))
	all := append(append([]Summary{}, s.Domain...), s.Summaries...)
	if s.Post != nil {
		all = append(all, *s.Post)
	}
	for _, sm := range all {
		w("### %s %s · %s — %s\n\n", icon(sm.Status), name(tr, sm.Machine), toolName(sm.Tool), tr.T("status."+string(sm.Status)))
		if t := sm.Text.In(lang); t != "" {
			w("%s\n\n", t)
		}
		if sm.Err != "" {
			k, n, _ := strings.Cut(sm.Err, ":")
			w("> %s\n\n", tr.T(k, "detail", sm.Detail, "n", n))
		}
		for _, rp := range sm.Reports {
			w("- [%s](%s)\n", rp.Name, rp.Path)
		}
		if len(sm.Reports) > 0 {
			w("\n")
		}
	}
	if s.CyFun != nil {
		w("## %s\n\n%s\n%s\n\n", tr.T("syn.cyfun"), s.CyFun.SummaryLine(lang), s.CyFun.Markdown(lang))
	}
	w("## %s\n\n", tr.T("syn.gaps"))
	if len(s.Gaps) == 0 {
		w("%s\n", tr.T("syn.no_gap"))
	}
	for _, g := range s.Gaps {
		w("- **%s%s** — %s\n", name(tr, g.Machine), map[bool]string{true: " · " + toolName(g.Tool), false: ""}[g.Tool != ""], gapText(tr, lang, g))
	}
	w("\n## %s\n\n%s- annexes/journal.jsonl\n- annexes/empreintes.txt\n- annexes/preflight.json\n- intervention.json\n", tr.T("syn.annexes"), map[bool]string{true: "- " + FileCyFun + "\n"}[s.CyFun != nil])
	if l := s.Common.Issuer.Legal; l != "" {
		w("\n---\n\n%s\n", l)
	}
	return []byte(b.String())
}

func gapText(tr *i18n.Translator, lang string, g Gap) string {
	if g.Key != "" {
		k, n, _ := strings.Cut(g.Key, ":")
		return tr.T(k, "detail", g.Detail, "n", n)
	}
	return g.Impact.In(lang) + " (" + g.Reason + ")"
}

func mdEscape(s string) string { return strings.NewReplacer("[", "\\[", "]", "\\]").Replace(s) }

func icon(s suite.Status) string {
	switch s {
	case suite.StatusOK:
		return "🟢"
	case suite.StatusWarn:
		return "🟠"
	case suite.StatusFail, suite.StatusError:
		return "🔴"
	}
	return "⚪"
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// Ticket rend le résumé à coller dans un ticket : 10 lignes au plus.
func Ticket(s *Synthesis, lang string) string {
	tr := i18n.T(lang)
	var lines []string
	head := tr.T("ticket.head", "profile", s.Label.In(lang), "date", s.Ended.Local().Format("2006-01-02 15:04"), "n", fmt.Sprint(s.Machines))
	if s.Reference.Ticket != "" {
		head += " — " + s.Reference.Ticket
	}
	lines = append(lines, head)
	c := s.Counts
	lines = append(lines, tr.T("ticket.verdict", "verdict", tr.T("verdict."+string(s.Verdict)),
		"critical", fmt.Sprint(c.Critical), "high", fmt.Sprint(c.High), "medium", fmt.Sprint(c.Medium)))
	for _, row := range s.Rows {
		if len(lines) >= 5 {
			lines = append(lines, tr.T("ticket.more_machines", "n", fmt.Sprint(len(s.Rows)-3)))
			break
		}
		lines = append(lines, "- "+row.Machine+" : "+tr.T("status."+string(row.Status)))
	}
	for _, p := range s.Top {
		if len(lines) >= 9 {
			break
		}
		lines = append(lines, "! "+tr.T("sev."+string(p.Finding.Severity))+" — "+name(tr, p.Machine)+" — "+oneLine(p.Finding.Title.In(lang)))
	}
	if s.CyFun != nil && len(lines) < 10 {
		lines = append(lines, s.CyFun.SummaryLine(lang))
	}
	if len(s.Gaps) > 0 && len(lines) < 10 {
		lines = append(lines, tr.T("ticket.gaps", "n", fmt.Sprint(len(s.Gaps))))
	}
	if len(lines) > 10 {
		lines = lines[:10]
	}
	return strings.Join(lines, "\n") + "\n"
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if r := []rune(s); len(r) > 140 {
		s = string(r[:139]) + "…"
	}
	return s
}

// Intervention est intervention.json.
type Intervention struct {
	RunID       string                 `json:"run_id"`
	Profile     string                 `json:"profile"`
	Reference   orchestrator.Reference `json:"reference"`
	Technician  string                 `json:"technician"`
	Started     time.Time              `json:"started"`
	Ended       time.Time              `json:"ended"`
	Interrupted bool                   `json:"interrupted"`
	Verdict     suite.Status           `json:"verdict"`
	Console     ConsoleInfo            `json:"console"`
	Targets     []TargetInfo           `json:"targets"`
	Tools       []ToolVersion          `json:"tools"`
	// Planned : bilan lancé par une tâche planifiée (nom de la planification).
	Planned string `json:"planned,omitempty"`
}

// ConsoleInfo décrit la console qui a mené le bilan.
type ConsoleInfo struct {
	Version string `json:"version"`
	Host    string `json:"host"`
	OS      string `json:"os"`
	User    string `json:"user,omitempty"`
}

// TargetInfo décrit une machine du bilan.
type TargetInfo struct {
	Machine string       `json:"machine"`
	Host    string       `json:"host,omitempty"`
	Local   bool         `json:"local"`
	Source  string       `json:"source,omitempty"`
	Arch    string       `json:"arch,omitempty"`
	Status  suite.Status `json:"status"`
}

// ToolVersion est la version d'un outil utilisée (et son empreinte).
type ToolVersion struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
	SHA256  string `json:"sha256"`
}

// Write écrit la synthèse (HTML, Markdown, JSON), le ticket, intervention.json
// et annexes/preflight.json dans le dossier ; renvoie les chemins écrits.
func Write(in Input, lang string) (*Synthesis, []string, error) {
	s := Build(in)
	s.LogoURI = Logo(in.DataDir, in.Common.Issuer.Logo)
	dir := in.Plan.Dir
	var written []string
	put := func(rel string, b []byte) error {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
		written = append(written, p)
		return nil
	}
	html, err := HTML(s, lang)
	if err != nil {
		return s, nil, err
	}
	js := func(v any) []byte { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }
	host, _ := os.Hostname()
	iv := Intervention{RunID: s.RunID, Profile: s.Profile, Reference: s.Reference, Technician: firstNonEmpty(s.Reference.Technician, in.Common.Technician),
		Started: s.Started, Ended: s.Ended, Interrupted: s.Interrupted, Verdict: s.Verdict,
		Console: ConsoleInfo{Version: in.Version, Host: host, OS: osName(), User: currentUser()}, Planned: in.Planned}
	seen := map[string]bool{}
	var pre []any
	for _, m := range in.Plan.Machines {
		iv.Targets = append(iv.Targets, TargetInfo{Machine: m.Dir, Host: m.Target.Host, Local: m.Target.Local, Source: m.Target.Source, Arch: m.Arch, Status: m.Status})
		pre = append(pre, map[string]any{"machine": m.Dir, "host": m.Target.Host, "local": m.Target.Local, "preflight": m.Preflight})
	}
	for _, j := range in.Plan.Jobs() {
		k := j.Step.Tool + "/" + j.Arch + "/" + j.SHA256
		if j.Version == "" || seen[k] {
			continue
		}
		seen[k] = true
		iv.Tools = append(iv.Tools, ToolVersion{Tool: j.Step.Tool, Version: j.Version, Arch: j.Arch, SHA256: j.SHA256})
	}
	sort.Slice(iv.Tools, func(i, j int) bool { return iv.Tools[i].Tool+iv.Tools[i].Arch < iv.Tools[j].Tool+iv.Tools[j].Arch })
	if pre == nil {
		pre = []any{}
	}
	for _, f := range []struct {
		rel string
		b   []byte
	}{{FileHTML, html}, {FileMD, Markdown(s, lang)}, {FileTicket, []byte(Ticket(s, lang))}, {FileJSON, js(s)},
		{FileIntervention, js(iv)}, {FilePreflight, js(pre)}} {
		if err := put(f.rel, f.b); err != nil {
			return s, written, err
		}
	}
	if s.CyFun != nil {
		if err := put(FileCyFun, js(s.CyFun)); err != nil {
			return s, written, err
		}
	}
	return s, written, nil
}
