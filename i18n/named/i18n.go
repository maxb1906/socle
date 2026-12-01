// Package i18n est le module de traduction commun à la suite (jusqu'ici
// copié entre Arpent, Aplomb et Jalon) : catalogues JSON par langue
// (<langue>.json, clé → texte), variables {nom} ou {1}, {2}…, repli sur le
// français pour une clé absente.
package named

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
)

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

// Languages renvoie les codes de langue disponibles, triés.
func (b *Bundle) Languages() []string {
	langs := make([]string, 0, len(b.catalogs))
	for l := range b.catalogs {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	return langs
}

// Has indique si la langue lang est disponible.
func (b *Bundle) Has(lang string) bool {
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
	if !b.Has(lang) {
		lang = Fallback
	}
	return &Translator{bundle: b, lang: lang}
}

// Catalog renvoie les traductions de lang complétées par la langue de repli
// (pour une interface graphique).
func (b *Bundle) Catalog(lang string) map[string]string {
	out := make(map[string]string, len(b.catalogs[Fallback]))
	for k, v := range b.catalogs[Fallback] {
		out[k] = v
	}
	for k, v := range b.catalogs[lang] {
		out[k] = v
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
	if msg, ok := t.bundle.catalogs[t.lang][key]; ok {
		return msg
	}
	if msg, ok := t.bundle.catalogs[Fallback][key]; ok {
		return msg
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
