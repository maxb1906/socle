// Package gui est la fenêtre de Géomètre (Wails + WebView2). Les méthodes
// exportées d'App sont appelées par le frontend (frontend/src) ; elles
// réutilisent les mêmes paquets que la ligne de commande (bilan, catalogue,
// dossier, cibles). Tout ce qui dépend de Windows passe par Shell, ce qui
// permet de tester App sous Linux. Seul run_windows.go importe Wails.
package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/bilan"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/config"
	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/i18n"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/paths"
	"github.com/maxb1906/socle/v2/console/internal/procutil"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/runner/local"
	"github.com/maxb1906/socle/v2/console/internal/target"
)

// Évènements émis vers le frontend.
const (
	EventRun   = "run:event"
	EventDone  = "run:done"
	EventReady = "gui:ready"
)

// Shell regroupe ce qui dépend du système et de la fenêtre.
type Shell interface {
	Emit(event string, data any)
	Open(path string) error
	ChooseFile(title, pattern string) (string, error)
	SaveFile(title, name string) (string, error)
}

// Env est fourni par la commande (mêmes réglages que la CLI).
type Env struct {
	Layout  paths.Layout
	Version string
	// NewRemote crée le runner distant d'un bilan (nil : distant impossible).
	NewRemote func(runID string, ntlm, keep bool, user, pass string) orchestrator.Runner
	// Finish renvoie les étapes de fin (synthèse, PDF, empreintes).
	Finish func(cfg *config.Config, pdf bool) []func(context.Context, *bilan.Outcome) error
	// RemoteSupported : l'exécution distante est possible depuis cette machine.
	RemoteSupported bool
}

// App est l'objet lié au frontend.
type App struct {
	env   Env
	shell Shell
	lang  string

	mu      sync.Mutex
	cfg     *config.Config
	cat     *catalog.Catalog
	running *run
}

type run struct {
	orch    *orchestrator.Orchestrator
	plan    *orchestrator.Plan
	cancel  context.CancelFunc
	outcome *bilan.Outcome
	err     string
}

// New crée l'application.
func New(env Env, lang string) *App {
	a := &App{env: env, lang: i18n.Norm(lang)}
	if a.lang == "" {
		a.lang = i18n.Detect()
	}
	a.cfg, _ = config.Load(env.Layout.Config())
	_ = profile.Install(env.Layout.Profiles())
	return a
}

// SetShell branche la fenêtre.
func (a *App) SetShell(s Shell) { a.shell = s }

func (a *App) emit(ev string, data any) {
	if a.shell != nil {
		a.shell.Emit(ev, data)
	}
}

// ---- Démarrage, langue, configuration ----

// Init est ce dont l'interface a besoin au démarrage.
type Init struct {
	Version         string   `json:"version"`
	Lang            string   `json:"lang"`
	Langs           []string `json:"langs"`
	DataDir         string   `json:"data_dir"`
	ToolsDir        string   `json:"tools_dir"`
	DataFallback    bool     `json:"data_fallback"`
	RemoteSupported bool     `json:"remote_supported"`
	Host            string   `json:"host"`
	Running         bool     `json:"running"`
	// Édition de la console (Géomètre, Casse, Établi).
	App           string     `json:"app"`
	AppName       string     `json:"app_name"`
	Kind          suite.Text `json:"kind"`
	Subtitle      suite.Text `json:"subtitle"`
	Accent        string     `json:"accent"`
	RemoteDefault bool       `json:"remote_default"`
}

// Init renvoie l'état de départ.
func (a *App) Init() Init {
	h, _ := os.Hostname()
	a.mu.Lock()
	busy := a.running != nil && a.running.outcome == nil && a.running.err == ""
	a.mu.Unlock()
	return Init{Version: a.env.Version, Lang: a.lang, Langs: i18n.Default().Languages(), DataDir: a.env.Layout.Data, ToolsDir: a.env.Layout.Tools,
		DataFallback: a.env.Layout.Fallback, RemoteSupported: a.env.RemoteSupported, Host: strings.ToUpper(h), Running: busy,
		App: ed().ID, AppName: ed().Name, Kind: ed().Kind, Subtitle: ed().Subtitle, Accent: ed().Accent, RemoteDefault: ed().Remote}
}

