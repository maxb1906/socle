// Package bilan prépare et exécute un bilan pour la ligne de commande et la
// fenêtre : plan, écran de confirmation (machines × outils, droits, durée,
// empreinte), contrôle de la référence d'intervention, dossier, journal des
// actions, exécution et synthèse.
package bilan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	sconfig "github.com/maxb1906/socle/v2/config"
	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/audit"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/config"
	"github.com/maxb1906/socle/v2/console/internal/i18n"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/paths"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/target"
	"github.com/maxb1906/socle/v2/suite"
)

// Deps regroupe ce dont un bilan a besoin.
type Deps struct {
	Layout  paths.Layout
	Config  *config.Config
	Catalog *catalog.Catalog
	Version string
	// Local et Remote ouvrent les sessions (Remote nil : distant impossible).
	Local  orchestrator.Runner
	Remote orchestrator.Runner
	// Hooks de fin d'exécution (synthèse, PDF), appelés dans l'ordre.
	Finish []func(ctx context.Context, o *Outcome) error
}

// AuditSetter est implémenté par les runners qui consignent leurs actions
// (poussées et rapatriements à distance).
type AuditSetter interface {
	SetAudit(orchestrator.Audit)
}

// Request est une demande de bilan.
type Request struct {
	Profile    *profile.Profile
	Targets    []target.Target
	Reference  orchestrator.Reference
	Lang       string
	ReportLang string
	Overrides  []string // outil.param=valeur
	Parallel   int
	NoPDF      bool
}

// Line est une ligne de la matrice machines × outils.
type Line struct {
	Machine string   `json:"machine"`
	Host    string   `json:"host,omitempty"`
	Local   bool     `json:"local"`
	Cells   []string `json:"cells"` // une par étape : ok, unavailable, not_remote
}

// Confirmation est le contenu de l'écran de confirmation (§ 6) : rien ne
// part sans validation.
type Confirmation struct {
	Profile   string          `json:"profile"`
	Label     suite.Text      `json:"label"`
	Steps     []string        `json:"steps"` // en-têtes de colonnes (outil:profil)
	Matrix    []Line          `json:"matrix"`
	Rights    []Right         `json:"rights"`
	Footprint []Footprint     `json:"footprint"`
	Duration  Duration        `json:"duration"`
	Warnings  []string        `json:"warnings"` // clés confirm.warn.*
	Issues    []profile.Issue `json:"issues"`
	Blocking  []string        `json:"blocking"` // clés confirm.block.*
	Remote    int             `json:"remote"`
	// NeedsReference : bilan distant, la référence d'intervention est obligatoire.
	NeedsReference bool `json:"needs_reference"`
	// NeedsExplicit : confirmation explicite supplémentaire (stress, forensic).
	NeedsExplicit bool `json:"needs_explicit"`
}

// Right est le besoin de droits d'une étape.
type Right struct {
	Tool  string      `json:"tool"`
	Admin suite.Admin `json:"admin"`
}

// Footprint est ce qu'une étape laisse ou génère.
type Footprint struct {
	Tool string     `json:"tool"`
	Text suite.Text `json:"text"`
}

// Duration est l'estimation de durée du bilan, en secondes.
type Duration struct {
	PerMachineMin int `json:"per_machine_min"`
	PerMachineMax int `json:"per_machine_max"`
	TotalMax      int `json:"total_max"`
}

// Prepared est un bilan prêt à confirmer puis exécuter.
type Prepared struct {
	Request      Request
	Profile      *profile.Profile
	Confirmation Confirmation
}

