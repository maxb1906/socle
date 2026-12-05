// Package named est la forme « variables nommées » des catalogues de
// traduction (Géomètre, Arpent, Aplomb, Jalon, Établi) : catalogues JSON par
// langue (<langue>.json, clé → texte), variables {nom} ou {1}, {2}…, repli sur
// le français pour une clé absente. Les outils de forme « Casse » (variables
// fmt) utilisent le paquet parent i18n.
//
// Deux façons de charger : Load (tous les <langue>.json d'un dossier) et New
// (plusieurs sources superposées, chacune avec fr.json, en.json et, si
// présent, nl.json).
package named

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/suite"
)

// Langues du contrat v2.
const (
	FR = "fr"
	NL = "nl"
	EN = "en"
	DE = "de" // facultative (contrat 2.1) : repli de → en → fr
)

// Langs liste les langues du contrat v2, dans l'ordre d'affichage.
var Langs = []string{FR, NL, EN}

// Normalize ramène une langue à fr, nl ou en (fr par défaut).
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(l, "en"):
		return EN
	case strings.HasPrefix(l, "nl"):
		return NL
	case strings.HasPrefix(l, "de"):
		return DE
	}
	return FR
}

// chain renvoie l'ordre de recherche d'une langue.
func chain(lang string) []string {
	switch lang {
	case DE:
		return []string{DE, EN, FR}
	case FR:
		return []string{FR}
	}
	return []string{lang, FR}
}

// Fallback est la langue utilisée quand une clé manque dans la langue demandée.
const Fallback = "fr"

// Bundle regroupe les catalogues de toutes les langues disponibles.
type Bundle struct {
	catalogs map[string]map[string]string
}

// Load lit tous les fichiers <langue>.json du dossier dir de fsys.
func Load(fsys fs.FS, dir string) (*Bundle, error) {
	files, err := fs.Glob(fsys, path.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("i18n: no translation file in %q", dir)
	}
	b := &Bundle{catalogs: make(map[string]map[string]string, len(files))}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		var cat map[string]string
		if err := json.Unmarshal(data, &cat); err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", f, err)
		}
		b.catalogs[strings.TrimSuffix(path.Base(f), ".json")] = cat
	}
	return b, nil
}

// Rewrite remplace chaque message par f(langue, clé, message) : sert à
// personnaliser un catalogue commun (nom de l'édition d'une console…).
func (b *Bundle) Rewrite(f func(lang, key, msg string) string) {
	for lang, cat := range b.catalogs {
		for k, v := range cat {
			cat[k] = f(lang, k, v)
		}
	}
}

