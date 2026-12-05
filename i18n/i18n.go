// Package i18n fournit les catalogues FR/NL/EN embarqués des suites. Chaque
// outil enregistre ses propres fichiers <langue>.json ; le paquet fournit
// les chaînes communes (pkg/i18n/locales). Langue de repli : anglais.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
)

// Supported liste les langues prises en charge, dans l'ordre d'affichage.
var Supported = []string{"fr", "nl", "en"}

// Optional liste les langues facultatives : chargées si le catalogue existe,
// sinon repli anglais (allemand : de → en).
var Optional = []string{"de"}

// Fallback est la langue de repli.
const Fallback = "en"

//go:embed locales/*.json
var commonFS embed.FS

// Bundle contient les messages par langue.
type Bundle struct {
	mu   sync.RWMutex
	msgs map[string]map[string]string
	src  map[string]string          // clé → origine (pour diagnostics de complétude)
	opt  map[string]map[string]bool // origine → langues facultatives chargées
	orig map[string]bool            // origines chargées
}

// NewBundle crée un catalogue vide.
func NewBundle() *Bundle {
	return &Bundle{msgs: map[string]map[string]string{}, src: map[string]string{}, opt: map[string]map[string]bool{}, orig: map[string]bool{}}
}

// Default est le catalogue global, préchargé avec les chaînes communes.
var Default = func() *Bundle {
	b := NewBundle()
	if err := b.Load(commonFS, "locales", "shared"); err != nil {
		panic(err)
	}
	return b
}()

// Load charge <dir>/<langue>.json pour chaque langue prise en charge.
// Un fichier manquant est une erreur : chaque catalogue doit exister dans les 3 langues.
func (b *Bundle) Load(fsys fs.FS, dir, origin string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.orig[origin] = true
	for _, lang := range append(append([]string{}, Supported...), Optional...) {
		data, err := fs.ReadFile(fsys, path.Join(dir, lang+".json"))
		if err != nil {
			if isOptional(lang) {
				continue
			}
			return fmt.Errorf("i18n %s: %w", origin, err)
		}
		if isOptional(lang) {
			if b.opt[origin] == nil {
				b.opt[origin] = map[string]bool{}
			}
			b.opt[origin][lang] = true
		}
		var m map[string]string
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("i18n %s/%s.json: %w", origin, lang, err)
		}
		if b.msgs[lang] == nil {
			b.msgs[lang] = map[string]string{}
		}
		for k, v := range m {
			b.msgs[lang][k] = v
			b.src[k] = origin
		}
	}
	return nil
}

// MustLoad charge un catalogue dans Default et panique en cas d'erreur
// (catalogues embarqués : une erreur est un défaut de construction).
func MustLoad(fsys fs.FS, dir, origin string) {
	if err := Default.Load(fsys, dir, origin); err != nil {
		panic(err)
	}
}

// T traduit une clé ; args est passé à fmt.Sprintf si non vide.
// Clé inconnue : repli anglais puis la clé elle-même (visible, jamais vide).
func (b *Bundle) T(lang, key string, args ...any) string {
	b.mu.RLock()
	s, ok := b.msgs[lang][key]
	if !ok {
		s, ok = b.msgs[Fallback][key]
	}
	b.mu.RUnlock()
	if !ok {
		s = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Messages renvoie une copie des messages d'une langue (envoyée au frontend),
// complétée par le repli anglais.
func (b *Bundle) Messages(lang string) map[string]string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := map[string]string{}
	for k, v := range b.msgs[Fallback] {
		out[k] = v
	}
	for k, v := range b.msgs[lang] {
		out[k] = v
	}
	return out
}

// Missing liste les clés absentes d'au moins une langue, sous la forme
// "langue:clé (origine)". Utilisé par le test de complétude.
func (b *Bundle) Missing() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	all := map[string]bool{}
	for _, m := range b.msgs {
		for k := range m {
			all[k] = true
		}
	}
	var miss []string
	for k := range all {
		for _, l := range append(append([]string{}, Supported...), Optional...) {
			if isOptional(l) && !b.opt[b.src[k]][l] {
				continue // catalogue facultatif absent pour cette origine : repli
			}
			if v, ok := b.msgs[l][k]; !ok || strings.TrimSpace(v) == "" {
				miss = append(miss, l+":"+k+" ("+b.src[k]+")")
			}
		}
	}
	sort.Strings(miss)
	return miss
}