func ed() *edition.Edition { return edition.Current() }

// LauncherView est une entrée « hors bilan » (Feuillet, interventions guidées…).
type LauncherView struct {
	edition.Launcher
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// Launchers renvoie les entrées hors bilan de l'édition et leur disponibilité.
func (a *App) Launchers() []LauncherView {
	var out []LauncherView
	for _, l := range ed().Launchers {
		v := LauncherView{Launcher: l, Available: true}
		if l.Tool != "" {
			if _, err := a.catalog().Usable(l.Tool, catalog.LocalArch()); err != nil {
				v.Available, v.Reason = false, err.Error()
			}
		}
		out = append(out, v)
	}
	return out
}

// Launch ouvre une entrée hors bilan : l'interface de l'outil (exe de
// outils/ vérifié), ou la console elle-même avec les arguments donnés.
func (a *App) Launch(id string) error {
	for _, l := range ed().Launchers {
		if l.ID != id {
			continue
		}
		if l.Tool == "" {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			return exec.Command(exe, l.Args...).Start()
		}
		return a.openTool(l.Tool, l.Args...)
	}
	return fmt.Errorf("%s: unknown launcher", id)
}

// Strings renvoie le catalogue de traductions d'une langue.
func (a *App) Strings(lang string) map[string]string {
	l := i18n.Norm(lang)
	if l == "" {
		l = a.lang
	}
	a.lang = l
	return i18n.Default().Catalog(l)
}

// GetConfig renvoie la configuration.
func (a *App) GetConfig() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := *a.cfg
	return &c
}

// SaveConfig valide et enregistre la configuration.
func (a *App) SaveConfig(c config.Config) error {
	if c.Issuer.Color != "" && !validColor(c.Issuer.Color) {
		return errors.New(i18n.T(a.lang).T("gui.err.color"))
	}
	c.Defaults()
	if err := config.Save(a.env.Layout.Config(), &c); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = &c
	a.mu.Unlock()
	return nil
}

func validColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

