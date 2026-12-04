// Package vulndb : base réduite de vulnérabilités (catalogue KEV de la CISA,
// plages de versions de la NVD) générée AU BUILD (paquet vulndb/gen,
// commande tools/vulngen) et embarquée par chaque outil : aucun accès réseau
// à l'exécution. Une correspondance reste « possible » : un éditeur ou une
// distribution peut corriger sans changer le numéro de version annoncé.
//
// Utilisation dans un outil :
//
//	//go:generate go run github.com/maxb1906/socle/v2/tools/vulngen -cpe mozilla:firefox,… -o data.json
//	//go:embed data.json
//	var raw []byte
//	var db = vulndb.MustLoad(raw)
//	… db.Match([]string{"mozilla:firefox"}, "115.0.2")
package vulndb

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Range est une plage de versions vulnérables d'un produit CPE
// (« vendeur:produit »). Sans version exacte ni borne, elle ne conclut jamais.
type Range struct {
	CPE            string `json:"cpe"`
	Version        string `json:"version,omitempty"` // version exacte
	StartIncluding string `json:"start_including,omitempty"`
	StartExcluding string `json:"start_excluding,omitempty"`
	EndIncluding   string `json:"end_including,omitempty"`
	EndExcluding   string `json:"end_excluding,omitempty"`
}

// Entry est une vulnérabilité.
type Entry struct {
	CVE      string  `json:"cve"`
	Name     string  `json:"name,omitempty"` // intitulé KEV
	CVSS     float64 `json:"cvss,omitempty"` // score de base CVSS v3.x (0 : inconnu)
	KEV      bool    `json:"kev,omitempty"`  // activement exploitée (catalogue CISA)
	KEVAdded string  `json:"kev_added,omitempty"`
	Ranges   []Range `json:"ranges"`
}

// DB est une base chargée.
type DB struct {
	GeneratedAt string  `json:"generated_at"` // AAAA-MM-JJ
	Source      string  `json:"source"`
	Filter      string  `json:"filter,omitempty"` // filtre appliqué à la génération
	Entries     []Entry `json:"entries"`
}

// Load lit une base (JSON produit par vulndb/gen).
func Load(raw []byte) (*DB, error) {
	var d DB
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("vulndb : %w", err)
	}
	for i := range d.Entries {
		e := &d.Entries[i]
		if e.KEVAdded != "" {
			e.KEV = true
		}
	}
	return &d, nil
}

// MustLoad : Load pour une base embarquée (panique si elle est illisible,
// ce qu'un test de l'outil doit couvrir).
func MustLoad(raw []byte) *DB {
	d, err := Load(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// Marshal sérialise la base (entrées triées, indentation stable).
func (d *DB) Marshal() ([]byte, error) {
	sort.Slice(d.Entries, func(i, j int) bool { return d.Entries[i].CVE < d.Entries[j].CVE })
	b, err := json.MarshalIndent(d, "", " ")
	return append(b, '\n'), err
}

// Size renvoie le nombre de vulnérabilités.
func (d *DB) Size() int { return len(d.Entries) }

// Parts découpe une version en segments numériques (« 8.9p1 » → 8, 9, 1 ;
// « 17.0.9+9 » → 17, 0, 9 : métadonnées de build ignorées).
func Parts(v string) []int {
	if i := strings.IndexByte(v, '+'); i > 0 {
		v = v[:i]
	}
	var out []int
	cur, in := 0, false
	for _, r := range v {
		if r >= '0' && r <= '9' {
			if cur < 1<<40 {
				cur = cur*10 + int(r-'0')
			}
			in = true
			continue
		}
		if in {
			out = append(out, cur)
			cur, in = 0, false
		}
	}
	if in {
		out = append(out, cur)
	}
	return out
}

// Compare compare deux versions segment par segment (-1, 0, 1) ; un segment
// absent vaut 0 (« 2.4 » = « 2.4.0 »).
func Compare(a, b string) int {
	pa, pb := Parts(a), Parts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// In indique si la version v est dans la plage. Une plage sans borne ni
// version exacte (« toutes versions ») ne conclut jamais : trop vague.
func (r Range) In(v string) bool {
	if len(Parts(v)) == 0 {
		return false
	}
	if r.Version != "" {
		return Compare(v, r.Version) == 0
	}
	if r.StartIncluding == "" && r.StartExcluding == "" && r.EndIncluding == "" && r.EndExcluding == "" {
		return false
	}
	switch {
	case r.StartIncluding != "" && Compare(v, r.StartIncluding) < 0,
		r.StartExcluding != "" && Compare(v, r.StartExcluding) <= 0,
		r.EndIncluding != "" && Compare(v, r.EndIncluding) > 0,
		r.EndExcluding != "" && Compare(v, r.EndExcluding) >= 0:
		return false
	}
	return true
}

// Match renvoie les vulnérabilités qui touchent l'un des produits CPE à
// cette version : activement exploitées d'abord, puis par score décroissant,
// puis les plus récentes.
func (d *DB) Match(cpes []string, version string) []Entry {
	if d == nil || len(cpes) == 0 || len(Parts(version)) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, c := range cpes {
		want[strings.ToLower(c)] = true
	}
	var out []Entry
	for _, e := range d.Entries {
		for _, r := range e.Ranges {
			if want[strings.ToLower(r.CPE)] && r.In(version) {
				out = append(out, e)
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].KEV != out[j].KEV {
			return out[i].KEV
		}
		if out[i].CVSS != out[j].CVSS {
			return out[i].CVSS > out[j].CVSS
		}
		return out[i].CVE > out[j].CVE
	})
	return out
}
