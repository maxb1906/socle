// Package registre agrège localement les dossiers d'intervention d'une ou
// plusieurs consoles : historique par client et par site, tendances d'un
// bilan à l'autre (constats nouveaux, résolus, persistants ; compteurs ;
// couverture CyFun) et archive de remise au client. Lecture seule des
// dossiers ; aucune base de données (index construit à la volée).
package registre

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/referentiel"
	"github.com/maxb1906/socle/v2/suite"
)

// Entry est un dossier d'intervention indexé.
type Entry struct {
	ID      string       `json:"id"`  // relatif à sa racine, « / »
	Dir     string       `json:"dir"` // chemin absolu
	Client  string       `json:"client"`
	Site    string       `json:"site"`
	Profile string       `json:"profile"`
	Ticket  string       `json:"ticket,omitempty"`
	Started time.Time    `json:"started"`
	Verdict suite.Status `json:"verdict"`
	Counts  suite.Counts `json:"counts"`
	Planned string       `json:"planned,omitempty"` // nom de la planification (mode planifié)
	// CyFun : couverture au niveau visé de la synthèse (nil si absente).
	CyFun *referentiel.LevelStat `json:"cyfun,omitempty"`
}

// Key regroupe les dossiers comparables (client, site, profil).
func (e Entry) Key() string { return e.Client + "\x00" + e.Site + "\x00" + e.Profile }

// synth : champs de synthese.json utiles au registre.
type synth struct {
	Counts suite.Counts          `json:"counts"`
	CyFun  *referentiel.Coverage `json:"cyfun"`
}

// planned : champ facultatif d'intervention.json (mode planifié).
type planned struct {
	Planned string `json:"planned"`
}

