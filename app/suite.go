package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/maxb1906/socle/v2/buildinfo"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
	"github.com/maxb1906/socle/v2/suite"
)

// Contract décrit l'interface machine (contrat suite v2) d'un outil :
// « <outil> suite info --json » et « <outil> suite run ». Chaque profil
// exécute une commande CLI de l'outil, en lecture seule, sans interface ni
// question ; le rapport produit est écrit dans --out (report.json,
// report.html, ticket.txt) et rendu en result.json v2.
type Contract struct {
	Domain   string      // domaine du contrat (impression, peripheriques, ecrans…)
	Scope    suite.Scope // portée (machine, reseau…)
	Profiles []Profile
}

// Profile est un profil du manifeste associé à une commande de l'outil.
type Profile struct {
	suite.Profile
	Command string // nom de la commande CLI exécutée
	// Args construit les arguments de la commande depuis la demande (paramètres
	// du profil, dossiers) ; nil : aucun argument.
	Args func(req *suite.Request) []string
	// Run, s'il est donné, remplace la commande : il produit directement le
	// rapport (bilan de l'outil exécuté en bibliothèque).
	Run func(c *Context, req *suite.Request) (*report.Report, error)
}

// Fichiers natifs écrits dans --out par un profil.
const (
	SuiteReportJSON = "report.json"
	SuiteReportHTML = "report.html"
	SuiteTicket     = "ticket.txt"
)

type suiteTool struct{ t *Tool }

// SuiteTool renvoie l'outil sous la forme attendue par suite.Main.
func SuiteTool(t *Tool) suite.Tool { return suiteTool{t} }

func (s suiteTool) Manifest() suite.Manifest {
	m := suite.Manifest{Tool: s.t.ID, Version: buildinfo.Version, Domain: s.t.Contract.Domain, Scope: s.t.Contract.Scope,
		Outputs: []string{"html", "json", "txt"}}
	for _, p := range s.t.Contract.Profiles {
		m.Profiles = append(m.Profiles, p.Profile)
	}
	for _, l := range i18n.Default.Languages() {
		if !suite.ValidLang(l) || l == "fr" || l == "nl" || l == "en" {
			continue
		}
		m.Langs = append(m.Langs, l)
	}
	return m
}

// refuseAll : en mode suite, aucune question n'est posée ; une action en
// écriture est refusée (statut refused, code 6) et journalisée.
type refuseAll struct{}

func (refuseAll) Confirm(context.Context, safety.Summary) (bool, error) { return false, nil }

func (s suiteTool) Run(ctx context.Context, req *suite.Request, em *suite.Emitter) (*suite.Result, error) {
	var p *Profile
	for i := range s.t.Contract.Profiles {
		if s.t.Contract.Profiles[i].ID == req.Profile {
			p = &s.t.Contract.Profiles[i]
		}
	}
	if p == nil {
		return nil, fmt.Errorf("profile %q", req.Profile)
	}
	var cmd *Command
	for i := range s.t.Commands {
		if s.t.Commands[i].Name == p.Command {
			cmd = &s.t.Commands[i]
		}
	}
	if cmd == nil && p.Run == nil {
		return nil, fmt.Errorf("command %q", p.Command)
	}
	DataDir = req.Data
	rec := i18n.NewRecorder()
	l := i18n.Localizer{Lang: req.ReportLang, Bundle: i18n.Default, Rec: rec}
	j := safety.MemoryJournal()
	c := &Context{Context: ctx, L: l, Tool: s.t, Journal: j, Confirm: refuseAll{}, Out: io.Discard, Quiet: true,
		Emit: func(ev string, data any) {
			if ev == "progress" {
				if pct, ok := data.(int); ok {
					em.Progress(pct)
				}
			}
		}}
	var args []string
	if p.Args != nil {
		args = p.Args(req)
	}
	var r *report.Report
	var err error
	if p.Run != nil {
		em.Phase(p.ID, p.Label)
		r, err = p.Run(c, req)
	} else {
		em.Phase(p.Command, p.Label)
		r, err = cmd.Run(c, args)
	}
	if err != nil {
		var ue UsageError
		switch {
		case errors.Is(err, ErrNeedAdmin):
			err = fmt.Errorf("%w: %w", suite.ErrDenied, err)
		case errors.Is(err, safety.ErrRefused):
			err = fmt.Errorf("%w: %w", suite.ErrRefused, err)
		case errors.As(err, &ue):
			err = fmt.Errorf("profile %s: %w", p.ID, err)
		}
		if r == nil {
			return nil, err
		}
		em.Log(suite.LevelWarn, err.Error())
	}
	if r == nil {
		return &suite.Result{Status: suite.StatusOK, Summary: suite.T3("Aucun rapport produit.", "Geen rapport gemaakt.", "No report produced.")}, nil
	}
	c.FinishReport(r)
	if err := r.SaveFiles(filepath.Join(req.Out, SuiteReportJSON), filepath.Join(req.Out, SuiteReportHTML), filepath.Join(req.Out, SuiteTicket)); err != nil {
		return nil, err
	}
	de := slices.Contains(i18n.Default.Languages(), "de")
	tr := func(text string) suite.Text {
		t := suite.Text{}
		t.FR, _ = rec.Translate(i18n.Default, text, "fr")
		t.NL, _ = rec.Translate(i18n.Default, text, "nl")
		t.EN, _ = rec.Translate(i18n.Default, text, "en")
		if de {
			t.DE, _ = rec.Translate(i18n.Default, text, "de")
		}
		return t
	}
	res := r.ToResult(tr)
	for i := range res.Findings {
		if i >= 5 {
			break
		}
		em.Finding(res.Findings[i])
	}
	if err != nil && errors.Is(err, suite.ErrRefused) {
		res.Status = suite.StatusRefused
	}
	return res, nil
}

// runSuite exécute « <outil> suite … » (contrat v2) : jamais d'interface.
func runSuite(t *Tool, args []string) int {
	if t.Contract == nil {
		fmt.Fprintf(os.Stderr, "%s: suite contract not implemented\n", t.ID)
		return suite.ExitUsage
	}
	return suite.Main(args, SuiteTool(t), os.Stdout, os.Stderr)
}
