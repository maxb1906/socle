package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/maxb1906/socle/v2/referentiel"
	"github.com/maxb1906/socle/v2/suite"
)

// Load lit les catalogues YAML du dossier puis les JSON (qui remplacent un
// catalogue YAML du même outil). Chaque catalogue est validé.
func Load(dir string, jsonFiles []string) ([]*suite.Catalog, error) {
	byTool := map[string]*suite.Catalog{}
	m, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	for _, p := range m {
		b, err := os.ReadFile(p) //nolint:gosec // G304 : outil de génération
		if err != nil {
			return nil, err
		}
		var c suite.Catalog
		if err := yaml.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("%s : %w", filepath.Base(p), err)
		}
		if err := suite.ValidateCatalog(&c); err != nil {
			return nil, fmt.Errorf("%s : %w", filepath.Base(p), err)
		}
		byTool[c.Tool] = &c
	}
	for _, p := range jsonFiles {
		b, err := os.ReadFile(p) //nolint:gosec // G304 : idem
		if err != nil {
			return nil, err
		}
		var c suite.Catalog
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("%s : %w", filepath.Base(p), err)
		}
		if err := suite.ValidateCatalog(&c); err != nil {
			return nil, fmt.Errorf("%s : %w", filepath.Base(p), err)
		}
		byTool[c.Tool] = &c
	}
	var out []*suite.Catalog
	for _, c := range byTool {
		sort.Slice(c.Entries, func(i, j int) bool { return c.Entries[i].ID < c.Entries[j].ID })
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tool < out[j].Tool })
	return out, nil
}

type control struct {
	ID, Level string
	Title     suite.Text
}

type page struct {
	Tool    string
	Version string
	E       suite.CatalogEntry
	CyFun   []control
	Langs   []string
	Root    string
}

var langs = []string{"fr", "nl", "en"}

var labels = map[string]map[string]string{
	"fr": {"sev": "Sévérité", "dom": "Domaine", "desc": "Ce qui est vérifié", "fix": "Correction", "refs": "Références", "cyfun": "Exigences CyberFundamentals 2023", "index": "Tous les constats", "title": "Constats des suites", "tool": "Outil", "sep": " : "},
	"nl": {"sev": "Ernst", "dom": "Domein", "desc": "Wat wordt gecontroleerd", "fix": "Oplossing", "refs": "Referenties", "cyfun": "CyberFundamentals 2023-vereisten", "index": "Alle bevindingen", "title": "Bevindingen van de suites", "tool": "Tool", "sep": ": "},
	"en": {"sev": "Severity", "dom": "Domain", "desc": "What is checked", "fix": "Fix", "refs": "References", "cyfun": "CyberFundamentals 2023 requirements", "index": "All findings", "title": "Suite findings", "tool": "Tool", "sep": ": "},
}

var sevNames = map[string]map[suite.Severity]string{
	"fr": {suite.SevCritical: "critique", suite.SevHigh: "élevée", suite.SevMedium: "moyenne", suite.SevLow: "faible", suite.SevInfo: "information"},
	"nl": {suite.SevCritical: "kritiek", suite.SevHigh: "hoog", suite.SevMedium: "middel", suite.SevLow: "laag", suite.SevInfo: "informatie"},
	"en": {suite.SevCritical: "critical", suite.SevHigh: "high", suite.SevMedium: "medium", suite.SevLow: "low", suite.SevInfo: "information"},
}

var funcs = template.FuncMap{
	"in":    func(t suite.Text, l string) string { return t.In(l) },
	"lbl":   func(l, k string) string { return labels[l][k] },
	"sev":   func(l string, s suite.Severity) string { return sevNames[l][s] },
	"upper": strings.ToUpper,
	"page":  suite.CatalogPage,
	"lvl":   func(l string, lv string) string { return referentiel.LevelName(referentiel.Level(lv), l) },
}

const css = `body{font:15px/1.5 system-ui,sans-serif;max-width:52rem;margin:2rem auto;padding:0 1rem;color:#222}
h1{font-size:1.4rem}h2{font-size:1.1rem;margin-top:1.6rem;border-top:1px solid #ddd;padding-top:1rem}
code{background:#f3f3f3;padding:0 .3em}nav a{margin-right:1em}.sev{display:inline-block;padding:0 .5em;border-radius:3px;color:#fff}
.critical{background:#a40000}.high{background:#d9480f}.medium{background:#b08800}.low{background:#3b6ea8}.info{background:#777}
table{border-collapse:collapse;width:100%}td,th{border-bottom:1px solid #eee;padding:.25em .4em;text-align:left;vertical-align:top}`

