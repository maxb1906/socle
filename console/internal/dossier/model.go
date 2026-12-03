// Package dossier produit le dossier d'intervention (§ 7.3) :
//
//	dossiers/<client>/<site>/<AAAA-MM-JJ_HHMM>_<profil>/
//	  synthese.html  synthese.pdf  synthese.md  ticket.txt
//	  machines/<MACHINE>/<outil>/result.json + rapports natifs
//	  domaine/<outil>/…
//	  annexes/journal.jsonl  empreintes.txt  preflight.json
//	  intervention.json
//
// La synthèse agrège les result.json : verdict global, tableau machines ×
// domaines en feux, top 10 des points d'attention, résumés de chaque outil,
// lacunes, annexes.
package dossier

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	sconfig "github.com/maxb1906/socle/v2/config"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
)

// Domains : colonnes de la synthèse, dans l'ordre du cadrage.
var Domains = []string{"securite-windows", "reseau", "connectivite", "applicatif", "stockage", "materiel", "trafic", "forensic", "active-directory"}

// Input est ce que la synthèse agrège.
type Input struct {
	Plan        *orchestrator.Plan
	Started     time.Time
	Ended       time.Time
	Interrupted bool
	Version     string
	Common      sconfig.Common // technicien, émetteur
	DataDir     string         // geometre-data (logo de l'émetteur)
}

// Cell est un feu du tableau machines × domaines.
type Cell struct {
	Status suite.Status `json:"status,omitempty"` // vide : domaine non couvert
	Tools  []string     `json:"tools,omitempty"`
}

// Row est une ligne du tableau.
type Row struct {
	Machine string       `json:"machine"`
	Host    string       `json:"host,omitempty"`
	OS      string       `json:"os,omitempty"`
	Status  suite.Status `json:"status"`
	Cells   []Cell       `json:"cells"`
	Err     string       `json:"err,omitempty"`
	Detail  string       `json:"detail,omitempty"`
}

// Point est un point d'attention de la synthèse.
type Point struct {
	Machine  string        `json:"machine"`
	Tool     string        `json:"tool"`
	Finding  suite.Finding `json:"finding"`
	Link     string        `json:"link,omitempty"` // relatif à la racine du dossier
	Severity int           `json:"-"`
}

// Summary est le résumé d'un outil sur une machine.
type Summary struct {
	Machine string        `json:"machine"`
	Tool    string        `json:"tool"`
	Step    string        `json:"step"`
	Status  suite.Status  `json:"status"`
	Score   *int          `json:"score,omitempty"`
	Text    suite.Text    `json:"text"`
	Counts  suite.Counts  `json:"counts"`
	Reports []ReportLink  `json:"reports,omitempty"`
	Err     string        `json:"err,omitempty"`
	Detail  string        `json:"detail,omitempty"`
	Version string        `json:"version,omitempty"`
	Started time.Time     `json:"started,omitzero"`
	Elapsed time.Duration `json:"elapsed"`
}

// ReportLink est un lien vers un rapport natif.
type ReportLink struct {
	Name string `json:"name"`
	Path string `json:"path"` // relatif à la racine du dossier, séparateur « / »
}

