package referentiel

import (
	"sort"

	"github.com/maxb1906/socle/v2/suite"
)

// Status est le statut d'une exigence après évaluation.
type Status string

// Statuts d'une exigence, du pire au meilleur pour l'affichage.
const (
	NonCompliant  Status = "non_conforme" // au moins un contrôle rattaché en défaut
	Indeterminate Status = "indetermine"  // outil exécuté, mais verdict inconnu (constats tronqués, exécution partielle)
	Compliant     Status = "conforme"     // contrôles rattachés exécutés, aucun défaut
	NotCovered    Status = "non_couvert"  // aucun outil rattaché n'a tourné : à vérifier hors outils
)

// Run est l'exécution d'un outil sur une machine (un result.json).
type Run struct {
	Machine string
	Tool    string
	Result  *suite.Result
}

// Evidence est un élément qui fonde le statut d'une exigence.
type Evidence struct {
	Machine  string         `json:"machine,omitempty"`
	Tool     string         `json:"tool"`
	Finding  string         `json:"finding,omitempty"`
	Severity suite.Severity `json:"severity,omitempty"`
	Title    suite.Text     `json:"title,omitzero"`
	Status   Status         `json:"status"`
}

// ControlResult est le statut d'une exigence.
type ControlResult struct {
	Control  Control    `json:"control"`
	Status   Status     `json:"status"`
	Evidence []Evidence `json:"evidence,omitempty"`
}

// LevelStat résume un niveau (exigences du niveau et des niveaux inférieurs).
type LevelStat struct {
	Level         Level `json:"level"`
	Total         int   `json:"total"`
	Evaluated     int   `json:"evaluated"` // conformes + non conformes + indéterminées
	Compliant     int   `json:"compliant"`
	NonCompliant  int   `json:"non_compliant"`
	Indeterminate int   `json:"indeterminate"`
	KeyTotal      int   `json:"key_total"`
	KeyFailed     int   `json:"key_failed"`
}

// CoveragePct : part des exigences évaluées (0-100).
func (l LevelStat) CoveragePct() int { return pct(l.Evaluated, l.Total) }

// CompliancePct : part des exigences conformes parmi celles dont le verdict
// est connu (0-100).
func (l LevelStat) CompliancePct() int { return pct(l.Compliant, l.Compliant+l.NonCompliant) }

func pct(a, b int) int {
	if b == 0 {
		return 0
	}
	return (a*100 + b/2) / b
}

// NIS2Stat résume une mesure de l'article 21.2 au niveau visé.
type NIS2Stat struct {
	Measure      string     `json:"measure"`
	Label        suite.Text `json:"label"`
	Total        int        `json:"total"`
	Evaluated    int        `json:"evaluated"`
	NonCompliant int        `json:"non_compliant"`
}

// Coverage est le résultat de l'évaluation.
type Coverage struct {
	Framework string          `json:"framework"`
	Name      suite.Text      `json:"name"`
	Verified  bool            `json:"verified"` // référentiel validé sur le document officiel
	Target    Level           `json:"target"`
	Levels    []LevelStat     `json:"levels"`
	NIS2      []NIS2Stat      `json:"nis2"`
	Controls  []ControlResult `json:"controls"` // exigences du niveau visé
	Tools     []string        `json:"tools"`    // outils dont le résultat a été pris en compte
	Unmapped  []string        `json:"unmapped,omitempty"`
}

// Failed renvoie les exigences non conformes du niveau visé.
func (c *Coverage) Failed() []ControlResult { return c.with(NonCompliant) }

// Uncovered renvoie les exigences non couvertes du niveau visé.
func (c *Coverage) Uncovered() []ControlResult { return c.with(NotCovered) }

func (c *Coverage) with(s Status) []ControlResult {
	var out []ControlResult
	for _, r := range c.Controls {
		if r.Status == s {
			out = append(out, r)
		}
	}
	return out
}

// Level renvoie la statistique du niveau l.
func (c *Coverage) Level(l Level) LevelStat {
	for _, s := range c.Levels {
		if s.Level == l {
			return s
		}
	}
	return LevelStat{Level: l}
}

// usable : le résultat permet de juger les contrôles de l'outil.
func usable(r *suite.Result) bool {
	if r == nil {
		return false
	}
	switch r.Status {
	case suite.StatusOK, suite.StatusWarn, suite.StatusFail:
		return true
	}
	return false
}

// complete : tous les constats sont listés (pas de troncature à 20).
func complete(r *suite.Result) bool { return len(r.Findings) >= r.Counts.Total() }