// Index lit les dossiers des racines (les plus récents d'abord) ; renvoie
// aussi le nombre de dossiers illisibles ignorés.
func Index(roots ...string) ([]Entry, int) {
	var out []Entry
	skipped := 0
	for _, root := range roots {
		for _, d := range dossier.List(root) {
			iv := d.Intervention
			e := Entry{ID: d.ID, Dir: d.Dir, Client: strings.TrimSpace(iv.Reference.Client), Site: strings.TrimSpace(iv.Reference.Site),
				Profile: iv.Profile, Ticket: iv.Reference.Ticket, Started: iv.Started, Verdict: iv.Verdict}
			var s synth
			if b, err := os.ReadFile(filepath.Join(d.Dir, dossier.FileJSON)); err == nil && json.Unmarshal(b, &s) == nil {
				e.Counts = s.Counts
				if s.CyFun != nil {
					l := s.CyFun.Level(s.CyFun.Target)
					e.CyFun = &l
				}
			} else {
				skipped++
			}
			var p planned
			if b, err := os.ReadFile(filepath.Join(d.Dir, dossier.FileIntervention)); err == nil && json.Unmarshal(b, &p) == nil {
				e.Planned = p.Planned
			}
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out, skipped
}

// Filter garde les dossiers du client, du site et du profil donnés (vide :
// tous ; comparaison insensible à la casse).
func Filter(in []Entry, client, site, profile string) []Entry {
	var out []Entry
	for _, e := range in {
		if (client == "" || strings.EqualFold(e.Client, client)) && (site == "" || strings.EqualFold(e.Site, site)) &&
			(profile == "" || e.Profile == profile) {
			out = append(out, e)
		}
	}
	return out
}

// Find renvoie le dossier d'identifiant id (exact, chemin du dossier ou suffixe unique).
func Find(in []Entry, id string) *Entry {
	abs := filepath.Clean(id)
	id = strings.Trim(filepath.ToSlash(id), "/")
	var match []Entry
	for _, e := range in {
		if e.ID == id || filepath.Clean(e.Dir) == abs {
			return &e
		}
		if strings.HasSuffix(e.ID, id) {
			match = append(match, e)
		}
	}
	if len(match) == 1 {
		return &match[0]
	}
	return nil
}

// Item est un constat d'un dossier (clé machine|outil|identifiant).
type Item struct {
	Machine  string         `json:"machine"`
	Tool     string         `json:"tool"`
	ID       string         `json:"id"`
	Severity suite.Severity `json:"severity"`
	Title    suite.Text     `json:"title"`
}

func (i Item) key() string { return i.Machine + "|" + i.Tool + "|" + i.ID }

// Items relit les constats des result.json d'un dossier.
func Items(dir string) []Item {
	var out []Item
	seen := map[string]bool{}
	for _, r := range dossier.CyFunRuns(dir) {
		for _, f := range r.Result.Findings {
			it := Item{Machine: r.Machine, Tool: r.Tool, ID: f.ID, Severity: f.Severity, Title: f.Title}
			if !seen[it.key()] {
				seen[it.key()] = true
				out = append(out, it)
			}
		}
	}
	sortItems(out)
	return out
}

func sortItems(s []Item) {
	sort.SliceStable(s, func(i, j int) bool {
		if s[i].Severity.Rank() != s[j].Severity.Rank() {
			return s[i].Severity.Rank() < s[j].Severity.Rank()
		}
		return s[i].key() < s[j].key()
	})
}

// Trend compare deux dossiers successifs.
type Trend struct {
	From       Entry  `json:"from"`
	To         Entry  `json:"to"`
	New        []Item `json:"new"`
	Resolved   []Item `json:"resolved"`
	Persistent []Item `json:"persistent"`
	// SameProfile : faux si les deux dossiers ne viennent pas du même profil
	// (comparaison indicative seulement).
	SameProfile bool `json:"same_profile"`
}

// Compare calcule l'évolution de from à to.
func Compare(from, to Entry) Trend {
	t := Trend{From: from, To: to, SameProfile: from.Profile == to.Profile, New: []Item{}, Resolved: []Item{}, Persistent: []Item{}}
	a, b := map[string]Item{}, map[string]Item{}
	for _, i := range Items(from.Dir) {
		a[i.key()] = i
	}
	for _, i := range Items(to.Dir) {
		b[i.key()] = i
		if _, ok := a[i.key()]; ok {
			t.Persistent = append(t.Persistent, i)
		} else {
			t.New = append(t.New, i)
		}
	}
	for k, i := range a {
		if _, ok := b[k]; !ok {
			t.Resolved = append(t.Resolved, i)
		}
	}
	sortItems(t.New)
	sortItems(t.Resolved)
	sortItems(t.Persistent)
	return t
}

// Series est l'historique d'un client, d'un site et d'un profil.
type Series struct {
	Client  string  `json:"client"`
	Site    string  `json:"site"`
	Profile string  `json:"profile"`
	Entries []Entry `json:"entries"` // du plus ancien au plus récent
	Trends  []Trend `json:"trends"`  // entre dossiers successifs
}

// Last renvoie la dernière tendance (nil s'il n'y a qu'un dossier).
func (s Series) Last() *Trend {
	if len(s.Trends) == 0 {
		return nil
	}
	return &s.Trends[len(s.Trends)-1]
}

// Build regroupe les dossiers en séries comparables et calcule les tendances.
func Build(in []Entry) []Series {
	groups := map[string][]Entry{}
	var keys []string
	for _, e := range in {
		k := e.Key()
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], e)
	}
	sort.Strings(keys)
	var out []Series
	for _, k := range keys {
		es := groups[k]
		sort.SliceStable(es, func(i, j int) bool { return es[i].Started.Before(es[j].Started) })
		s := Series{Client: es[0].Client, Site: es[0].Site, Profile: es[0].Profile, Entries: es, Trends: []Trend{}}
		for i := 1; i < len(es); i++ {
			s.Trends = append(s.Trends, Compare(es[i-1], es[i]))
		}
		out = append(out, s)
	}
	return out
}
