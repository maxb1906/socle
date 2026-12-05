// Package orchestrator exécute un bilan : plan machines × étapes, pool de
// machines (8 en parallèle par défaut), étapes d'une machine en série dans
// l'ordre du profil, outils de portée « console » une seule fois, délai par
// outil et budget global, annulation par machine ou globale, événements
// unifiés en direct. Un outil en échec n'arrête pas le bilan.
package orchestrator

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/target"
)

// États d'une étape.
const (
	StatePending   = "pending"
	StateRunning   = "running"
	StateDone      = "done"
	StateSkipped   = "skipped"
	StateCancelled = "cancelled"
)

// Reference est la référence d'intervention (§ 6), obligatoire à distance.
type Reference struct {
	Client     string `json:"client"`
	Site       string `json:"site"`
	Ticket     string `json:"ticket"` // mandat ou numéro de ticket
	Technician string `json:"technician"`
}

// Complete indique une référence suffisante pour un bilan distant.
func (r Reference) Complete() bool {
	return strings.TrimSpace(r.Client) != "" && strings.TrimSpace(r.Ticket) != "" && strings.TrimSpace(r.Technician) != ""
}

// Job est l'exécution d'une étape sur une machine (ou depuis la console).
type Job struct {
	Machine  string         `json:"machine"`
	Key      string         `json:"key"` // dossier de l'étape (outil, ou outil-profil)
	Step     profile.Step   `json:"step"`
	Console  bool           `json:"console,omitempty"`
	Params   map[string]any `json:"params,omitempty"`
	Rel      string         `json:"rel"` // dossier relatif à la racine du dossier d'intervention
	OutDir   string         `json:"-"`   // dossier absolu des sorties
	Deadline time.Duration  `json:"deadline"`
	Arch     string         `json:"arch,omitempty"`
	Version  string         `json:"version,omitempty"`
	SHA256   string         `json:"sha256,omitempty"`
	Contract string         `json:"contract,omitempty"` // version du contrat de l'outil
	Langs    []string       `json:"langs,omitempty"`    // langues facultatives annoncées (de)

	State    string        `json:"state"`
	Status   suite.Status  `json:"status,omitempty"`
	Exit     int           `json:"exit"`
	Progress int           `json:"progress"`
	Phase    *suite.Text   `json:"phase,omitempty"`
	Started  time.Time     `json:"started,omitzero"`
	Ended    time.Time     `json:"ended,omitzero"`
	Result   *suite.Result `json:"result,omitempty"`
	// Err est une clé de traduction (job.err.*) et ErrDetail un complément.
	Err       string `json:"err,omitempty"`
	ErrDetail string `json:"err_detail,omitempty"`
	Stderr    string `json:"-"`
	Findings  int    `json:"findings"`
}

// Machine est une cible et ses étapes.
type Machine struct {
	Target    target.Target `json:"target"`
	Dir       string        `json:"dir"` // nom du dossier machines/<Dir>
	Jobs      []*Job        `json:"jobs"`
	Arch      string        `json:"arch,omitempty"`
	OS        string        `json:"os,omitempty"`
	Preflight *Preflight    `json:"preflight,omitempty"`
	State     string        `json:"state"`
	Status    suite.Status  `json:"status,omitempty"`
	Err       string        `json:"err,omitempty"`
	ErrDetail string        `json:"err_detail,omitempty"`
	Started   time.Time     `json:"started,omitzero"`
	Ended     time.Time     `json:"ended,omitzero"`
}

// Check est une vérification de préflight.
type Check struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Warn   bool   `json:"warn,omitempty"` // non bloquant
	Key    string `json:"key"`            // explication en langage support (preflight.*)
	Detail string `json:"detail,omitempty"`
}

// Preflight est le résultat du préflight d'une cible.
type Preflight struct {
	Host      string   `json:"host"`
	Address   string   `json:"address,omitempty"`
	Transport string   `json:"transport,omitempty"` // https, http
	Auth      string   `json:"auth,omitempty"`      // kerberos, negotiate
	Admin     bool     `json:"admin"`
	OS        string   `json:"os,omitempty"`
	Arch      string   `json:"arch,omitempty"`
	FreeMB    int64    `json:"free_mb,omitempty"`
	Present   []string `json:"present,omitempty"` // outils de la suite déjà présents
	Checks    []Check  `json:"checks"`
	OK        bool     `json:"ok"`
}

