package registre

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/suite"
)

func writeJSON(t *testing.T, p string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// fake crée un dossier d'intervention synthétique avec les constats ids.
func fake(t *testing.T, root, rel string, started time.Time, profile string, verdict suite.Status, ids ...string) {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(rel))
	writeJSON(t, filepath.Join(dir, dossier.FileIntervention), dossier.Intervention{Profile: profile, Started: started, Verdict: verdict,
		Reference: orchestrator.Reference{Client: "ACME", Site: "Siège", Ticket: "T-1"}})
	r := suite.Result{Contract: "2", Tool: "aplomb", Status: verdict}
	for _, id := range ids {
		f := suite.Finding{ID: id, Severity: suite.SevHigh, Title: suite.T("Constat "+id, "Finding "+id)}
		r.Findings = append(r.Findings, f)
		r.Counts.Add(f.Severity)
	}
	writeJSON(t, filepath.Join(dir, "machines", "PC-01", "aplomb", suite.ResultFile), r)
	writeJSON(t, filepath.Join(dir, dossier.FileJSON), map[string]any{"counts": r.Counts})
	_ = os.WriteFile(filepath.Join(dir, dossier.FileHTML), []byte("<html>synthese</html>"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, dossier.FileTicket), []byte("ticket\n"), 0o644)
}

func TestIndexTrendsAndRemise(t *testing.T) {
	root := t.TempDir()
	t0 := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	fake(t, root, "ACME/Siège/2026-10-01_0900_bilan-poste", t0, "bilan-poste", suite.StatusFail, "APL-A", "APL-B")
	fake(t, root, "ACME/Siège/2026-11-01_0900_bilan-poste", t0.AddDate(0, 1, 0), "bilan-poste", suite.StatusWarn, "APL-B", "APL-C")
	fake(t, root, "ACME/Siège/2026-11-02_0900_bilan-reseau", t0.AddDate(0, 1, 1), "bilan-reseau", suite.StatusOK)
	_ = os.MkdirAll(filepath.Join(root, "illisible"), 0o755)

	all, _ := Index(root)
	if len(all) != 3 || all[0].Profile != "bilan-reseau" {
		t.Fatalf("index : %+v", all)
	}
	if got := Filter(all, "acme", "", "bilan-poste"); len(got) != 2 {
		t.Fatalf("filtre : %d", len(got))
	}
	series := Build(Filter(all, "ACME", "Siège", ""))
	if len(series) != 2 {
		t.Fatalf("séries : %d", len(series))
	}
	var poste *Series
	for i := range series {
		if series[i].Profile == "bilan-poste" {
			poste = &series[i]
		}
	}
	tr := poste.Last()
	if tr == nil || len(tr.New) != 1 || tr.New[0].ID != "APL-C" || len(tr.Resolved) != 1 || tr.Resolved[0].ID != "APL-A" ||
		len(tr.Persistent) != 1 || !tr.SameProfile {
		t.Fatalf("tendance : %+v", tr)
	}
	h, err := HTML(series, "nl", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Opgeloste bevindingen", "Finding APL-A", "ACME"} {
		if !strings.Contains(string(h), want) {
			t.Errorf("%q absent du HTML", want)
		}
	}
	if md := Markdown(series, "fr"); !strings.Contains(md, "Constats résolus 1") {
		t.Errorf("Markdown :\n%s", md)
	}
	// Remise du dernier bilan poste, avec la tendance.
	e := Find(all, "2026-11-01_0900_bilan-poste")
	if e == nil {
		t.Fatal("Find")
	}
	zp, err := Remise(*e, poste, t.TempDir(), "fr", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zp)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, n := range []string{"synthese.html", "ticket.txt", "tendances.html", "tendances.json", "SHA256SUMS"} {
		if !names[n] {
			t.Errorf("%s absent de la remise (%v)", n, names)
		}
	}
	// Remise du premier bilan : pas de tendance.
	first := Find(all, "2026-10-01_0900_bilan-poste")
	zp, _ = Remise(*first, poste, t.TempDir(), "fr", time.Now())
	zr2, _ := zip.OpenReader(zp)
	defer zr2.Close()
	for _, f := range zr2.File {
		if f.Name == "tendances.html" {
			t.Error("tendance dans la remise du premier bilan")
		}
	}
}