var pageTpl = template.Must(template.New("p").Funcs(funcs).Parse(`<!DOCTYPE html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{.E.ID}} — {{in .E.Title "fr"}}</title><style>` + css + `</style></head><body>
<nav><a href="{{.Root}}index.html">← {{lbl "fr" "index"}}</a>{{range .Langs}}<a href="#{{.}}">{{upper .}}</a>{{end}}</nav>
<h1><code>{{.E.ID}}</code> <span class="sev {{.E.Severity}}">{{sev "fr" .E.Severity}}</span></h1>
{{$e := .E}}{{$c := .CyFun}}{{range .Langs}}{{$l := .}}
<section id="{{$l}}" lang="{{$l}}"><h2>{{in $e.Title $l}} <small>({{upper $l}})</small></h2>
<p>{{lbl $l "tool"}}{{lbl $l "sep"}}<b>{{$.Tool}}</b>{{if $e.Domain}} · {{lbl $l "dom"}}{{lbl $l "sep"}}{{$e.Domain}}{{end}} · {{lbl $l "sev"}}{{lbl $l "sep"}}{{sev $l $e.Severity}}</p>
{{if not $e.Description.IsZero}}<h3>{{lbl $l "desc"}}</h3><p>{{in $e.Description $l}}</p>{{end}}
{{if not $e.Fix.IsZero}}<h3>{{lbl $l "fix"}}</h3><p>{{in $e.Fix $l}}</p>{{end}}
{{if $c}}<h3>{{lbl $l "cyfun"}}</h3><ul>{{range $c}}<li><code>{{.ID}}</code> {{in .Title $l}} — {{lvl $l .Level}}</li>{{end}}</ul>{{end}}
</section>{{end}}
{{if .E.Refs}}<h2>{{lbl "fr" "refs"}} · {{lbl "nl" "refs"}} · {{lbl "en" "refs"}}</h2><ul>{{range .E.Refs}}<li><a href="{{.}}" rel="noreferrer">{{.}}</a></li>{{end}}</ul>{{end}}
</body></html>
`))

var indexTpl = template.Must(template.New("i").Funcs(funcs).Parse(`<!DOCTYPE html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{lbl "fr" "title"}}</title><style>` + css + `</style></head><body>
<h1>{{lbl "fr" "title"}} · {{lbl "nl" "title"}} · {{lbl "en" "title"}}</h1>
{{range .}}<h2 id="{{.Tool}}">{{.Tool}}{{if .Version}} <small>{{.Version}}</small>{{end}}</h2>
<table>{{$t := .Tool}}{{range .Entries}}<tr><td><a href="{{page $t .ID}}"><code>{{.ID}}</code></a></td><td><span class="sev {{.Severity}}">{{sev "fr" .Severity}}</span></td><td>{{in .Title "fr"}}</td></tr>{{end}}</table>
{{end}}</body></html>
`))

// Generate écrit le site ; renvoie le nombre de pages de constats.
func Generate(cats []*suite.Catalog, out string) (int, error) {
	set, err := referentiel.Default()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range cats {
		for _, e := range c.Entries {
			p := page{Tool: c.Tool, Version: c.Version, E: e, Langs: langs, Root: "../"}
			for _, id := range set.ControlsFor(c.Tool, e.ID) {
				if ctl := set.Framework.Control(id); ctl != nil {
					p.CyFun = append(p.CyFun, control{ID: ctl.ID, Level: string(ctl.Level), Title: ctl.Title})
				}
			}
			var b bytes.Buffer
			if err := pageTpl.Execute(&b, p); err != nil {
				return n, err
			}
			dst := filepath.Join(out, filepath.FromSlash(suite.CatalogPage(c.Tool, e.ID)))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return n, err
			}
			if err := os.WriteFile(dst, b.Bytes(), 0o644); err != nil { //nolint:gosec // G306 : site public
				return n, err
			}
			n++
		}
	}
	var b bytes.Buffer
	if err := indexTpl.Execute(&b, cats); err != nil {
		return n, err
	}
	return n, os.WriteFile(filepath.Join(out, "index.html"), b.Bytes(), 0o644) //nolint:gosec // G306 : idem
}