// Plan est un bilan prêt à exécuter.
type Plan struct {
	RunID      string            `json:"run_id"`
	Profile    *profile.Profile  `json:"profile"`
	Reference  Reference         `json:"reference"`
	Lang       string            `json:"lang"`
	ReportLang string            `json:"report_lang"`
	Dir        string            `json:"dir"` // racine du dossier d'intervention
	Console    []*Job            `json:"console"`
	Machines   []*Machine        `json:"machines"`
	Post       *Job              `json:"post,omitempty"`
	Remote     bool              `json:"remote"`
	Extra      map[string]string `json:"extra,omitempty"`
	// ScelleRecipients sont les destinataires age des archives Scellé.
	ScelleRecipients []string `json:"scelle_recipients,omitempty"`
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

// SafeName rend un nom utilisable comme nom de dossier.
func SafeName(s string) string {
	n := strings.Trim(unsafeName.ReplaceAllString(s, "_"), "._")
	if n == "" {
		return "machine"
	}
	return n
}

// NewPlan construit le plan d'un bilan pour des cibles.
func NewPlan(p *profile.Profile, targets []target.Target, dir, runID string) (*Plan, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("no target")
	}
	if p.Targets.Exact > 0 && len(targets) != p.Targets.Exact {
		return nil, fmt.Errorf("profile %s needs exactly %d targets", p.ID, p.Targets.Exact)
	}
	if p.Targets.Max > 0 && len(targets) > p.Targets.Max {
		return nil, fmt.Errorf("profile %s accepts at most %d targets", p.ID, p.Targets.Max)
	}
	pl := &Plan{RunID: runID, Profile: p, Dir: dir}
	seen := map[string]int{}
	for _, t := range targets {
		name := SafeName(strings.ToUpper(t.Name))
		if n := seen[name]; n > 0 {
			name = fmt.Sprintf("%s_%d", name, n+1)
		}
		seen[name]++
		m := &Machine{Target: t, Dir: name, State: StatePending}
		if !t.Local {
			pl.Remote = true
		}
		for _, s := range p.Steps {
			if s.Scope != profile.ScopeMachine {
				continue
			}
			key := s.Key(p)
			rel := filepath.Join("machines", name, key)
			m.Jobs = append(m.Jobs, &Job{Machine: name, Key: key, Step: s, Rel: rel, OutDir: filepath.Join(dir, rel), State: StatePending})
		}
		pl.Machines = append(pl.Machines, m)
	}
	for _, s := range p.Steps {
		if s.Scope != profile.ScopeConsole {
			continue
		}
		key := s.Key(p)
		rel := filepath.Join("domaine", key)
		pl.Console = append(pl.Console, &Job{Machine: "", Key: key, Step: s, Console: true, Rel: rel, OutDir: filepath.Join(dir, rel), State: StatePending})
	}
	if p.Post == profile.PostReleveDiff {
		rel := "comparaison"
		pl.Post = &Job{Key: "releve-diff", Step: profile.Step{Tool: "releve", Profile: "diff", Scope: profile.ScopeConsole}, Console: true,
			Rel: rel, OutDir: filepath.Join(dir, rel), State: StatePending}
	}
	return pl, nil
}

// Jobs renvoie toutes les étapes du plan.
func (p *Plan) Jobs() []*Job {
	var out []*Job
	out = append(out, p.Console...)
	for _, m := range p.Machines {
		out = append(out, m.Jobs...)
	}
	if p.Post != nil {
		out = append(out, p.Post)
	}
	return out
}

// Worst renvoie le pire statut du plan (pour le code de sortie).
func (p *Plan) Worst() suite.Status {
	worst := suite.StatusOK
	for _, j := range p.Jobs() {
		if j.State == StateSkipped && j.Status == "" {
			continue
		}
		if j.Status != "" && j.Status.Rank() > worst.Rank() {
			worst = j.Status
		}
	}
	for _, m := range p.Machines {
		if m.Status != "" && m.Status.Rank() > worst.Rank() {
			worst = m.Status
		}
	}
	return worst
}

// ExitCode calcule le code de sortie du bilan (contrat suite) : pire
// résultat ; 4 si le bilan a été interrompu.
func (p *Plan) ExitCode(interrupted bool) int {
	if interrupted {
		return suite.ExitInterrupted
	}
	return p.Worst().ExitCode()
}

// Deadline calcule le délai d'une étape : deux fois la durée du profil (ou du
// paramètre de durée) plus une minute, deux minutes au moins ; borné par max.
func Deadline(tp *suite.Profile, params map[string]any, max time.Duration) time.Duration {
	base := 60 * time.Second
	if tp != nil && tp.DurationS > 0 {
		base = time.Duration(tp.DurationS) * time.Second
	}
	for _, k := range []string{"duration", "duree"} {
		if v, ok := params[k]; ok {
			if s, ok := v.(string); ok {
				if d, err := time.ParseDuration(s); err == nil && d > 0 {
					base = d
				}
			}
		}
	}
	d := 2*base + time.Minute
	if d < 2*time.Minute {
		d = 2 * time.Minute
	}
	if max > 0 && d > max {
		d = max
	}
	return d
}