// Languages renvoie les codes de langue disponibles, triés.
func (b *Bundle) Languages() []string {
	langs := make([]string, 0, len(b.catalogs))
	for l := range b.catalogs {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	return langs
}

// HasLang indique si la langue lang est disponible.
func (b *Bundle) HasLang(lang string) bool {
	_, ok := b.catalogs[lang]
	return ok
}

// Keys renvoie les clés de la langue lang, triées.
func (b *Bundle) Keys(lang string) []string {
	keys := make([]string, 0, len(b.catalogs[lang]))
	for k := range b.catalogs[lang] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Translator renvoie un traducteur pour lang (langue de repli si absente).
func (b *Bundle) Translator(lang string) *Translator {
	if !b.HasLang(lang) {
		lang = Normalize(lang)
	}
	if !b.HasLang(lang) {
		if lang == DE && b.HasLang(EN) {
			lang = EN
		} else {
			lang = Fallback
		}
	}
	return &Translator{bundle: b, lang: lang}
}

// Catalog renvoie les traductions de lang complétées par la langue de repli
// (pour une interface graphique).
func (b *Bundle) Catalog(lang string) map[string]string {
	out := make(map[string]string, len(b.catalogs[Fallback]))
	c := chain(lang)
	for i := len(c) - 1; i >= 0; i-- {
		for k, v := range b.catalogs[c[i]] {
			out[k] = v
		}
	}
	return out
}

// Translator traduit des clés dans une langue donnée.
type Translator struct {
	bundle *Bundle
	lang   string
}

// Lang renvoie la langue effective du traducteur.
func (t *Translator) Lang() string { return t.lang }

// T traduit key et remplace les variables {nom} par les valeurs données en
// paires : T("hello", "version", "1.0"). Une clé absente est cherchée dans
// la langue de repli, puis renvoyée telle quelle pour rester visible.
func (t *Translator) T(key string, pairs ...string) string {
	msg := t.raw(key)
	if len(pairs) == 0 {
		return msg
	}
	repl := make([]string, 0, len(pairs))
	for i := 0; i+1 < len(pairs); i += 2 {
		repl = append(repl, "{"+pairs[i]+"}", pairs[i+1])
	}
	return strings.NewReplacer(repl...).Replace(msg)
}

// N traduit key avec des variables positionnelles {1}, {2}… (forme de Jalon).
func (t *Translator) N(key string, args ...any) string {
	msg := t.raw(key)
	if len(args) == 0 {
		return msg
	}
	repl := make([]string, 0, 2*len(args))
	for i, a := range args {
		repl = append(repl, "{"+strconv.Itoa(i+1)+"}", fmt.Sprint(a))
	}
	return strings.NewReplacer(repl...).Replace(msg)
}

func (t *Translator) raw(key string) string {
	return t.bundle.lookup(t.lang, key)
}

func (b *Bundle) lookup(lang, key string) string {
	for _, l := range chain(lang) {
		if msg, ok := b.catalogs[l][key]; ok {
			return msg
		}
	}
	return key
}

// CheckComplete vérifie que toutes les langues ont les mêmes clés et les
// mêmes variables ; à appeler dans un test de chaque outil.
func (b *Bundle) CheckComplete() error {
	var problems []string
	ref := b.catalogs[Fallback]
	for _, lang := range b.Languages() {
		cat := b.catalogs[lang]
		for k, v := range ref {
			w, ok := cat[k]
			if !ok {
				problems = append(problems, lang+": missing "+k)
				continue
			}
			if !sameVars(v, w) {
				problems = append(problems, lang+": variables differ in "+k)
			}
		}
		for k := range cat {
			if _, ok := ref[k]; !ok {
				problems = append(problems, lang+": extra "+k)
			}
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("i18n: %s", strings.Join(problems, "; "))
	}
	return nil
}

func vars(s string) []string {
	var out []string
	for {
		i := strings.IndexByte(s, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			break
		}
		out = append(out, s[i:i+j+1])
		s = s[i+j+1:]
	}
	sort.Strings(out)
	return out
}

func sameVars(a, b string) bool {
	va, vb := vars(a), vars(b)
	if len(va) != len(vb) {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return false
		}
	}
	return true
}

// New superpose des catalogues : chaque source contient fr.json et en.json
// (et nl.json s'il existe) à sa racine ; une clé d'une source suivante
// remplace la précédente.
func New(sources ...fs.FS) (*Bundle, error) {
	b := &Bundle{catalogs: map[string]map[string]string{FR: {}, EN: {}}}
	allDE := true // l'allemand n'est retenu que si chaque source le fournit
	for _, src := range sources {
		if _, err := fs.Stat(src, DE+".json"); err != nil {
			allDE = false
		}
		for _, lang := range append(append([]string{}, Langs...), DE) {
			data, err := fs.ReadFile(src, lang+".json")
			if err != nil {
				if lang == NL || lang == DE {
					continue
				}
				return nil, fmt.Errorf("catalogue %s : %w", lang, err)
			}
			m := map[string]string{}
			if err := json.Unmarshal(data, &m); err != nil {
				return nil, fmt.Errorf("catalogue %s : %w", lang, err)
			}
			if b.catalogs[lang] == nil {
				b.catalogs[lang] = map[string]string{}
			}
			for k, v := range m {
				b.catalogs[lang][k] = v
			}
		}
	}
	if !allDE {
		delete(b.catalogs, DE)
	}
	return b, nil
}

// MustNew est New qui panique en cas d'erreur (catalogues embarqués).
func MustNew(sources ...fs.FS) *Bundle {
	b, err := New(sources...)
	if err != nil {
		panic(err)
	}
	return b
}

// Sub renvoie un fs.FS pointant sur un sous-dossier (aide pour les embed).
func Sub(fsys fs.FS, dir string) fs.FS {
	s, err := fs.Sub(fsys, path.Clean(dir))
	if err != nil {
		panic(err)
	}
	return s
}

// T traduit une clé sans variable.
func (b *Bundle) T(lang, key string) string { return b.Tf(lang, key) }

// Tf traduit une clé et remplace les variables, passées par paires
// nom, valeur : Tf("fr", "boot.slow", "nom", "Spooler", "s", 12).
func (b *Bundle) Tf(lang, key string, kv ...any) string {
	return Format(b.lookup(Normalize(lang), key), Pairs(kv...))
}

// Text rend une clé dans les trois langues du contrat.
func (b *Bundle) Text(key string, kv ...any) suite.Text {
	t := suite.Text{FR: b.Tf(FR, key, kv...), NL: b.Tf(NL, key, kv...), EN: b.Tf(EN, key, kv...)}
	if b.HasLang(DE) {
		t.DE = b.Tf(DE, key, kv...)
	}
	return t
}

// Messages renvoie le catalogue complet d'une langue (pour le front),
// complété par le français.
func (b *Bundle) Messages(lang string) map[string]string { return b.Catalog(Normalize(lang)) }

// Has indique si la clé existe en français.
func (b *Bundle) Has(key string) bool {
	_, ok := b.catalogs[FR][key]
	return ok
}

// Pairs convertit une liste nom, valeur, nom, valeur… en table.
func Pairs(kv ...any) map[string]string {
	m := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		m[fmt.Sprint(kv[i])] = fmt.Sprint(kv[i+1])
	}
	return m
}

var varRe = regexp.MustCompile(`\{([A-Za-z0-9_.]+)\}`)

// Format remplace les {variables} d'un gabarit. Une variable inconnue est
// laissée telle quelle.
func Format(tpl string, vars map[string]string) string {
	if len(vars) == 0 || !strings.Contains(tpl, "{") {
		return tpl
	}
	return varRe.ReplaceAllStringFunc(tpl, func(m string) string {
		if v, ok := vars[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Vars renvoie les variables présentes dans un gabarit, triées.
func Vars(tpl string) []string {
	set := map[string]bool{}
	for _, m := range varRe.FindAllStringSubmatch(tpl, -1) {
		set[m[1]] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Problems liste les écarts entre langues (clé absente, variables
// différentes) ; vide si les catalogues sont complets.
func (b *Bundle) Problems() []string {
	if err := b.CheckComplete(); err != nil {
		return strings.Split(strings.TrimPrefix(err.Error(), "i18n: "), "; ")
	}
	return nil
}
