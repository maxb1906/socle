// Package i18n fournit les traductions de la console (toutes éditions) (assets/i18n/fr.json et
// en.json), avec le module commun de la suite (socle/i18n). Aucune chaîne
// destinée à l'utilisateur n'est écrite en dur dans le code.
package i18n

import (
	"os"
	"strings"
	"sync"

	si18n "github.com/maxb1906/socle/v2/i18n/named"

	"github.com/maxb1906/socle/v2/console/assets"
	"github.com/maxb1906/socle/v2/console/edition"
)

// Langues prises en charge.
const (
	FR = "fr"
	NL = "nl"
	EN = "en"
	DE = "de" // facultative : repli de → en → fr
)

// Bundle et Translator du module commun.
type (
	Bundle     = si18n.Bundle
	Translator = si18n.Translator
)

var (
	mu     sync.Mutex
	bundle *Bundle
	forEd  *edition.Edition
)

// Default renvoie les catalogues embarqués, au nom de l'édition courante.
func Default() *Bundle {
	mu.Lock()
	defer mu.Unlock()
	ed := edition.Current()
	if bundle == nil || forEd != ed {
		b, err := si18n.Load(assets.FS, "i18n")
		if err != nil {
			panic(err) // bug de construction, détecté par les tests
		}
		brand(b, ed)
		bundle, forEd = b, ed
	}
	return bundle
}

// brand remplace le nom de la console de référence par celui de l'édition
// (« Géomètre » → « Casse », « geometre » → « casse » : exe, dossier de
// données, archives…).
func brand(b *Bundle, ed *edition.Edition) {
	if ed.ID == edition.Geometre && ed.Name == "Géomètre" {
		return
	}
	r := strings.NewReplacer("Géomètre", ed.Name, "geometre", ed.ID, "Geometre", ed.Dir)
	b.Rewrite(func(_, _, msg string) string { return r.Replace(msg) })
}

// T renvoie un traducteur pour lang (français par défaut).
func T(lang string) *Translator { return Default().Translator(Norm(lang)) }

// Norm ramène une langue à fr, nl ou en ("" si inconnue).
func Norm(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(l, "fr"):
		return FR
	case strings.HasPrefix(l, "nl"):
		return NL
	case strings.HasPrefix(l, "en"):
		return EN
	case strings.HasPrefix(l, "de"):
		return DE
	}
	return ""
}

// Detect choisit la langue : <EDITION>_LANG (GEOMETRE_LANG…), puis la langue du système, puis le français.
func Detect() string {
	if l := Norm(os.Getenv(strings.ToUpper(edition.Current().ID) + "_LANG")); l != "" {
		return l
	}
	if l := Norm(systemLang()); l != "" {
		return l
	}
	return FR
}