// ChooseLogo copie une image choisie dans geometre-data et renvoie son nom.
func (a *App) ChooseLogo() (string, error) {
	if a.shell == nil {
		return "", nil
	}
	p, err := a.shell.ChooseFile(i18n.T(a.lang).T("gui.choose_logo"), "*.png;*.jpg;*.jpeg;*.svg")
	if err != nil || p == "" {
		return "", err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if len(b) > dossier.MaxLogo {
		return "", errors.New(i18n.T(a.lang).T("gui.err.logo_size"))
	}
	name := "logo" + strings.ToLower(filepath.Ext(p))
	return name, os.WriteFile(filepath.Join(a.env.Layout.Data, name), b, 0o644) //nolint:gosec // G703 : logo copié dans le dossier de données de la console
}

// ---- Outils ----

// ToolRow est une ligne de l'écran Outils.
type ToolRow struct {
	Tool     string            `json:"tool"`
	Name     string            `json:"name"`
	Domain   string            `json:"domain"`
	Statuses []*catalog.Status `json:"statuses"`
	Manifest *suite.Manifest   `json:"manifest,omitempty"`
	Present  bool              `json:"present"`
	Usable   bool              `json:"usable"`
	Reasons  []string          `json:"reasons,omitempty"`
	Own      bool              `json:"own"`   // outil de la suite de l'édition
	Suite    string            `json:"suite"` // suite d'appartenance
}

// Tools renvoie l'état de la suite ; verify exécute « suite info ».
type ToolsView struct {
	Dir         string    `json:"dir"`
	Suite       string    `json:"suite"`
	ManifestErr string    `json:"manifest_error,omitempty"`
	Rows        []ToolRow `json:"rows"`
}

// Tools charge le catalogue (et le sonde si verify).
//
// Le catalogue gardé en cache est toujours sondé (« suite info ») : un
// catalogue non sondé n'a pas les manifestes des outils et grisait toutes les
// étapes des bilans. verify force une nouvelle vérification ; sinon le
// catalogue déjà sondé est réutilisé.
func (a *App) Tools(verify bool) ToolsView {
	a.mu.Lock()
	c := a.cat
	a.mu.Unlock()
	if verify || c == nil {
		c = catalog.Load(a.env.Layout.Tools)
		c.Probe(context.Background(), a.cfg.AcceptsContract)
		a.mu.Lock()
		a.cat = c
		a.mu.Unlock()
	}
	tr := i18n.T(a.lang)
	v := ToolsView{Dir: c.Dir, ManifestErr: c.ManifestErr}
	if c.Manifest != nil {
		v.Suite = c.Manifest.Suite
	}
	for _, k := range catalog.Known() {
		row := ToolRow{Tool: k.ID, Name: k.Name, Domain: k.Domain, Manifest: c.ToolManifest(k.ID)}
		for _, st := range c.Status {
			if st.Tool != k.ID {
				continue
			}
			row.Present = true
			row.Statuses = append(row.Statuses, st)
			if st.State.Usable() {
				row.Usable = true
			}
			if st.Reason != "" {
				row.Reasons = append(row.Reasons, st.Arch+" : "+tr.T(st.Reason, "detail", st.Detail))
			}
		}
		// Outils d'une autre suite : affichés seulement s'ils sont présents.
		row.Own = catalog.Own(k.ID)
		row.Suite = k.Suite
		if row.Own || row.Present {
			v.Rows = append(v.Rows, row)
		}
	}
	return v
}

func (a *App) catalog() *catalog.Catalog {
	a.mu.Lock()
	c := a.cat
	a.mu.Unlock()
	if c == nil {
		a.Tools(false)
		a.mu.Lock()
		c = a.cat
		a.mu.Unlock()
	}
	return c
}

// OpenTool lance l'interface native d'un outil (raccourci « ouvrir Aplomb »).
func (a *App) OpenTool(tool string) error { return a.openTool(tool) }

func (a *App) openTool(tool string, args ...string) error {
	st, err := a.catalog().Usable(tool, catalog.LocalArch())
	if err != nil {
		return err
	}
	if st.Entry != nil {
		if err := catalog.VerifyFile(st.Path, st.Entry); err != nil {
			return err
		}
	}
	// Interface native, lancée comme par un double-clic (sans argument).
	exe := st.Path
	if tool == "rodage" {
		// rodage-cli est la version ligne de commande : l'interface est rodage.exe à côté.
		exe = filepath.Join(filepath.Dir(st.Path), "rodage.exe")
		if _, err := os.Stat(exe); err != nil {
			return err
		}
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(st.Path)
	return cmd.Start()
}

// ---- Profils et cibles ----

// Profiles renvoie les bilans, validés contre le catalogue.
type ProfileView struct {
	*profile.Profile
	Issues []profile.Issue `json:"issues"`
}

// Profiles renvoie les bilans disponibles.
func (a *App) Profiles() []ProfileView {
	ps, _ := profile.Load(a.env.Layout.Profiles())
	c := a.catalog()
	var out []ProfileView
	for _, p := range ps {
		out = append(out, ProfileView{Profile: p, Issues: p.Validate(c, false)})
	}
	return out
}

// ParseTargets lit une saisie (une cible par ligne, ou séparées par des virgules).
func (a *App) ParseTargets(text string) ([]target.Target, error) {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if i := strings.IndexByte(l, '#'); i >= 0 {
			l = l[:i]
		}
		lines = append(lines, l)
	}
	return target.ParseList(lines, target.SourceManual)
}

// LocalTarget renvoie la machine courante.
func (a *App) LocalTarget() target.Target { return target.Local() }

// Groups renvoie les groupes de cibles enregistrés.
func (a *App) Groups() ([]target.Group, error) { return target.LoadGroups(a.env.Layout.Targets()) }

// SaveGroup enregistre un groupe de cibles.
func (a *App) SaveGroup(g target.Group) error { return target.SaveGroup(a.env.Layout.Targets(), g) }

// DeleteGroup supprime un groupe de cibles.
func (a *App) DeleteGroup(g target.Group) error { return target.DeleteGroup(a.env.Layout.Targets(), g) }

// Import importe des cibles depuis un export Arpent ou Trousseau (fichier choisi).
type ImportResult struct {
	Targets []target.Target `json:"targets"`
	Site    string          `json:"site,omitempty"`
	File    string          `json:"file,omitempty"`
}

// Import ouvre un export Arpent ou Trousseau ; ou filtre l'OU (Trousseau).
func (a *App) Import(kind, ou string) (*ImportResult, error) {
	if a.shell == nil {
		return nil, errors.New("no window")
	}
	p, err := a.shell.ChooseFile(i18n.T(a.lang).T("gui.import."+kind), "*.json")
	if err != nil || p == "" {
		return nil, err
	}
	return a.ImportFile(kind, p, ou)
}

// ImportFile importe un fichier donné.
func (a *App) ImportFile(kind, path, ou string) (*ImportResult, error) {
	r := &ImportResult{File: path}
	var err error
	switch kind {
	case "arpent":
		r.Targets, r.Site, err = target.ImportArpent(path)
	case "trousseau":
		r.Targets, err = target.ImportTrousseau(path, ou)
	default:
		err = fmt.Errorf("unknown import %q", kind)
	}
	return r, err
}

// ---- Bilan ----

// Request est une demande de bilan venue de la fenêtre.
type Request struct {
	Profile    string                 `json:"profile"`
	Targets    []target.Target        `json:"targets"`
	Reference  orchestrator.Reference `json:"reference"`
	ReportLang string                 `json:"report_lang"`
	Overrides  []string               `json:"overrides"`
	Parallel   int                    `json:"parallel"`
	NoPDF      bool                   `json:"no_pdf"`
	NTLM       bool                   `json:"ntlm"`
	KeepRemote bool                   `json:"keep_remote"`
	// User / Password : compte explicite, gardé en mémoire le temps du bilan.
	User     string `json:"user"`
	Password string `json:"password"`
}

// Prepared est l'écran de confirmation.
type Prepared struct {
	Confirmation bilan.Confirmation `json:"confirmation"`
	Blocked      bool               `json:"blocked"`
	// Texts : avertissements, blocages et problèmes déjà traduits.
	Texts []string `json:"texts"`
}

func (a *App) deps(r Request, runID string) bilan.Deps {
	c := a.catalog()
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	d := bilan.Deps{Layout: a.env.Layout, Config: cfg, Catalog: c, Version: a.env.Version,
		Local: &local.Runner{DataDir: a.env.Layout.ToolData, WorkDir: a.env.Layout.Work()}}
	if a.env.NewRemote != nil && target.Remote(r.Targets) > 0 {
		d.Remote = a.env.NewRemote(runID, r.NTLM || cfg.NTLM, r.KeepRemote, r.User, r.Password)
	}
	if a.env.Finish != nil {
		d.Finish = a.env.Finish(cfg, !r.NoPDF)
	}
	return d
}

func (a *App) prepare(r Request, runID string) (*bilan.Prepared, bilan.Deps, error) {
	ps, _ := profile.Load(a.env.Layout.Profiles())
	p := profile.Find(ps, r.Profile)
	if p == nil {
		return nil, bilan.Deps{}, errors.New(i18n.T(a.lang).T("run.unknown_profile", "profile", r.Profile))
	}
	d := a.deps(r, runID)
	rl := r.ReportLang
	if rl == "" {
		rl = d.Config.ReportLang
	}
	if rl == "" {
		rl = a.lang
	}
	prep, err := bilan.Prepare(d, bilan.Request{Profile: p, Targets: r.Targets, Reference: r.Reference, Lang: a.lang, ReportLang: rl,
		Overrides: r.Overrides, Parallel: r.Parallel, NoPDF: r.NoPDF})
	if err != nil {
		var ke *orchestrator.KeyError
		if errors.As(err, &ke) {
			return nil, d, errors.New(i18n.T(a.lang).T(ke.Key, "detail", ke.Detail))
		}
		return nil, d, err
	}
	return prep, d, nil
}

// Prepare construit l'écran de confirmation (rien n'est exécuté).
func (a *App) Prepare(r Request) (*Prepared, error) {
	prep, _, err := a.prepare(r, "preview")
	if err != nil {
		return nil, err
	}
	tr := i18n.T(a.lang)
	out := &Prepared{Confirmation: prep.Confirmation, Blocked: prep.Blocked()}
	for _, is := range prep.Confirmation.Issues {
		out.Texts = append(out.Texts, "! "+bilan.IssueText(tr, is))
	}
	for _, k := range prep.Confirmation.Warnings {
		out.Texts = append(out.Texts, "! "+tr.T(k))
	}
	for _, b := range prep.Confirmation.Blocking {
		out.Texts = append(out.Texts, "✗ "+bilan.BlockingText(tr, b))
	}
	return out, nil
}

// ErrBusy : un bilan est déjà en cours.
var ErrBusy = errors.New("busy")

// Start lance le bilan confirmé ; les évènements arrivent par EventRun, la
// fin par EventDone. explicit : confirmation explicite (stress, forensic).
func (a *App) Start(r Request, explicit bool) (string, error) {
	tr := i18n.T(a.lang)
	a.mu.Lock()
	if a.running != nil && a.running.outcome == nil && a.running.err == "" {
		a.mu.Unlock()
		return "", errors.New(tr.T("gui.err.busy"))
	}
	a.mu.Unlock()
	runID := suite.NewRunID()
	prep, d, err := a.prepare(r, runID)
	if err != nil {
		return "", err
	}
	if prep.Blocked() {
		return "", errors.New(tr.T("confirm.blocked"))
	}
	if prep.Confirmation.NeedsExplicit && !explicit {
		return "", errors.New(tr.T("gui.err.explicit"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	ru := &run{cancel: cancel}
	ru.orch = &orchestrator.Orchestrator{Catalog: d.Catalog, Parallel: d.Config.Parallel, ToolTimeout: d.Config.ToolTimeout.D(),
		Budget: d.Config.Budget.D(), DataDir: a.env.Layout.ToolData, WorkDir: a.env.Layout.Work(),
		Emit: func(e orchestrator.Event) { a.emit(EventRun, eventView(e)) }}
	a.mu.Lock()
	a.running = ru
	a.mu.Unlock()
	go func() {
		defer cancel()
		out, err := prep.Execute(ctx, d, ru.orch, runID)
		a.mu.Lock()
		if err != nil {
			ru.err = err.Error()
			var ke *orchestrator.KeyError
			if errors.As(err, &ke) {
				ru.err = tr.T(ke.Key, "detail", ke.Detail)
			}
		} else {
			ru.outcome, ru.plan = out, out.Plan
		}
		a.mu.Unlock()
		a.emit(EventDone, a.Status())
	}()
	return runID, nil
}

// Cancel annule une machine (son dossier) ou tout le bilan ("").
func (a *App) Cancel(machine string) {
	a.mu.Lock()
	ru := a.running
	a.mu.Unlock()
	if ru == nil {
		return
	}
	ru.orch.Cancel(machine)
}

// RunStatus est l'état du dernier bilan lancé depuis la fenêtre.
type RunStatus struct {
	Running  bool   `json:"running"`
	Err      string `json:"err,omitempty"`
	Dir      string `json:"dir,omitempty"`
	ID       string `json:"id,omitempty"` // identifiant du dossier
	ExitCode int    `json:"exit_code"`
	Verdict  string `json:"verdict,omitempty"`
}

// Status renvoie l'état du bilan en cours ou terminé.
func (a *App) Status() RunStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	ru := a.running
	if ru == nil {
		return RunStatus{}
	}
	s := RunStatus{Running: ru.outcome == nil && ru.err == "", Err: ru.err}
	if ru.outcome != nil {
		s.Dir, s.ExitCode, s.Verdict = ru.outcome.Dir, ru.outcome.ExitCode, string(ru.outcome.Plan.Worst())
		if ru.outcome.Interrupted {
			s.Verdict = string(suite.StatusPartial)
		}
		if rel, err := filepath.Rel(a.env.Layout.Dossiers(), ru.outcome.Dir); err == nil {
			s.ID = filepath.ToSlash(rel)
		}
	}
	return s
}

// Preflight vérifie des cibles distantes.
type PreflightResult struct {
	Machine   string                  `json:"machine"`
	Host      string                  `json:"host"`
	OK        bool                    `json:"ok"`
	Preflight *orchestrator.Preflight `json:"preflight,omitempty"`
	Texts     []string                `json:"texts"`
}

// Preflighter est implémenté par le runner distant.
type Preflighter interface {
	Preflight(ctx context.Context, m *orchestrator.Machine) (*orchestrator.Preflight, error)
}

// Preflight vérifie les cibles distantes (aucune copie, aucune exécution).
func (a *App) Preflight(targets []target.Target, ntlm bool, user, pass string) ([]PreflightResult, error) {
	if a.env.NewRemote == nil {
		return nil, errors.New(i18n.T(a.lang).T("confirm.block.no_remote"))
	}
	r, ok := a.env.NewRemote("preflight-"+suite.NewRunID(), ntlm || a.cfg.NTLM, false, user, pass).(Preflighter)
	if !ok {
		return nil, errors.New("preflight unsupported")
	}
	tr := i18n.T(a.lang)
	var out []PreflightResult
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, a.cfg.Parallel)
	for _, t := range targets {
		if t.Local {
			continue
		}
		wg.Add(1)
		go func(t target.Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m := &orchestrator.Machine{Target: t, Dir: orchestrator.SafeName(t.Name)}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			pre, err := r.Preflight(ctx, m)
			res := PreflightResult{Machine: m.Dir, Host: t.Host, Preflight: pre, OK: err == nil}
			if pre != nil {
				for _, c := range pre.Checks {
					mark := "✓"
					if !c.OK {
						mark = "✗"
					} else if c.Warn {
						mark = "!"
					}
					res.Texts = append(res.Texts, mark+" "+tr.T(c.Key, "detail", c.Detail))
				}
			} else if err != nil {
				var ke *orchestrator.KeyError
				if errors.As(err, &ke) {
					res.Texts = append(res.Texts, "✗ "+tr.T(ke.Key, "detail", ke.Detail))
				} else {
					res.Texts = append(res.Texts, "✗ "+err.Error())
				}
			}
			mu.Lock()
			out = append(out, res)
			mu.Unlock()
		}(t)
	}
	wg.Wait()
	return out, nil
}

// ---- Dossiers ----

// Dossiers renvoie l'historique des interventions.
func (a *App) Dossiers() []dossier.Entry { return dossier.List(a.env.Layout.Dossiers()) }

// DossierView est un dossier rouvert : sa synthèse.
type DossierView struct {
	ID        string          `json:"id"`
	Dir       string          `json:"dir"`
	Synthesis json.RawMessage `json:"synthesis"`
	HasPDF    bool            `json:"has_pdf"`
	Ticket    string          `json:"ticket"`
}

// OpenDossier rouvre un dossier (synthese.json).
func (a *App) OpenDossier(id string) (*DossierView, error) {
	e := dossier.Find(a.env.Layout.Dossiers(), id)
	if e == nil {
		return nil, errors.New(i18n.T(a.lang).T("dossiers.not_found", "id", id))
	}
	b, err := os.ReadFile(filepath.Join(e.Dir, dossier.FileJSON))
	if err != nil {
		return nil, err
	}
	t, _ := os.ReadFile(filepath.Join(e.Dir, dossier.FileTicket))
	_, perr := os.Stat(filepath.Join(e.Dir, dossier.FilePDF))
	return &DossierView{ID: e.ID, Dir: e.Dir, Synthesis: b, HasPDF: perr == nil, Ticket: string(t)}, nil
}

// OpenInDossier ouvre un fichier d'un dossier (chemin relatif, jamais en dehors).
func (a *App) OpenInDossier(id, rel string) error {
	e := dossier.Find(a.env.Layout.Dossiers(), id)
	if e == nil || !suite.SafeRelPath(rel) && rel != "" {
		return errors.New("invalid path")
	}
	p := e.Dir
	if rel != "" {
		p = filepath.Join(e.Dir, filepath.FromSlash(rel))
	}
	if a.shell == nil {
		return nil
	}
	return a.shell.Open(p)
}

// Export exporte un dossier en zip (chiffré age si recipients ou passphrase).
func (a *App) Export(id string, recipients []string, passphrase string) (string, error) {
	e := dossier.Find(a.env.Layout.Dossiers(), id)
	if e == nil {
		return "", errors.New(i18n.T(a.lang).T("dossiers.not_found", "id", id))
	}
	ext := ".zip"
	if len(recipients) > 0 || passphrase != "" {
		ext += ".age"
	}
	dst := e.Dir + ext
	if a.shell != nil {
		p, err := a.shell.SaveFile(i18n.T(a.lang).T("gui.export_title"), filepath.Base(dst))
		if err != nil {
			return "", err
		}
		if p == "" {
			return "", nil
		}
		dst = p
	}
	return dst, dossier.Export(e.Dir, dst, recipients, passphrase)
}

// VerifyDossier revérifie les empreintes d'un dossier.
func (a *App) VerifyDossier(id string) ([]string, error) {
	e := dossier.Find(a.env.Layout.Dossiers(), id)
	if e == nil {
		return nil, errors.New(i18n.T(a.lang).T("dossiers.not_found", "id", id))
	}
	return dossier.VerifyHashes(e.Dir)
}

// OpenDataDir ouvre le dossier de données.
func (a *App) OpenDataDir(sub string) error {
	p := a.env.Layout.Data
	switch sub {
	case "profils":
		p = a.env.Layout.Profiles()
	case "dossiers":
		p = a.env.Layout.Dossiers()
	case "outils":
		p = a.env.Layout.Tools
	}
	_ = os.MkdirAll(p, 0o755)
	if a.shell == nil {
		return procutil.Open(p)
	}
	return a.shell.Open(p)
}

// ---- Évènements ----

// JobView est l'état d'une étape transmis au frontend (copie, sans course).
type JobView struct {
	Machine  string       `json:"machine"`
	Key      string       `json:"key"`
	Tool     string       `json:"tool"`
	Profile  string       `json:"profile"`
	State    string       `json:"state"`
	Status   suite.Status `json:"status,omitempty"`
	Progress int          `json:"progress"`
	Findings int          `json:"findings"`
	Err      string       `json:"err,omitempty"`
	Detail   string       `json:"detail,omitempty"`
}

// EventView est un évènement transmis au frontend.
type EventView struct {
	Kind    string       `json:"kind"`
	Machine string       `json:"machine,omitempty"`
	Step    string       `json:"step,omitempty"`
	Tool    string       `json:"tool,omitempty"`
	Status  suite.Status `json:"status,omitempty"`
	Event   *suite.Event `json:"event,omitempty"`
	Job     *JobView     `json:"job,omitempty"`
	Time    time.Time    `json:"ts"`
}

func eventView(e orchestrator.Event) EventView {
	v := EventView{Kind: e.Kind, Machine: e.Machine, Step: e.Step, Tool: e.Tool, Status: e.Status, Event: e.Event, Time: e.Time}
	if j := e.Job; j != nil {
		v.Job = &JobView{Machine: j.Machine, Key: j.Key, Tool: j.Step.Tool, Profile: j.Step.Profile, State: j.State, Status: j.Status,
			Progress: j.Progress, Findings: j.Findings, Err: j.Err, Detail: j.ErrDetail}
	}
	return v
}
