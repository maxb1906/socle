package remote_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/runner/local"
	"github.com/maxb1906/socle/v2/console/internal/runner/remote"
	"github.com/maxb1906/socle/v2/console/internal/target"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
	"github.com/maxb1906/socle/v2/suite"
)

func setup(t *testing.T, keep bool) (*orchestrator.Orchestrator, string) {
	t.Helper()
	dir := testkit.Suite(t)
	cat := catalog.Load(dir)
	cat.GOOS = runtime.GOOS
	cat.Probe(context.Background(), suite.ContractAccepted)
	data := t.TempDir()
	remoteRoot := filepath.Join(t.TempDir(), "ProgramData", "Geometre")
	r := &remote.Runner{Opt: remote.Options{Shell: []string{testkit.FakePS(t)}, WorkDir: filepath.Join(data, "w"), RemoteRoot: remoteRoot,
		RunID: "run-r", Keep: keep, ConsoleHost: "CONSOLE", ConsoleUser: "ACME\\max"}}
	o := &orchestrator.Orchestrator{Catalog: cat, Remote: r,
		Local: &local.Runner{DataDir: func(tool string) string { return filepath.Join(data, tool) }, WorkDir: filepath.Join(data, "w")}}
	return o, remoteRoot
}

func plan(t *testing.T, id string, hosts ...string) *orchestrator.Plan {
	ps, _ := profile.Builtin()
	var ts []target.Target
	for _, h := range hosts {
		x, err := target.Parse(h, target.SourceManual)
		if err != nil {
			t.Fatal(err)
		}
		ts = append(ts, x...)
	}
	pl, err := orchestrator.NewPlan(profile.Find(ps, id), ts, t.TempDir(), "run-r")
	if err != nil {
		t.Fatal(err)
	}
	pl.Lang, pl.ReportLang = "fr", "fr"
	pl.Reference = orchestrator.Reference{Client: "ACME", Ticket: "T-1", Technician: "Max"}
	return pl
}

func TestRemoteBilanPoste(t *testing.T) {
	o, root := setup(t, false)
	pl := plan(t, "bilan-poste", "pc-01", "unreachable", "denied")
	if o.Run(context.Background(), pl) {
		t.Fatal("interrompu")
	}
	ok := pl.Machines[0]
	if ok.Preflight == nil || ok.Arch != runtime.GOARCH || ok.OS == "" {
		t.Fatalf("préflight : %+v", ok)
	}
	for _, j := range ok.Jobs {
		if j.Result == nil || j.Err != "" || j.Arch == "" {
			t.Errorf("%s : %s %s %s", j.Key, j.Status, j.Err, j.ErrDetail)
		}
		if _, err := os.Stat(filepath.Join(j.OutDir, "rapport.html")); err != nil {
			t.Errorf("%s : rapport non rapatrié", j.Key)
		}
	}
	if m := pl.Machines[1]; m.Err != "preflight.port.closed" || m.Status != suite.StatusError {
		t.Errorf("unreachable : %s %s", m.Err, m.Status)
	}
	if m := pl.Machines[2]; m.Err != "preflight.auth.denied" {
		t.Errorf("denied : %s", m.Err)
	}
	// Dossier de travail distant nettoyé.
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("dossier distant non nettoyé : %v", entries)
	}
}

func TestRemoteScelleFootprintAndKeep(t *testing.T) {
	o, root := setup(t, true)
	pl := plan(t, "incident", "pc-02")
	pl.ScelleRecipients = []string{"age1example"}
	o.Run(context.Background(), pl)
	for _, j := range pl.Machines[0].Jobs {
		if j.Err != "" {
			t.Logf("%s : %s %s", j.Key, j.Err, j.ErrDetail)
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "run-run-r", "params", "scelle.json"))
	if err != nil {
		t.Fatalf("--keep-remote : %v", err)
	}
	var p map[string]any
	_ = json.Unmarshal(b, &p)
	fp, _ := p["console_footprint"].([]any)
	if len(fp) != 3 || p["case"] != "T-1" || p["operator"] != "Max" {
		t.Errorf("paramètres Scellé : %s", b)
	}
	if rec, _ := p["recipients"].([]any); len(rec) != 1 {
		t.Errorf("destinataires : %v", p["recipients"])
	}
}

func TestRemoteCancelCleansUp(t *testing.T) {
	o, root := setup(t, false)
	pl := plan(t, "bilan-poste", "pc-03")
	p, _ := pl.Profile.ApplyOverrides([]string{"releve.sleep=60s"})
	pl.Profile = p
	pl, _ = orchestrator.NewPlan(p, []target.Target{{Name: "PC-03", Host: "pc-03"}}, t.TempDir(), "run-r")
	pl.Lang, pl.ReportLang = "fr", "fr"
	go func() { time.Sleep(3 * time.Second); o.Cancel("PC-03") }()
	start := time.Now()
	if !o.Run(context.Background(), pl) {
		t.Error("annulation non signalée")
	}
	if time.Since(start) > 40*time.Second {
		t.Errorf("annulation trop lente : %s", time.Since(start))
	}
	jobs := pl.Machines[0].Jobs
	if jobs[0].Status != "fail" || jobs[1].Status != suite.StatusPartial {
		t.Errorf("aplomb %s, releve %s/%s", jobs[0].Status, jobs[1].Status, jobs[1].Err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("dossier distant non nettoyé après annulation : %v", entries)
	}
}
