// Package detect repère des données personnelles dans un texte : numéro de
// registre national belge (contrôle modulo 97, naissances avant et après
// 2000), IBAN (contrôle ISO 7064 modulo 97), adresse électronique, numéro de
// téléphone belge.
//
// Repris des motifs de caviardage de Feuillet et complété par les contrôles
// de validité, pour que Feuillet (caviardage) et les outils d'audit (données
// sensibles RGPD dans les partages) partagent les mêmes détecteurs. Go pur,
// sans réseau (paquet contrôlé par « make zeronet »).
package detect

import (
	"math/big"
	"regexp"
	"strings"
	"unicode"
)

// Kind est une nature de donnée détectée.
type Kind string

// Natures de données.
const (
	RRN   Kind = "rrn"   // numéro de registre national belge
	IBAN  Kind = "iban"  // numéro de compte bancaire international
	Email Kind = "email" // adresse électronique
	Phone Kind = "phone" // numéro de téléphone belge
)

// Kinds liste toutes les natures, dans l'ordre de priorité.
var Kinds = []Kind{RRN, IBAN, Email, Phone}

// Patterns : expressions régulières (syntaxe RE2) de chaque nature, sans
// contrôle de validité. Elles sont reprises telles quelles par le caviardage
// de Feuillet.
var Patterns = map[Kind]string{
	// AA.MM.JJ-XXX.CC (séparateurs facultatifs).
	RRN:   `\b\d{2}[.\s]?\d{2}[.\s]?\d{2}[-\s]?\d{3}[.\s]?\d{2}\b`,
	IBAN:  `\b[A-Z]{2}\d{2}(?:\s?[A-Z0-9]{4}){2,7}(?:\s?[A-Z0-9]{1,4})?\b`,
	Email: `[\p{L}0-9._%+-]+@[\p{L}0-9.-]+\.[A-Za-z]{2,}`,
	// +32 / 0032 / 0…
	Phone: `(?:\+32|0032|\b0)[\s./-]?\d(?:[\s./-]?\d){7,8}\b`,
}

var compiled = func() map[Kind]*regexp.Regexp {
	m := map[Kind]*regexp.Regexp{}
	for k, p := range Patterns {
		m[k] = regexp.MustCompile(p)
	}
	return m
}()

// Match est une occurrence trouvée.
type Match struct {
	Kind  Kind   `json:"kind"`
	Start int    `json:"start"` // décalage en octets dans le texte
	End   int    `json:"end"`
	Text  string `json:"text"`
}

// Options règle la recherche.
type Options struct {
	Kinds []Kind // vide : toutes
	// NoValidate garde aussi les numéros dont le contrôle modulo 97 échoue
	// (caviardage prudent) ; par défaut ils sont écartés (audit : moins de
	// faux positifs).
	NoValidate bool
}

// Find renvoie les occurrences du texte, triées par position, sans
// chevauchement (la première nature de Kinds l'emporte).
func Find(text string, o Options) []Match {
	kinds := o.Kinds
	if len(kinds) == 0 {
		kinds = Kinds
	}
	var out []Match
	taken := func(s, e int) bool {
		for _, m := range out {
			if s < m.End && e > m.Start {
				return true
			}
		}
		return false
	}
	for _, k := range kinds {
		re := compiled[k]
		if re == nil {
			continue
		}
		for _, loc := range re.FindAllStringIndex(text, -1) {
			s := text[loc[0]:loc[1]]
			if !o.NoValidate && !Valid(k, s) {
				continue
			}
			if taken(loc[0], loc[1]) {
				continue
			}
			out = append(out, Match{Kind: k, Start: loc[0], End: loc[1], Text: s})
		}
	}
	sortMatches(out)
	return out
}

// Count compte les occurrences valides par nature.
func Count(text string, o Options) map[Kind]int {
	c := map[Kind]int{}
	for _, m := range Find(text, o) {
		c[m.Kind]++
	}
	return c
}

func sortMatches(ms []Match) {
	for i := 1; i < len(ms); i++ {
		for j := i; j > 0 && ms[j].Start < ms[j-1].Start; j-- {
			ms[j], ms[j-1] = ms[j-1], ms[j]
		}
	}
}

// Valid applique le contrôle de validité de la nature (RRN, IBAN) ; les
// autres natures sont valides dès qu'elles correspondent au motif.
func Valid(k Kind, s string) bool {
	switch k {
	case RRN:
		return ValidRRN(s)
	case IBAN:
		return ValidIBAN(s)
	}
	return true
}

func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidRRN vérifie un numéro de registre national belge : 11 chiffres, dont
// les deux derniers valent 97 − (9 premiers mod 97), ou 97 − ((2 suivi des
// 9 premiers) mod 97) pour une naissance à partir de 2000. Le mois peut
// valoir 0 (date inconnue) ou être augmenté de 20 ou 40 (numéro bis).
func ValidRRN(s string) bool {
	d := digits(s)
	if len(d) != 11 {
		return false
	}
	month := int(d[2]-'0')*10 + int(d[3]-'0')
	day := int(d[4]-'0')*10 + int(d[5]-'0')
	m := month % 20
	if month > 52 || m > 12 || day > 31 {
		return false
	}
	var base int64
	for _, r := range d[:9] {
		base = base*10 + int64(r-'0')
	}
	check := int64(d[9]-'0')*10 + int64(d[10]-'0')
	if 97-base%97 == check {
		return true
	}
	return 97-(2000000000+base)%97 == check
}

// ValidIBAN vérifie un IBAN : longueur de 15 à 34, longueur du pays connue
// (BE 16, NL 18, FR 27, LU 20, DE 22…), clé ISO 7064 modulo 97 égale à 1.
func ValidIBAN(s string) bool {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || r == '-' {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	v := b.String()
	if len(v) < 15 || len(v) > 34 {
		return false
	}
	if n, ok := ibanLength[v[:2]]; ok && n != len(v) {
		return false
	}
	re := v[4:] + v[:4]
	var num strings.Builder
	for _, r := range re {
		switch {
		case r >= '0' && r <= '9':
			num.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			num.WriteString(itoa(int(r-'A') + 10))
		default:
			return false
		}
	}
	n, ok := new(big.Int).SetString(num.String(), 10)
	if !ok {
		return false
	}
	return new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

func itoa(i int) string {
	return string([]byte{byte('0' + i/10), byte('0' + i%10)})
}

// ibanLength : longueur de l'IBAN des pays voisins et de l'UE les plus courants.
var ibanLength = map[string]int{
	"BE": 16, "NL": 18, "LU": 20, "FR": 27, "DE": 22, "GB": 22, "IE": 22, "ES": 24, "IT": 27,
	"PT": 25, "AT": 20, "CH": 21, "PL": 28, "DK": 18, "SE": 24, "FI": 18, "NO": 15, "CZ": 24,
	"SK": 24, "HU": 28, "RO": 24, "BG": 22, "GR": 27, "HR": 21, "SI": 19, "EE": 20, "LV": 21,
	"LT": 20, "MT": 31, "CY": 28, "MC": 27,
}

// Mask masque une valeur pour un rapport : seuls les 2 premiers et les 2
// derniers caractères significatifs restent visibles.
func Mask(s string) string {
	rs := []rune(s)
	var sig []int
	for i, r := range rs {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sig = append(sig, i)
		}
	}
	if len(sig) <= 4 {
		return strings.Repeat("*", len(rs))
	}
	for _, i := range sig[2 : len(sig)-2] {
		rs[i] = '*'
	}
	return string(rs)
}