// Evaluate calcule le statut des exigences jusqu'au niveau visé.
func (s *Set) Evaluate(runs []Run, target Level) *Coverage {
	if !target.Valid() {
		target = Important
	}
	f := s.Framework
	cov := &Coverage{Framework: f.ID, Name: f.Name, Verified: f.Verified, Target: target}
	ev := map[string][]Evidence{}
	toolsSeen := map[string]bool{}
	unmapped := map[string]bool{}
	for _, run := range runs {
		m := s.Mappings[run.Tool]
		if m == nil {
			if run.Result != nil {
				unmapped[run.Tool] = true
			}
			continue
		}
		if !usable(run.Result) {
			continue
		}
		toolsSeen[run.Tool] = true
		r := run.Result
		for _, id := range m.Coverage {
			ev[id] = append(ev[id], Evidence{Machine: run.Machine, Tool: run.Tool, Status: Compliant})
		}
		// Verdicts par règle : défaut, réussite explicite ou implicite.
		for _, rule := range m.Rules {
			st := Indeterminate
			var fails []Evidence
			for _, fd := range r.Findings {
				if rule.Match(fd.ID) && fd.Severity != suite.SevInfo {
					fails = append(fails, Evidence{Machine: run.Machine, Tool: run.Tool, Finding: fd.ID,
						Severity: fd.Severity, Title: fd.Title, Status: NonCompliant})
				}
			}
			explicit := false
			for _, k := range r.Checks {
				if !rule.Match(k.ID) {
					continue
				}
				explicit = true
				switch k.Status {
				case suite.CheckFail:
					if len(fails) == 0 {
						fails = append(fails, Evidence{Machine: run.Machine, Tool: run.Tool, Finding: k.ID, Status: NonCompliant})
					}
				case suite.CheckPass:
					if st == Indeterminate {
						st = Compliant
					}
				}
			}
			switch {
			case len(fails) > 0:
				for _, c := range rule.Controls {
					ev[c] = append(ev[c], fails...)
				}
				continue
			case !explicit && complete(r) && r.Status != suite.StatusPartial:
				st = Compliant
			case explicit && st == Indeterminate:
				continue // contrôles sans objet (na) sur cette machine
			}
			for _, c := range rule.Controls {
				ev[c] = append(ev[c], Evidence{Machine: run.Machine, Tool: run.Tool, Finding: rule.Finding, Status: st})
			}
		}
	}
	for _, l := range Levels {
		if l.Rank() > target.Rank() {
			break
		}
		cov.Levels = append(cov.Levels, LevelStat{Level: l})
	}
	nis := map[string]*NIS2Stat{}
	for _, c := range f.Controls {
		if c.Level.Rank() > target.Rank() {
			continue
		}
		cr := ControlResult{Control: c, Status: NotCovered}
		for _, e := range ev[c.ID] {
			if worse(e.Status, cr.Status) {
				cr.Status = e.Status
			}
			if e.Status == NonCompliant {
				cr.Evidence = append(cr.Evidence, e)
			}
		}
		if cr.Status != NonCompliant {
			cr.Evidence = dedupTools(ev[c.ID])
		}
		cov.Controls = append(cov.Controls, cr)
		for i := range cov.Levels {
			ls := &cov.Levels[i]
			if c.Level.Rank() > ls.Level.Rank() {
				continue
			}
			ls.Total++
			if c.Key {
				ls.KeyTotal++
			}
			switch cr.Status {
			case Compliant:
				ls.Evaluated++
				ls.Compliant++
			case NonCompliant:
				ls.Evaluated++
				ls.NonCompliant++
				if c.Key {
					ls.KeyFailed++
				}
			case Indeterminate:
				ls.Evaluated++
				ls.Indeterminate++
			}
		}
		for _, n := range c.NIS2 {
			st := nis[n]
			if st == nil {
				st = &NIS2Stat{Measure: n, Label: NIS2Measures[n]}
				nis[n] = st
			}
			st.Total++
			if cr.Status != NotCovered {
				st.Evaluated++
			}
			if cr.Status == NonCompliant {
				st.NonCompliant++
			}
		}
	}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		if st := nis[n]; st != nil {
			cov.NIS2 = append(cov.NIS2, *st)
		}
	}
	for t := range toolsSeen {
		cov.Tools = append(cov.Tools, t)
	}
	sort.Strings(cov.Tools)
	for t := range unmapped {
		if !toolsSeen[t] {
			cov.Unmapped = append(cov.Unmapped, t)
		}
	}
	sort.Strings(cov.Unmapped)
	return cov
}

// worse : a est-il plus grave que b (non_conforme > indéterminé > conforme > non couvert) ?
func worse(a, b Status) bool { return statusRank(a) > statusRank(b) }

func statusRank(s Status) int {
	switch s {
	case NonCompliant:
		return 3
	case Indeterminate:
		return 2
	case Compliant:
		return 1
	}
	return 0
}

// dedupTools garde une preuve par outil et par machine (exigence sans défaut).
func dedupTools(in []Evidence) []Evidence {
	seen := map[string]bool{}
	var out []Evidence
	for _, e := range in {
		k := e.Machine + "|" + e.Tool
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, Evidence{Machine: e.Machine, Tool: e.Tool, Status: e.Status})
	}
	return out
}