// FormatMismatch liste les clés dont le nombre de verbes fmt diffère entre langues.
func (b *Bundle) FormatMismatch() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var bad []string
	for k, ref := range b.msgs[Fallback] {
		n := countVerbs(ref)
		for _, l := range append(append([]string{}, Supported...), Optional...) {
			if v, ok := b.msgs[l][k]; ok && countVerbs(v) != n {
				bad = append(bad, l+":"+k)
			}
		}
	}
	sort.Strings(bad)
	return bad
}

func countVerbs(s string) int {
	n := 0
	for i := 0; i < len(s)-1; i++ {
		if s[i] == '%' {
			if s[i+1] == '%' {
				i++
				continue
			}
			n++
		}
	}
	return n
}

// Normalize ramène un code de langue quelconque (fr-BE, nl_BE.UTF-8…) à une
// langue prise en charge, ou "" si inconnue.
func Normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) < 2 {
		return ""
	}
	p := s[:2]
	for _, l := range append(append([]string{}, Supported...), Optional...) {
		if p == l {
			return l
		}
	}
	return ""
}

func isOptional(l string) bool {
	for _, o := range Optional {
		if o == l {
			return true
		}
	}
	return false
}

// Languages renvoie les langues disponibles : obligatoires, puis
// facultatives fournies par toutes les origines chargées (un outil dont le
// catalogue propre n'a pas de.json n'annonce pas l'allemand).
func (b *Bundle) Languages() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := append([]string{}, Supported...)
	for _, l := range Optional {
		all := len(b.orig) > 0
		for o := range b.orig {
			if !b.opt[o][l] {
				all = false
			}
		}
		if all {
			out = append(out, l)
		}
	}
	return out
}

// Detect choisit la langue : variable CASSE_LANG, langue de l'interface
// Windows, LANG/LC_ALL, puis repli.
func Detect() string {
	if l := Normalize(os.Getenv("CASSE_LANG")); l != "" {
		return Available(l)
	}
	if l := systemLang(); l != "" {
		return Available(l)
	}
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := Normalize(os.Getenv(v)); l != "" {
			return Available(l)
		}
	}
	return Fallback
}

// Available renvoie l si le catalogue global l'offre en entier (langue
// facultative), sinon la langue de repli.
func Available(l string) string {
	for _, a := range Default.Languages() {
		if a == l {
			return l
		}
	}
	return Fallback
}

// Localizer associe une langue à un catalogue.
type Localizer struct {
	Lang   string
	Bundle *Bundle
	// Rec, s'il est donné, mémorise chaque texte rendu avec sa clé et ses
	// arguments pour le rendre ensuite dans les autres langues (result.json
	// du contrat v2, qui porte les textes en FR/NL/EN).
	Rec *Recorder
}

// Recorder mémorise la clé et les arguments des textes rendus par un
// Localizer, pour retraduire un texte déjà produit dans une autre langue.
type Recorder struct {
	mu   sync.Mutex
	seen map[string]recorded
}

type recorded struct {
	key  string
	args []any
}

// NewRecorder crée un enregistreur vide.
func NewRecorder() *Recorder { return &Recorder{seen: map[string]recorded{}} }

func (r *Recorder) add(text, key string, args []any) {
	if r == nil || text == "" || text == key {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.seen[text]; !ok {
		r.seen[text] = recorded{key: key, args: append([]any(nil), args...)}
	}
}

// Translate rend dans lang un texte produit par un Localizer muni de cet
// enregistreur ; ok est faux si le texte n'a pas été produit par une seule
// clé (texte composé, donnée brute), auquel cas text est renvoyé tel quel.
func (r *Recorder) Translate(b *Bundle, text, lang string) (string, bool) {
	if r == nil || text == "" {
		return text, false
	}
	r.mu.Lock()
	rec, ok := r.seen[text]
	r.mu.Unlock()
	if !ok {
		return text, false
	}
	if b == nil {
		b = Default
	}
	return b.T(lang, rec.key, rec.args...), true
}

// For crée un Localizer sur Default.
func For(lang string) Localizer {
	if Normalize(lang) == "" {
		lang = Fallback
	}
	return Localizer{Lang: Normalize(lang), Bundle: Default}
}

// T traduit.
func (l Localizer) T(key string, args ...any) string {
	b := l.Bundle
	if b == nil {
		b = Default
	}
	s := b.T(l.Lang, key, args...)
	l.Rec.add(s, key, args)
	return s
}
