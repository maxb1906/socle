package gui

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/bilan"
	"github.com/maxb1906/socle/v2/console/internal/config"
	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/paths"
	"github.com/maxb1906/socle/v2/console/internal/target"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
)

type fakeShell struct {
	mu     sync.Mutex
	events map[string]int
	done   chan struct{}
	opened []string
}

func (f *fakeShell) Emit(ev string, data any) {
	f.mu.Lock()
	f.events[ev]++
	f.mu.Unlock()
	if ev == EventDone {
		close(f.done)
	}
}
func (f *fakeShell) Open(p string) error                       { f.opened = append(f.opened, p); return nil }
func (f *fakeShell) ChooseFile(string, string) (string, error) { return "", nil }
func (f *fakeShell) SaveFile(string, string) (string, error)   { return "", nil }

func newApp(t *testing.T) (*App, *fakeShell) {
	layout := paths.Resolve(t.TempDir(), testkit.Suite(t))
	env := Env{Layout: layout, Version: "test", Finish: func(cfg *config.Config, pdf bool) []func(context.Context, *bilan.Outcome) error {
		return []func(context.Context, *bilan.Outcome) error{func(ctx context.Context, o *bilan.Outcome) error {
			_, _, err := dossier.Write(dossier.Input{Plan: o.Plan, Started: o.Started, Ended: o.Ended, Version: "test"}, o.Plan.ReportLang)
			return err
		}}
	}}
	a := New(env, "fr")
	sh := &fakeShell{events: map[string]int{}, done: make(chan struct{})}
	a.SetShell(sh)
	return a, sh
}

func TestGUIFlow(t *testing.T) {
	a, sh := newApp(t)
	if in := a.Init(); in.Version != "test" || in.Lang != "fr" || in.RemoteSupported {
		t.Fatalf("%+v", in)
	}
	if s := a.Strings("en"); s["syn.verdict"] != "Overall verdict" {
		t.Error("catalogue")
	}
	a.Strings("fr")
	// L'Accueil charge les outils sans vérification forcée : le bilan doit
	// rester possible sans passer par l'écran Outils.
	if tv := a.Tools(false); !tv.Rows[0].Usable || tv.Rows[0].Manifest == nil {
		t.Fatalf("Tools(false) : %+v", tv.Rows[0])
	}
	tv := a.Tools(true)
	if len(tv.Rows) != 9 || !tv.Rows[0].Usable {
		t.Fatalf("outils : %+v", tv.Rows)
	}
	if ps := a.Profiles(); len(ps) != 6 || len(ps[0].Issues) != 0 {
		t.Fatalf("profils : %d %+v", len(ps), ps[0].Issues)
	}
	ts, err := a.ParseTargets("local\n# commentaire\n")
	if err != nil || len(ts) != 1 || !ts[0].Local {
		t.Fatal(ts, err)
	}
	req := Request{Profile: "bilan-poste", Targets: ts, Reference: orchestrator.Reference{Client: "ACME"}, NoPDF: true}
	prep, err := a.Prepare(req)
	if err != nil || prep.Blocked || len(prep.Confirmation.Matrix) != 1 {
		t.Fatalf("%v %+v", err, prep)
	}
	// Distant sans exécution distante : bloqué.
	if p, _ := a.Prepare(Request{Profile: "bilan-poste", Targets: []target.Target{{Name: "PC", Host: "pc"}}}); !p.Blocked {
		t.Error("distant non bloqué")
	}
	// Matériel : confirmation explicite exigée.
	if _, err := a.Start(Request{Profile: "materiel", Targets: ts}, false); err == nil {
		t.Error("stress sans confirmation explicite")
	}
	if _, err := a.Start(req, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sh.done:
	case <-time.After(time.Minute):
		t.Fatal("bilan non terminé")
	}
	// Second bilan, d'un autre type, sans relancer la fenêtre.
	sh.done = make(chan struct{})
	if _, err := a.Start(Request{Profile: "bilan-reseau", Targets: ts, NoPDF: true}, false); err != nil {
		t.Fatalf("second bilan : %v", err)
	}
	select {
	case <-sh.done:
	case <-time.After(time.Minute):
		t.Fatal("second bilan non terminé")
	}
	st := a.Status()
	if st.Running || st.Err != "" || st.ExitCode != 2 || st.ID == "" {
		t.Fatalf("%+v", st)
	}
	if sh.events[EventRun] < 10 {
		t.Errorf("évènements : %v", sh.events)
	}
	if ds := a.Dossiers(); len(ds) != 2 {
		t.Fatalf("dossiers : %d", len(ds))
	}
	v, err := a.OpenDossier(st.ID)
	if err != nil || len(v.Synthesis) < 100 || v.Ticket == "" {
		t.Fatalf("%v", err)
	}
	if err := a.OpenInDossier(st.ID, "../../etc"); err == nil {
		t.Error("chemin hors dossier accepté")
	}
	_ = a.OpenInDossier(st.ID, "synthese.html")
	if len(sh.opened) != 1 || filepath.Base(sh.opened[0]) != "synthese.html" {
		t.Error(sh.opened)
	}
	// Configuration.
	c := a.GetConfig()
	c.Technician, c.Issuer.Color = "Max", "#zzz"
	if err := a.SaveConfig(*c); err == nil {
		t.Error("couleur invalide acceptée")
	}
	c.Issuer.Color = "#123456"
	if err := a.SaveConfig(*c); err != nil || a.GetConfig().Technician != "Max" {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.env.Layout.Config()); err != nil {
		t.Error(err)
	}
	// Groupes et imports.
	r, err := a.ImportFile("arpent", "../../testdata/imports/arpent-site.json", "")
	if err != nil || len(r.Targets) != 3 {
		t.Fatal(err)
	}
	if err := a.SaveGroup(target.Group{Name: "W", Client: "ACME", Targets: r.Targets}); err != nil {
		t.Fatal(err)
	}
	if gs, _ := a.Groups(); len(gs) != 1 {
		t.Error("groupes")
	}
}