// Prepare valide la demande et construit l'écran de confirmation.
func Prepare(d Deps, r Request) (*Prepared, error) {
	if r.Profile == nil {
		return nil, errors.New("no profile")
	}
	if len(r.Targets) == 0 {
		return nil, &orchestrator.KeyError{Key: "confirm.block.no_target"}
	}
	p := r.Profile
	if len(r.Overrides) > 0 {
		var err error
		if p, err = p.ApplyOverrides(r.Overrides); err != nil {
			return nil, &orchestrator.KeyError{Key: "confirm.block.bad_param", Detail: err.Error()}
		}
	}
	remote := target.Remote(r.Targets)
	c := Confirmation{Profile: p.ID, Label: p.Label, Remote: remote, NeedsReference: remote > 0,
		NeedsExplicit: p.Confirm || (p.Forensic && remote > 0)}
	c.Issues = p.Validate(d.Catalog, remote > 0)
	if d.Catalog.Manifest == nil {
		// Aucun outil : archive « console seule », exe lancé depuis le zip…
		c.Blocking = append(c.Blocking, "confirm.block.no_tools:"+d.Catalog.Dir)
	}
	if p.Targets.Exact > 0 && len(r.Targets) != p.Targets.Exact {
		c.Blocking = append(c.Blocking, fmt.Sprintf("confirm.block.exact:%d", p.Targets.Exact))
	}
	if p.Targets.Max > 0 && len(r.Targets) > p.Targets.Max {
		c.Blocking = append(c.Blocking, fmt.Sprintf("confirm.block.max:%d", p.Targets.Max))
	}
	if remote > 0 && p.LocalOnly {
		c.Blocking = append(c.Blocking, "confirm.block.local_only")
	}
	if remote > 0 && !p.LocalOnly && !p.Remote && !edition.Current().Remote {
		// Casse et Établi : diagnostic local par défaut (§ 5).
		c.Blocking = append(c.Blocking, "confirm.block.remote_disabled")
	}
	if remote > 0 && d.Remote == nil {
		c.Blocking = append(c.Blocking, "confirm.block.no_remote")
	}
	if remote > 0 && !r.Reference.Complete() {
		c.Blocking = append(c.Blocking, "confirm.block.reference")
	}
	for _, s := range p.Steps {
		c.Steps = append(c.Steps, s.Tool+":"+s.Profile)
		m := d.Catalog.ToolManifest(s.Tool)
		var tp *suite.Profile
		if m != nil {
			tp = m.Profile(s.Profile)
		}
		if tp != nil {
			c.Rights = append(c.Rights, Right{Tool: s.Tool, Admin: tp.Admin})
			if !tp.Footprint.IsZero() {
				c.Footprint = append(c.Footprint, Footprint{Tool: s.Tool, Text: tp.Footprint})
			}
		}
	}
	for _, t := range r.Targets {
		ln := Line{Machine: t.Name, Host: t.Host, Local: t.Local}
		for i, s := range p.Steps {
			cell := "ok"
			for _, is := range c.Issues {
				if is.Step == i && is.Blocking {
					cell = "unavailable"
					if is.Key == "profile.issue.not_remote" {
						cell = "not_remote"
					}
				}
			}
			if s.Scope == profile.ScopeConsole {
				cell = "console"
			} else if cell == "not_remote" && t.Local {
				cell = "ok"
			}
			ln.Cells = append(ln.Cells, cell)
		}
		c.Matrix = append(c.Matrix, ln)
	}
	c.Duration = Duration{PerMachineMin: p.Duration.Min, PerMachineMax: p.Duration.Max}
	par := r.Parallel
	if par <= 0 {
		par = d.Config.Parallel
	}
	waves := (len(r.Targets) + par - 1) / par
	c.Duration.TotalMax = waves * p.Duration.Max
	if remote > 0 {
		c.Warnings = append(c.Warnings, "confirm.warn.remote")
		for _, s := range p.Steps {
			switch s.Tool {
			case "arpent":
				c.Warnings = append(c.Warnings, "confirm.warn.arpent_traffic")
			case "scelle":
				c.Warnings = append(c.Warnings, "confirm.warn.scelle_footprint")
			case "tamis":
				c.Warnings = append(c.Warnings, "confirm.warn.tamis")
			case "cadastre":
				c.Warnings = append(c.Warnings, "confirm.warn.cadastre_summary")
			}
		}
		c.Warnings = append(c.Warnings, "confirm.warn.unsigned")
	}
	if p.Confirm {
		c.Warnings = append(c.Warnings, "confirm.warn.stress")
	}
	if len(d.Config.ScelleRecipients) == 0 {
		for _, s := range p.Steps {
			if s.Tool == "scelle" {
				c.Warnings = append(c.Warnings, "confirm.warn.scelle_key")
			}
		}
	}
	return &Prepared{Request: r, Profile: p, Confirmation: c}, nil
}

// Blocked indique si le bilan ne peut pas partir (raisons dans Confirmation).
func (p *Prepared) Blocked() bool {
	if len(p.Confirmation.Blocking) > 0 {
		return true
	}
	// Au moins une étape exécutable sur au moins une machine.
	for _, ln := range p.Confirmation.Matrix {
		for _, c := range ln.Cells {
			if c == "ok" || c == "console" {
				return false
			}
		}
	}
	return true
}

// Outcome est le résultat d'un bilan exécuté.
type Outcome struct {
	Plan        *orchestrator.Plan `json:"plan"`
	Dir         string             `json:"dir"`
	Interrupted bool               `json:"interrupted"`
	ExitCode    int                `json:"exit_code"`
	Started     time.Time          `json:"started"`
	Ended       time.Time          `json:"ended"`
	Version     string             `json:"version"`
	Config      *config.Config     `json:"-"`
	Errors      []string           `json:"errors,omitempty"`
	// Files sont les fichiers produits par les hooks de fin (synthèse, PDF…).
	Files []string `json:"files,omitempty"`
}

// DossierDir renvoie le dossier d'intervention :
// dossiers/<client>/<site>/<AAAA-MM-JJ_HHMM>_<profil>/ (suffixe si déjà pris).
func DossierDir(root string, ref orchestrator.Reference, profileID string, t time.Time) string {
	client := orchestrator.SafeName(strings.TrimSpace(ref.Client))
	if strings.TrimSpace(ref.Client) == "" {
		client = "sans-client"
	}
	site := orchestrator.SafeName(strings.TrimSpace(ref.Site))
	if strings.TrimSpace(ref.Site) == "" {
		site = "sans-site"
	}
	base := filepath.Join(root, client, site, t.Local().Format("2006-01-02_1504")+"_"+profileID)
	dir := base
	for i := 2; ; i++ {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return dir
		}
		dir = fmt.Sprintf("%s_%d", base, i)
	}
}

