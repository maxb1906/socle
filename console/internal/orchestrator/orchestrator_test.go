package orchestrator_test

import (
	"context"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/runner/local"
	"github.com/maxb1906/socle/v2/console/internal/target"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
	"github.com/maxb1906/socle/v2/suite"
)

func setup(t *testing.T) (*orchestrator.Orchestrator, *[]orchestrator.Event, *sync.Mutex) {
	t.Helper()
	dir := testkit.Suite(t)
	cat := catalog.Load(dir)
	cat.GOOS = runtime.GOOS
	cat.Probe(context.Background(), suite.ContractAccepted)
	data := t.TempDir()
	var mu sync.Mutex
	var evs []orchestrator.Event
	o := &orchestrator.Orchestrator{Catalog: cat,
		Local:   &local.Runner{DataDir: func(tool string) string { return filepath.Join(data, "outils", tool) }, WorkDir: filepath.Join(data, "travail")},
		Emit:    func(e orchestrator.Event) { mu.Lock(); evs = append(evs, e); mu.Unlock() },
		WorkDir: filepath.Join(data, "travail")}
	return o, &evs, &mu
}

func builtin(t *testing.T, id string) *profile.Profile {
	ps, err := profile.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	p := profile.Find(ps, id)
	if p == nil {
		t.Fatalf("profil %s absent", id)
	}
	return p
}

func TestBilanPosteLocal(t *testing.T) {
	o, evs, mu := setup(t)
	p := builtin(t, "bilan-poste")
	if issues := p.Validate(o.Catalog, false); len(issues) > 0 {
		t.Fatalf("validation : %+v", issues)
	}
	pl, err := orchestrator.NewPlan(p, []target.Target{target.Local()}, t.TempDir(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	pl.Lang, pl.ReportLang = "fr", "en"
	if o.Run(context.Background(), pl) {
		t.Fatal("interrompu")
	}
	m := pl.Machines[0]
	if len(m.Jobs) != 5 || m.State != orchestrator.StateDone {
		t.Fatalf("machine : %+v", m)
	}
	for _, j := range m.Jobs {
		if j.Result == nil || j.State != orchestrator.StateDone || j.Err != "" {
			t.Errorf("%s : état %s statut %s err %s %s", j.Key, j.State, j.Status, j.Err, j.ErrDetail)
		}
	}
	if pl.Worst() != suite.StatusFail || pl.ExitCode(false) != 2 {
		t.Errorf("pire statut %s", pl.Worst())
	}
	// Paramètre du profil transmis (cibles Jalon), événements relayés.
	if j := m.Jobs[4]; j.Step.Tool != "jalon" || j.Params["cibles"] == nil {
		t.Errorf("jalon : %+v", j.Params)
	}
	mu.Lock()
	defer mu.Unlock()
	kinds := map[string]int{}
	for _, e := range *evs {
		kinds[e.Kind]++
	}
	if kinds[orchestrator.EvStepEnd] != 5 || kinds[orchestrator.EvTool] < 10 || kinds[orchestrator.EvRunEnd] != 1 {
		t.Errorf("événements : %v", kinds)
	}
}

func TestFailureDoesNotStopAndCancel(t *testing.T) {
	o, _, _ := setup(t)
	p, err := builtin(t, "bilan-poste").ApplyOverrides([]string{"releve.fail=true", "rodage.sleep=30s"})
	if err != nil {
		t.Fatal(err)
	}
	// Les paramètres de test ne sont pas déclarés par l'outil : avertissement seulement.
	pl, _ := orchestrator.NewPlan(p, []target.Target{target.Local()}, t.TempDir(), "run-2")
	pl.Lang, pl.ReportLang = "fr", "fr"
	go func() {
		time.Sleep(2 * time.Second)
		o.Cancel("")
	}()
	interrupted := o.Run(context.Background(), pl)
	jobs := pl.Machines[0].Jobs
	if jobs[1].Status != suite.StatusError || jobs[2].Status != suite.StatusWarn {
		t.Errorf("échec de releve isolé : %s / cadastre %s", jobs[1].Status, jobs[2].Status)
	}
	if !interrupted || jobs[3].Status != suite.StatusPartial || jobs[4].State != orchestrator.StateCancelled {
		t.Errorf("annulation : %v rodage %s/%s jalon %s", interrupted, jobs[3].State, jobs[3].Status, jobs[4].State)
	}
	if pl.ExitCode(interrupted) != 4 {
		t.Error("code 4 attendu")
	}
}

func TestConsoleScopeAndRemoteRefused(t *testing.T) {
	o, _, _ := setup(t)
	p := builtin(t, "bilan-domaine")
	remote := target.Target{Name: "DC01", Host: "dc01.client.local", Source: target.SourceManual}
	pl, _ := orchestrator.NewPlan(p, []target.Target{remote}, t.TempDir(), "run-3")
	pl.Lang, pl.ReportLang = "fr", "fr"
	o.Run(context.Background(), pl)
	if len(pl.Console) != 1 || pl.Console[0].Result == nil || pl.Console[0].Result.Tool != "trousseau" {
		t.Fatalf("trousseau (console) : %+v", pl.Console)
	}
	// Pas de runner distant : la machine est ignorée avec la raison.
	if m := pl.Machines[0]; m.Err != "job.err.no_remote" || m.Status != suite.StatusError {
		t.Errorf("distant : %+v", m)
	}
}

func TestDeadline(t *testing.T) {
	tp := &suite.Profile{DurationS: 300}
	if d := orchestrator.Deadline(tp, map[string]any{"duree": "20s"}, 0); d != 2*time.Minute {
		t.Errorf("%s", d)
	}
	if d := orchestrator.Deadline(tp, nil, 0); d != 11*time.Minute {
		t.Errorf("%s", d)
	}
	if d := orchestrator.Deadline(tp, nil, 5*time.Minute); d != 5*time.Minute {
		t.Errorf("%s", d)
	}
}

func TestToolLang(t *testing.T) {
	if orchestrator.ToolLang("1", "nl") != "en" || orchestrator.ToolLang("2", "nl") != "nl" || orchestrator.ToolLang("1", "fr") != "fr" ||
		orchestrator.ToolLang("2", "de") != "en" || orchestrator.ToolLang("2", "de", "de") != "de" {
		t.Fatal("langue transmise aux outils")
	}
}