// Gap est une lacune : ce qui n'a pas pu être vérifié, et pourquoi.
type Gap struct {
	Machine string     `json:"machine"`
	Tool    string     `json:"tool,omitempty"`
	Reason  string     `json:"reason"`
	Impact  suite.Text `json:"impact"`
	// Key/Detail : lacune issue de la console (préflight, étape non exécutée).
	Key    string `json:"key,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Synthesis est le contenu de la synthèse (HTML, Markdown, ticket, JSON).
type Synthesis struct {
	Plan        *orchestrator.Plan `json:"-"`
	RunID       string             `json:"run_id"`
	Profile     string             `json:"profile"`
	Label       suite.Text         `json:"label"`
	Reference   orchestrator.Reference
	Started     time.Time    `json:"started"`
	Ended       time.Time    `json:"ended"`
	Interrupted bool         `json:"interrupted"`
	Verdict     suite.Status `json:"verdict"`
	Counts      suite.Counts `json:"counts"`
	Machines    int          `json:"machines"`
	Domains     []string     `json:"domains"` // colonnes présentes
	Rows        []Row        `json:"rows"`
	Domain      []Summary    `json:"domain_wide"` // outils de portée console
	Top         []Point      `json:"top"`
	Summaries   []Summary    `json:"summaries"`
	Gaps        []Gap        `json:"gaps"`
	Post        *Summary     `json:"post,omitempty"`
	Version     string       `json:"version"`
	Common      sconfig.Common
	LogoURI     string `json:"-"`
}

// TopN est le nombre de points d'attention mis en avant.
const TopN = 10

// domainOf renvoie le domaine d'un outil.
func domainOf(tool string) string {
	if in := catalog.Lookup(tool); in != nil {
		return in.Domain
	}
	return ""
}

// orderDomains renvoie les domaines utilisés : ceux de Domains dans leur
// ordre, puis les autres (outils de Casse, d'Établi, nouveaux outils) par
// ordre alphabétique — un domaine absent de Domains ne doit pas disparaître
// du tableau de la synthèse.
func orderDomains(used map[string]bool) []string {
	var out, rest []string
	known := map[string]bool{}
	for _, d := range Domains {
		known[d] = true
		if used[d] {
			out = append(out, d)
		}
	}
	for d := range used {
		if d != "" && !known[d] {
			rest = append(rest, d)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// Build agrège un bilan exécuté.
func Build(in Input) *Synthesis {
	pl := in.Plan
	s := &Synthesis{Plan: pl, RunID: pl.RunID, Profile: pl.Profile.ID, Label: pl.Profile.Label, Reference: pl.Reference,
		Started: in.Started, Ended: in.Ended, Interrupted: in.Interrupted, Verdict: pl.Worst(), Machines: len(pl.Machines),
		Version: in.Version, Common: in.Common}
	if in.Interrupted && s.Verdict.Rank() < suite.StatusPartial.Rank() {
		s.Verdict = suite.StatusPartial
	}
	used := map[string]bool{}
	for _, st := range pl.Profile.Steps {
		used[domainOf(st.Tool)] = true
	}
	s.Domains = orderDomains(used)
	var points []Point
	addJob := func(machine string, j *orchestrator.Job) {
		sm := summarize(machine, j)
		if j.Result != nil {
			for _, f := range j.Result.Findings {
				p := Point{Machine: machine, Tool: j.Step.Tool, Finding: f, Severity: f.Severity.Rank()}
				if f.Ref != "" {
					p.Link = filepath.ToSlash(filepath.Join(j.Rel, f.Ref))
				} else if len(sm.Reports) > 0 {
					p.Link = sm.Reports[0].Path
				}
				points = append(points, p)
			}
			c := j.Result.Counts
			s.Counts.Critical += c.Critical
			s.Counts.High += c.High
			s.Counts.Medium += c.Medium
			s.Counts.Low += c.Low
			s.Counts.Info += c.Info
			for _, g := range j.Result.Gaps {
				s.Gaps = append(s.Gaps, Gap{Machine: machine, Tool: j.Step.Tool, Reason: g.Reason, Impact: g.Impact})
			}
		}
		if j.Err != "" && (j.Result == nil || j.Status == suite.StatusError || j.Status == suite.StatusPartial) {
			s.Gaps = append(s.Gaps, Gap{Machine: machine, Tool: j.Step.Tool, Reason: "console", Key: j.Err, Detail: j.ErrDetail})
		}
		if j.Console {
			s.Domain = append(s.Domain, sm)
		} else {
			s.Summaries = append(s.Summaries, sm)
		}
	}
	for _, j := range pl.Console {
		addJob("", j)
	}
	for _, m := range pl.Machines {
		row := Row{Machine: m.Dir, Host: m.Target.Host, Status: m.Status}
		if m.Preflight != nil {
			row.OS = m.Preflight.OS
		}
		if m.Err != "" {
			row.Err, row.Detail = m.Err, m.ErrDetail
			s.Gaps = append(s.Gaps, Gap{Machine: m.Dir, Reason: "console", Key: m.Err, Detail: m.ErrDetail})
		}
		for _, d := range s.Domains {
			c := Cell{}
			for _, j := range m.Jobs {
				if domainOf(j.Step.Tool) != d || j.Status == "" {
					continue
				}
				if c.Status == "" || j.Status.Rank() > c.Status.Rank() {
					c.Status = j.Status
				}
				c.Tools = append(c.Tools, j.Key)
			}
			// Outils de portée console : même feu sur toutes les machines.
			for _, j := range pl.Console {
				if domainOf(j.Step.Tool) == d && j.Status != "" && (c.Status == "" || j.Status.Rank() > c.Status.Rank()) {
					c.Status = j.Status
					c.Tools = append(c.Tools, j.Key)
				}
			}
			row.Cells = append(row.Cells, c)
		}
		for _, j := range m.Jobs {
			if j.Status != "" || j.State == orchestrator.StateDone {
				addJob(m.Dir, j)
			} else if j.Err != "" && m.Err == "" {
				s.Gaps = append(s.Gaps, Gap{Machine: m.Dir, Tool: j.Step.Tool, Reason: "console", Key: j.Err, Detail: j.ErrDetail})
			}
		}
		s.Rows = append(s.Rows, row)
	}
	if pl.Post != nil && pl.Post.Status != "" {
		sm := summarize("", pl.Post)
		s.Post = &sm
		if pl.Post.Err != "" {
			s.Gaps = append(s.Gaps, Gap{Tool: "releve", Reason: "console", Key: pl.Post.Err, Detail: pl.Post.ErrDetail})
		}
	}
	sort.SliceStable(points, func(i, j int) bool {
		if points[i].Severity != points[j].Severity {
			return points[i].Severity < points[j].Severity
		}
		return points[i].Machine < points[j].Machine
	})
	if len(points) > TopN {
		points = points[:TopN]
	}
	s.Top = points
	return s
}

func summarize(machine string, j *orchestrator.Job) Summary {
	sm := Summary{Machine: machine, Tool: j.Step.Tool, Step: j.Key, Status: j.Status, Err: j.Err, Detail: j.ErrDetail,
		Version: j.Version, Started: j.Started}
	if !j.Ended.IsZero() && !j.Started.IsZero() {
		sm.Elapsed = j.Ended.Sub(j.Started).Round(time.Second)
	}
	if r := j.Result; r != nil {
		sm.Text, sm.Counts, sm.Score = r.Summary, r.Counts, r.Score
		if sm.Version == "" {
			sm.Version = r.Version
		}
		for _, a := range r.Artifacts {
			if a.Kind == suite.KindReport && !strings.HasSuffix(a.Path, ".md") {
				sm.Reports = append(sm.Reports, ReportLink{Name: filepath.Base(a.Path), Path: filepath.ToSlash(filepath.Join(j.Rel, a.Path))})
			}
		}
	}
	return sm
}
