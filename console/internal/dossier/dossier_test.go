package dossier_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	sconfig "github.com/maxb1906/socle/v2/config"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/runner/local"
	"github.com/maxb1906/socle/v2/console/internal/target"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
	"github.com/maxb1906/socle/v2/suite"
)

// run exécute un bilan avec les outils factices (fixtures result.json).
func run(t *testing.T, id string, targets ...target.Target) *orchestrator.Plan {
	t.Helper()
	dir := testkit.Suite(t)
	cat := catalog.Load(dir)
	cat.GOOS = runtime.GOOS
	cat.Probe(context.Background(), suite.ContractAccepted)
	data := t.TempDir()
	o := &orchestrator.Orchestrator{Catalog: cat, Local: &local.Runner{DataDir: func(tool string) string { return filepath.Join(data, tool) }, WorkDir: filepath.Join(data, "w")}}
	ps, _ := profile.Builtin()
	pl, err := orchestrator.NewPlan(profile.Find(ps, id), targets, t.TempDir(), "run-x")
	if err != nil {
		t.Fatal(err)
	}
	pl.Lang, pl.ReportLang = "fr", "fr"
	pl.Reference = orchestrator.Reference{Client: "ACME", Site: "Siège", Ticket: "T-42", Technician: "Max"}
	o.Run(context.Background(), pl)
	return pl
}

func TestSynthesisFromFixtures(t *testing.T) {
	pl := run(t, "bilan-domaine", target.Local())
	in := dossier.Input{Plan: pl, Started: time.Now().Add(-time.Minute), Ended: time.Now(), Version: "test",
		Common: sconfig.Common{Technician: "Max", Issuer: sconfig.Issuer{Company: "Atelier", Color: "#336699", Legal: "Mentions"}}}
	s, files, err := dossier.Write(in, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 7 { // + annexes/cyfun.json (outils d'audit)
		t.Errorf("%d fichiers", len(files))
	}
	// Correspondance CyFun : Aplomb, Arpent, Trousseau ont une correspondance.
	if s.CyFun == nil || len(s.CyFun.Tools) != 3 || len(s.CyFun.Failed()) == 0 {
		t.Fatalf("CyFun : %+v", s.CyFun)
	}
	if _, err := os.Stat(filepath.Join(pl.Dir, filepath.FromSlash(dossier.FileCyFun))); err != nil {
		t.Error(err)
	}
	again, err := dossier.EvaluateDossier(pl.Dir, s.CyFun.Target)
	if err != nil || strings.Join(again.Tools, ",") != strings.Join(s.CyFun.Tools, ",") ||
		again.Level(s.CyFun.Target) != s.CyFun.Level(s.CyFun.Target) {
		t.Errorf("relecture du dossier : %v %+v", err, again)
	}
	// Trousseau (console) + Aplomb + Arpent : verdict « fail », domaines AD/sécurité/réseau.
	if s.Verdict != "fail" || len(s.Domain) != 1 || s.Domain[0].Tool != "trousseau" {
		t.Fatalf("verdict %s, domaine %+v", s.Verdict, s.Domain)
	}
	if strings.Join(s.Domains, ",") != "securite-windows,reseau,active-directory" {
		t.Errorf("domaines : %v", s.Domains)
	}
	if len(s.Top) != dossier.TopN || s.Top[0].Finding.Severity != "critical" {
		t.Errorf("top : %+v", s.Top)
	}
	for i := 1; i < len(s.Top); i++ {
		if s.Top[i].Finding.Severity.Rank() < s.Top[i-1].Finding.Severity.Rank() {
			t.Fatal("top non trié par sévérité")
		}
	}
	// Feu AD de la machine = statut de Trousseau (exécuté une fois depuis la console).
	if c := s.Rows[0].Cells[2]; c.Status != "fail" {
		t.Errorf("feu AD : %+v", c)
	}
	html, _ := os.ReadFile(filepath.Join(pl.Dir, dossier.FileHTML))
	for _, want := range []string{"Dossier d&#39;intervention", "ACME", "T-42", "Atelier", "--accent:#336699", "Mentions", "machines/", "kerberoasting", "CyberFundamentals", "PR.AC-5"} {
		if !bytes.Contains(html, []byte(want)) {
			t.Errorf("%q absent du HTML", want)
		}
	}
	ticket, _ := os.ReadFile(filepath.Join(pl.Dir, dossier.FileTicket))
	if n := strings.Count(string(ticket), "\n"); n > 10 || n < 3 {
		t.Errorf("ticket : %d lignes\n%s", n, ticket)
	}
	// Synthèse anglaise.
	if b, err := dossier.HTML(s, "en"); err != nil || !bytes.Contains(b, []byte("Overall verdict")) {
		t.Errorf("HTML en : %v", err)
	}
}

func TestHashesAndExport(t *testing.T) {
	pl := run(t, "bilan-poste", target.Local())
	if _, _, err := dossier.Write(dossier.Input{Plan: pl, Started: time.Now(), Ended: time.Now()}, "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := dossier.WriteHashes(pl.Dir); err != nil {
		t.Fatal(err)
	}
	if bad, err := dossier.VerifyHashes(pl.Dir); err != nil || len(bad) != 0 {
		t.Fatalf("%v %v", err, bad)
	}
	_ = os.WriteFile(filepath.Join(pl.Dir, dossier.FileTicket), []byte("modifié"), 0o644)
	if bad, _ := dossier.VerifyHashes(pl.Dir); len(bad) != 1 || bad[0] != "ticket.txt" {
		t.Errorf("altération : %v", bad)
	}
	// Export chiffré age, puis déchiffrement.
	id, _ := age.GenerateX25519Identity()
	dst := filepath.Join(t.TempDir(), "d.zip.age")
	if err := dossier.Export(pl.Dir, dst, []string{id.Recipient().String()}, ""); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(dst)
	defer f.Close()
	r, err := age.Decrypt(f, id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) < 10 {
		t.Fatalf("zip : %v %d", err, len(zr.File))
	}
	if err := dossier.Export(pl.Dir, filepath.Join(t.TempDir(), "x.zip"), nil, "court"); err == nil {
		t.Error("phrase de passe trop courte acceptée")
	}
	if list := dossier.List(filepath.Dir(pl.Dir)); len(list) != 1 {
		t.Errorf("liste : %d", len(list))
	}
}
