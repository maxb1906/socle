// Package edgegui est l'hôte GUI sans réseau de Feuillet : une fenêtre
// Win32 contenant WebView2 (fork allégé third_party/webview2), la page étant
// injectée par NavigateToString (aucun serveur, même local). Le pont avec le
// frontend passe par chrome.webview.postMessage.
package edgegui

import (
	"io/fs"
	"regexp"
	"strings"
)

var (
	reCSS = regexp.MustCompile(`<link\s+rel="stylesheet"\s+href="([^"]+)"\s*/?>`)
	reJS  = regexp.MustCompile(`<script\s+src="([^"]+)"\s*>\s*</script>`)
)

// InlinePage produit une page autonome : feuilles de style et scripts
// référencés sont intégrés à la page.
func InlinePage(fsys fs.FS, index string) (string, error) {
	b, err := fs.ReadFile(fsys, index)
	if err != nil {
		return "", err
	}
	page := string(b)
	page = reCSS.ReplaceAllStringFunc(page, func(m string) string {
		p := reCSS.FindStringSubmatch(m)[1]
		c, err := fs.ReadFile(fsys, p)
		if err != nil {
			return m
		}
		return "<style>\n" + string(c) + "\n</style>"
	})
	page = reJS.ReplaceAllStringFunc(page, func(m string) string {
		p := reJS.FindStringSubmatch(m)[1]
		c, err := fs.ReadFile(fsys, p)
		if err != nil {
			return m
		}
		return "<script>\n" + strings.ReplaceAll(string(c), "</script>", `<\/script>`) + "\n</script>"
	})
	return page, nil
}

// MarkHost déclare l'hôte WebView2 dans la page elle-même, avant tout autre
// script. AddScriptToExecuteOnDocumentCreated est asynchrone : s'il n'est pas
// encore enregistré quand NavigateToString crée le document, le kit ne
// trouverait pas le pont et l'interface resterait vide.
func MarkHost(page string) string {
	const tag = "<script>window.__casseHost=true;</script>"
	if i := strings.Index(strings.ToLower(page), "<head>"); i >= 0 {
		return page[:i+6] + tag + page[i+6:]
	}
	return tag + page
}
