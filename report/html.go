package report

import (
	"bufio"
	_ "embed"
	"html"
	"io"
	"sort"
	"time"
)

//go:embed report.css
var reportCSS string

// Rendu HTML écrit à la main (pas html/template) : html/template importe
// net/url, interdit dans l'arbre de dépendances de Feuillet (zéro réseau).
// Toute valeur variable passe par esc().

func esc(s string) string { return html.EscapeString(s) }

func ts(t time.Time) string { return t.Local().Format("2006-01-02 15:04:05") }

type htmlWriter struct {
	*bufio.Writer
	lang string
}

func (w *htmlWriter) s(parts ...string) {
	for _, p := range parts {
		_, _ = w.WriteString(p)
	}
}

func (w *htmlWriter) L(k string) string { return esc(label(w.lang, k)) }

// WriteHTML produit un document HTML autonome (CSS intégré, aucun script,
// aucune ressource externe).
func (r *Report) WriteHTML(out io.Writer) error {
	w := &htmlWriter{Writer: bufio.NewWriter(out), lang: r.Language}
	w.s(`<!doctype html>`, "\n", `<html lang="`, esc(r.Language), `"><head><meta charset="utf-8">`, "\n",
		`<meta name="viewport" content="width=device-width,initial-scale=1">`, "\n",
		`<title>`, esc(r.Title), `</title><style>`, reportCSS, `</style></head>`, "\n<body><main>\n")
	w.report(r)
	w.s(`<footer>`, w.L("generated"), " ", esc(r.Suite), " / ", esc(r.Tool), " ", esc(r.ToolVersion), " — schema ", esc(r.SchemaVersion), "</footer>\n</main></body></html>\n")
	return w.Flush()
}

func (w *htmlWriter) report(r *Report) {
	saved := w.lang
	w.lang = r.Language
	defer func() { w.lang = saved }()
	yn := w.L("no")
	if r.Host.Elevated {
		yn = w.L("yes")
	}
	w.s(`<header class="rh sev-`, esc(string(r.Worst())), `">`, "\n <h1>", esc(r.Title), "</h1>\n <dl class=\"meta\">\n")
	kv := func(k, v string) { w.s("  <div><dt>", w.L(k), "</dt><dd>", v, "</dd></div>\n") }
	kv("tool", esc(r.Tool+" "+r.ToolVersion))
	kv("host", esc(r.Host.Name))
	kv("os", esc(r.Host.OS))
	if r.Host.User != "" {
		kv("user", esc(r.Host.User))
	}
	kv("elevated", yn)
	kv("started", esc(ts(r.StartedAt)))
	kv("finished", esc(ts(r.FinishedAt)))
	w.s(" </dl>\n</header>\n<section><h2>", w.L("findings"), "</h2>\n")
	if len(r.Findings) == 0 {
		w.s("<p>", w.L("none"), "</p>\n")
	}
	for _, f := range r.Findings {
		sev := esc(string(f.Severity))
		w.s(`<article class="finding sev-`, sev, `">`, "\n <h3><span class=\"badge sev-", sev, `">`, w.L(string(f.Severity)), "</span> ", esc(f.Title))
		if f.Subject != "" {
			w.s(" <small>— ", esc(f.Subject), "</small>")
		}
		w.s("</h3>\n")
		if f.Detail != "" {
			w.s(" <p>", esc(f.Detail), "</p>\n")
		}
		if f.Remediation != "" {
			w.s(` <p class="rem"><b>`, w.L("remediation"), " :</b> ", esc(f.Remediation), "</p>\n")
		}
		if f.NeedsAdmin {
			w.s(` <p class="adm">⚠ `, w.L("needs_admin"), "</p>\n")
		}
		if len(f.Evidence) > 0 {
			keys := make([]string, 0, len(f.Evidence))
			for k := range f.Evidence {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			w.s(" <details><summary>", w.L("evidence"), `</summary><table class="kv">`)
			for _, k := range keys {
				w.s("<tr><th>", esc(k), "</th><td><code>", esc(f.Evidence[k]), "</code></td></tr>")
			}
			w.s("</table></details>\n")
		}
		w.s(` <div class="code">`, esc(f.Code))
		if f.Source != "" {
			w.s(" · ", esc(f.Source))
		}
		w.s("</div>\n</article>\n")
	}
	w.s("</section>\n")
	for _, s := range r.Sections {
		w.section(s)
	}
	if len(r.Limits) > 0 {
		w.s(`<section class="limits"><h2>`, w.L("limits"), "</h2><ul>")
		for _, l := range r.Limits {
			w.s("<li>", esc(l), "</li>")
		}
		w.s("</ul></section>\n")
	}
	if len(r.Actions) > 0 {
		w.s("<section><h2>", w.L("actions"), `</h2><table class="grid"><thead><tr><th>`, w.L("time"), "</th><th>", w.L("action"), "</th><th>",
			w.L("phase"), "</th><th>", w.L("target"), "</th><th>", w.L("detail"), "</th></tr></thead><tbody>\n")
		for _, a := range r.Actions {
			w.s(`<tr class="ph-`, esc(a.Phase), `"><td>`, esc(ts(a.Time)), "</td><td>", esc(a.Action), "</td><td>", esc(a.Phase), "</td><td>", esc(a.Target), "</td><td>", esc(a.Detail))
			if a.Error != "" {
				w.s(" <b>", esc(a.Error), "</b>")
			}
			for _, b := range a.Backups {
				w.s("<br><code>", esc(b), "</code>")
			}
			w.s("</td></tr>\n")
		}
		w.s("</tbody></table></section>\n")
	}
	if len(r.Databases) > 0 {
		w.s("<section><h2>", w.L("databases"), "</h2><ul>")
		for _, d := range r.Databases {
			w.s("<li>", esc(d.Name), " — ", esc(d.Version))
			if d.License != "" {
				w.s(" (", esc(d.License), ")")
			}
			w.s("</li>")
		}
		w.s("</ul></section>\n")
	}
	for _, c := range r.Children {
		w.s(`<div class="child">`)
		w.report(c)
		w.s("</div>\n")
	}
}

func (w *htmlWriter) section(s Section) {
	w.s(`<section id="`, esc(s.ID), `"><h2>`, esc(s.Title), "</h2>\n")
	if s.Text != "" {
		w.s(`<p class="pre">`, esc(s.Text), "</p>\n")
	}
	if len(s.KV) > 0 {
		w.s(`<table class="kv">`)
		for _, kv := range s.KV {
			w.s("<tr><th>", esc(kv[0]), "</th><td>", esc(kv[1]), "</td></tr>")
		}
		w.s("</table>\n")
	}
	for _, t := range s.Tables {
		w.s(`<table class="grid"><thead><tr>`)
		for _, c := range t.Columns {
			w.s("<th>", esc(c), "</th>")
		}
		w.s("</tr></thead><tbody>")
		for _, row := range t.Rows {
			w.s("<tr>")
			for _, c := range row {
				w.s("<td>", esc(c), "</td>")
			}
			w.s("</tr>")
		}
		w.s("</tbody></table>\n")
	}
	for _, c := range s.Children {
		w.s(`<div class="sub">`)
		w.section(c)
		w.s("</div>\n")
	}
	w.s("</section>\n")
}
