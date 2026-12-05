package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/cli/page"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// NewBundle charge les chaînes communes des outils à commandes puis les
// catalogues de l'outil (chacun avec fr.json, en.json et nl.json).
func NewBundle(sources ...fs.FS) *i18n.Bundle {
	return i18n.MustNew(append([]fs.FS{page.CommonLocales()}, sources...)...)
}

// SuiteProfile est un profil de l'interface machine (suite info/run) associé
// à une commande de l'outil.
type SuiteProfile struct {
	suite.Profile
	Command string // commande exécutée (doit produire un dossier --out)
	// Args construit les arguments positionnels et options de la commande
	// depuis les paramètres du profil (ex. "--apply" si apply=true).
	Args func(req *suite.Request) []string
}

// SuiteSpec décrit l'interface machine d'un outil à commandes.
type SuiteSpec struct {
	Domain   string
	Scope    suite.Scope
	Profiles []SuiteProfile
}

type suiteTool struct{ t *Tool }

// SuiteTool renvoie l'outil sous la forme attendue par suite.Main.
func SuiteTool(t *Tool) suite.Tool { return suiteTool{t} }

// Catalog publie le catalogue des constats de l'outil (vide : non fourni).
func (s suiteTool) Catalog() []suite.CatalogEntry { return s.t.Catalog }

func (s suiteTool) Manifest() suite.Manifest {
	m := suite.Manifest{Tool: s.t.Name, Version: s.t.Version, Outputs: []string{"html", "md", "json"}}
	if s.t.Suite != nil {
		m.Domain, m.Scope = s.t.Suite.Domain, s.t.Suite.Scope
		for _, p := range s.t.Suite.Profiles {
			m.Profiles = append(m.Profiles, p.Profile)
		}
	}
	m.Langs = optionalLangs(s.t.Bundle)
	return m
}

// optionalLangs : langues facultatives dont l'outil a un catalogue.
func optionalLangs(b *i18n.Bundle) []string {
	if b == nil {
		return nil
	}
	var out []string
	for _, l := range suite.OptionalLanguages {
		if b.HasLang(l) {
			out = append(out, l)
		}
	}
	return out
}

func (s suiteTool) Run(ctx context.Context, req *suite.Request, em *suite.Emitter) (*suite.Result, error) {
	t := s.t
	if t.Suite == nil {
		return nil, errors.New("no suite profile")
	}
	var p *SuiteProfile
	for i := range t.Suite.Profiles {
		if t.Suite.Profiles[i].ID == req.Profile {
			p = &t.Suite.Profiles[i]
		}
	}
	if p == nil {
		return nil, fmt.Errorf("profile %q", req.Profile)
	}
	cmd := t.find(p.Command)
	if cmd == nil || !cmd.Output {
		return nil, fmt.Errorf("command %q", p.Command)
	}
	var args []string
	if p.Args != nil {
		args = p.Args(req)
	}
	opts, err := t.parse(cmd, args, req.ReportLang)
	if err != nil {
		return nil, err
	}
	opts.Out, opts.Quiet, opts.Lang, opts.Data = req.Out, true, req.ReportLang, req.Data
	od, err := CreateOutDir(req.Out)
	if err != nil {
		return nil, err
	}
	prev := t.OnProgress
	t.OnProgress = func(pct int, label string) {
		em.Progress(pct)
		if prev != nil {
			prev(pct, label)
		}
	}
	defer func() { t.OnProgress = prev }()
	c := &Context{Context: ctx, Tool: t, Cmd: cmd, Opts: opts, Lang: opts.Lang, Out: od, Host: winutil.Host(),
		Started: time.Now(), Stdout: io.Discard, Stderr: io.Discard, RunID: req.RunID, DataDir: req.Data}
	em.Phase(cmd.Name, p.Label)
	oc, runErr := safeRun(cmd, c)
	if runErr != nil {
		if oc == nil {
			oc = &Outcome{}
		}
		switch {
		case ctx.Err() != nil:
			oc.Status = suite.StatusPartial
		case errors.Is(runErr, suite.ErrDenied):
			return nil, runErr
		default:
			oc.Status = suite.StatusError
		}
		msg := strings.SplitN(runErr.Error(), "\n", 2)[0]
		oc.Gaps = append(oc.Gaps, suite.Gap{Reason: "error", Impact: suite.T3(msg, msg, msg)})
		em.Log(suite.LevelError, runErr.Error())
	}
	if oc.Status == "" {
		oc.Status = suite.StatusOK
	}
	res, err := t.writeOutputs(c, oc, ExitCode(oc.Status, oc.Reboot))
	if err != nil {
		return nil, err
	}
	for i, f := range res.Findings {
		if i >= 5 {
			break
		}
		em.Finding(f)
	}
	// suite.Main recalcule les empreintes et réécrit result.json.
	res.Artifacts = nil
	return res, nil
}