// Execute crée le dossier, exécute le bilan, puis les hooks de fin.
// orch est préparé par l'appelant (événements, journal) ; Execute le complète.
func (p *Prepared) Execute(ctx context.Context, d Deps, orch *orchestrator.Orchestrator, runID string) (*Outcome, error) {
	if p.Blocked() {
		return nil, &orchestrator.KeyError{Key: "confirm.block.blocked", Detail: strings.Join(p.Confirmation.Blocking, ", ")}
	}
	start := time.Now().UTC()
	dir := DossierDir(d.Layout.Dossiers(), p.Request.Reference, p.Profile.ID, start)
	if err := os.MkdirAll(filepath.Join(dir, "annexes"), 0o755); err != nil {
		return nil, err
	}
	targets := p.Request.Targets
	pl, err := orchestrator.NewPlan(p.Profile, targets, dir, runID)
	if err != nil {
		return nil, err
	}
	pl.Reference = p.Request.Reference
	pl.Lang, pl.ReportLang = p.Request.Lang, p.Request.ReportLang
	if pl.ReportLang == "" {
		pl.ReportLang = pl.Lang
	}
	pl.ScelleRecipients = d.Config.ScelleRecipients
	out := &Outcome{Plan: pl, Dir: dir, Started: start, Version: d.Version, Config: d.Config}
	// Clé Scellé de l'intervention si aucun destinataire n'est configuré.
	if len(pl.ScelleRecipients) == 0 && usesTool(p.Profile, "scelle") {
		rec, err := InterventionKey(filepath.Join(dir, "annexes"))
		if err != nil {
			return nil, err
		}
		pl.ScelleRecipients = []string{rec}
	}
	if p.Request.Parallel > 0 {
		orch.Parallel = p.Request.Parallel
	}
	orch.Local, orch.Remote = d.Local, d.Remote
	// config.yaml commun répercuté dans la configuration de chaque outil
	// exécuté localement (technicien, langues, émetteur).
	for _, st := range p.Profile.Steps {
		_ = sconfig.Propagate(d.Config.Common, d.Layout.Data, d.Layout.ToolData(st.Tool))
	}
	// Journal des actions chaîné : dossier et geometre-data/journal.
	tech := p.Request.Reference.Technician
	if tech == "" {
		tech = d.Config.Technician
	}
	logger, err := audit.Open(filepath.Join(dir, "annexes", "journal.jsonl"), d.Layout.Journal(), tech, runID)
	if err != nil {
		return nil, err
	}
	orch.Audit = logger.Func()
	if s, ok := d.Remote.(AuditSetter); ok {
		s.SetAudit(orch.Audit)
	}
	var names []string
	for _, t := range targets {
		names = append(names, t.Name+"="+firstNonEmpty(t.Host, "local"))
	}
	c := p.Confirmation
	logger.Log("confirm", nil, nil, "accepted", map[string]string{"profile": p.Profile.ID, "targets": strings.Join(names, ", "),
		"client": p.Request.Reference.Client, "site": p.Request.Reference.Site, "ticket": p.Request.Reference.Ticket,
		"steps": strings.Join(c.Steps, " → "), "warnings": strings.Join(c.Warnings, ", "), "console_version": d.Version})
	out.Interrupted = orch.Run(ctx, pl)
	out.Ended = time.Now().UTC()
	out.ExitCode = pl.ExitCode(out.Interrupted)
	logger.Log("run_end", nil, nil, string(pl.Worst()), map[string]string{"interrupted": fmt.Sprint(out.Interrupted), "exit": fmt.Sprint(out.ExitCode)})
	logger.Close()
	for _, f := range d.Finish {
		if err := f(context.Background(), out); err != nil {
			out.Errors = append(out.Errors, err.Error())
		}
	}
	sort.Strings(out.Files)
	return out, nil
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

func usesTool(p *profile.Profile, tool string) bool {
	for _, s := range p.Steps {
		if s.Tool == tool {
			return true
		}
	}
	return false
}

// IssueText rend un problème de profil lisible, avec l'état et la raison de
// l'outil dans le catalogue (ex. « aplomb : étape grisée — absent : fichier
// absent du dossier outils »).
func IssueText(tr *i18n.Translator, is profile.Issue) string {
	detail := is.Detail
	if is.Key == "profile.issue.tool_unavailable" {
		detail = tr.T("catalog.state." + firstNonEmpty(is.State, "missing"))
		if is.Reason != "" {
			detail += " : " + tr.T(is.Reason, "detail", is.Detail)
		} else if is.State == "" || is.State == "missing" {
			detail += " : " + tr.T("catalog.reason.not_found")
		}
	}
	return tr.T(is.Key, "tool", is.Tool, "detail", detail)
}

// BlockingText rend un blocage (« clé:valeur »).
func BlockingText(tr *i18n.Translator, b string) string {
	k, n, _ := strings.Cut(b, ":")
	return tr.T(k, "n", n)
}
