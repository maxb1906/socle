// Package page produit les rapports HTML autonomes (CSS en ligne,
// graphiques SVG, aucune ressource externe) et leur équivalent Markdown
// court (« à coller dans le ticket ») avec la charte commune de la suite.
package page

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"strings"
	"time"

	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/suite"
)

//go:embed assets/report.css
var css string

//go:embed assets/report.html.tmpl
var pageTmpl string

// Document est un rapport complet.
type Document struct {
	Lang     string
	Tool     string // nom technique (loupe)
	ToolName string // nom affiché (Loupe)
	Version  string
	Title    string
	Subtitle string
	Host     suite.Host
	User     string
	Admin    bool
	Mode     string
	Started  time.Time
	Ended    time.Time
	Status   suite.Status
	// Verdict remplace le libellé de statut quand il est renseigné
	// (ex. « CONFORME AVEC RÉSERVES »).
	Verdict  string
	Reboot   bool
	Summary  []string
	Findings []suite.Finding
	Gaps     []suite.Gap
	Sections []Section
	// HideMeta masque le tableau d'identification (PV au format propre).
	HideMeta bool
}

// Section est une partie du rapport.
type Section struct {
	ID     string
	Title  string
	Intro  string
	Blocks []Block
}

// Block est un élément de section. Un seul des champs est renseigné.
type Block struct {
	KV         [][2]string
	Table      *Table
	Findings   []suite.Finding
	Chart      *Chart
	Note       *Note
	List       []string
	Pre        string
	Signatures []string
	HTML       template.HTML
}

// Table est un tableau ; Classes permet de colorer une ligne (ok, warn, fail).
type Table struct {
	Headers []string
	Rows    [][]string
	Classes []string
}

// Note est un encadré.
type Note struct {
	Level string // info | ok | warn | fail
	Text  string
}

// Chart est un graphique simple (barres ou courbe) rendu en SVG.
type Chart struct {
	Kind   string // bar | line
	Title  string
	Unit   string
	Labels []string
	Values []float64
	// Threshold trace une ligne horizontale de référence (0 = aucune).
	Threshold float64
}

// Helpers de construction.

// KVBlock construit un bloc clé/valeur.
func KVBlock(pairs ...string) Block {
	var kv [][2]string
	for i := 0; i+1 < len(pairs); i += 2 {
		kv = append(kv, [2]string{pairs[i], pairs[i+1]})
	}
	return Block{KV: kv}
}

// TableBlock construit un bloc tableau.
func TableBlock(headers []string, rows [][]string, classes ...string) Block {
	return Block{Table: &Table{Headers: headers, Rows: rows, Classes: classes}}
}

// NoteBlock construit un encadré.
func NoteBlock(level, text string) Block { return Block{Note: &Note{Level: level, Text: text}} }

// FindingsBlock construit une liste de constats.
func FindingsBlock(f []suite.Finding) Block { return Block{Findings: f} }

// ListBlock construit une liste à puces.
func ListBlock(items ...string) Block { return Block{List: items} }

// ChartBlock construit un graphique.
func ChartBlock(c Chart) Block { return Block{Chart: &c} }

type view struct {
	*Document
	CSS     template.CSS
	Footer  string
	Dur     string
	StatusL string
}

//go:embed locales/*.json
var commonFS embed.FS

// CommonLocales renvoie les chaînes communes des outils à commandes
// (rapport, CLI, statuts), en fr.json, en.json et nl.json.
func CommonLocales() fs.FS { return i18n.Sub(commonFS, "locales") }

var bundle = i18n.MustNew(CommonLocales())

func (v view) T(key string) string { return bundle.T(v.Lang, key) }

func (v view) Sev(s suite.Severity) string { return bundle.T(v.Lang, "sev."+string(s)) }

func (v view) Txt(t suite.Text) string { return t.In(v.Lang) }

func (v view) GapReason(r string) string {
	if bundle.Has("gap." + r) {
		return bundle.T(v.Lang, "gap."+r)
	}
	return r
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("02/01/2006 15:04:05")
}

func statusClass(s suite.Status) string {
	switch s {
	case suite.StatusOK:
		return "ok"
	case suite.StatusWarn, suite.StatusPartial:
		return "warn"
	}
	return "fail"
}

var funcs = template.FuncMap{
	"time":        fmtTime,
	"statusClass": statusClass,
	"svg":         func(c *Chart) template.HTML { return renderSVG(c) },
	"rowClass": func(t *Table, i int) string {
		if i < len(t.Classes) {
			return t.Classes[i]
		}
		return ""
	},
	"hasHint": func(t suite.Text) bool { return !t.IsZero() },
	"lines":   func(s string) []string { return strings.Split(s, "\n") },
	"dict2":   func(v view, f []suite.Finding) findingsView { return findingsView{V: v, F: f} },
}

type findingsView struct {
	V view
	F []suite.Finding
}

var tmpl = template.Must(template.New("page").Funcs(funcs).Parse(pageTmpl))

// HTML rend le document en page HTML autonome.
func (d *Document) HTML() ([]byte, error) {
	lang := i18n.Normalize(d.Lang)
	d.Lang = lang
	v := view{Document: d, CSS: template.CSS(css)} //nolint:gosec // feuille de style embarquée dans l'exe
	v.Footer = bundle.Tf(lang, "report.generated", "tool", d.ToolName, "version", d.Version)
	if !d.Started.IsZero() && !d.Ended.IsZero() {
		v.Dur = d.Ended.Sub(d.Started).Round(time.Second).String()
	}
	v.StatusL = d.Verdict
	if v.StatusL == "" && d.Status != "" {
		v.StatusL = bundle.T(lang, "status."+string(d.Status))
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Markdown rend une version courte du document, à coller dans un ticket :
// en-tête, synthèse, constats et lacunes (les sections détaillées restent
// dans le HTML).
func (d *Document) Markdown() string {
	lang := i18n.Normalize(d.Lang)
	var b strings.Builder
	fmt.Fprintf(&b, "### %s — %s\n\n", d.ToolName, d.Title)
	fmt.Fprintf(&b, "- **%s** : %s", bundle.T(lang, "report.host"), d.Host.Name)
	if d.Host.OS != "" {
		fmt.Fprintf(&b, " (%s)", d.Host.OS)
	}
	b.WriteString("\n")
	if d.User != "" {
		fmt.Fprintf(&b, "- **%s** : %s\n", bundle.T(lang, "report.user"), d.User)
	}
	if !d.Ended.IsZero() {
		fmt.Fprintf(&b, "- **%s** : %s\n", bundle.T(lang, "report.date"), fmtTime(d.Ended))
	}
	st := d.Verdict
	if st == "" && d.Status != "" {
		st = bundle.T(lang, "status."+string(d.Status))
	}
	if st != "" {
		fmt.Fprintf(&b, "- **%s** : %s\n", bundle.T(lang, "report.status"), st)
	}
	if d.Reboot {
		fmt.Fprintf(&b, "- %s\n", bundle.T(lang, "report.reboot"))
	}
	if len(d.Summary) > 0 {
		fmt.Fprintf(&b, "\n**%s**\n\n", bundle.T(lang, "report.summary"))
		for _, s := range d.Summary {
			fmt.Fprintf(&b, "- %s\n", s)
		}
	}
	if len(d.Findings) > 0 {
		fmt.Fprintf(&b, "\n**%s**\n\n", bundle.T(lang, "report.findings"))
		for _, f := range d.Findings {
			fmt.Fprintf(&b, "- [%s] %s", bundle.T(lang, "sev."+string(f.Severity)), f.Title.In(lang))
			if h := f.Hint.In(lang); h != "" {
				fmt.Fprintf(&b, " — %s", strings.ReplaceAll(h, "\n", " ; "))
			}
			b.WriteString("\n")
		}
	}
	if len(d.Gaps) > 0 {
		fmt.Fprintf(&b, "\n**%s**\n\n", bundle.T(lang, "report.gaps"))
		for _, g := range d.Gaps {
			fmt.Fprintf(&b, "- %s\n", g.Impact.In(lang))
		}
	}
	return b.String()
}
