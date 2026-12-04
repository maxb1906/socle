package referentiel

import (
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/suite"
)

func TestDefaultValid(t *testing.T) {
	s, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.Framework.Controls); n != 108 {
		t.Fatalf("%d exigences, want 108 (NIST CSF 1.1)", n)
	}
	for _, tool := range []string{"aplomb", "trousseau", "arpent", "releve", "cadastre"} {
		if s.Mappings[tool] == nil {
			t.Errorf("correspondance %s absente", tool)
		}
	}
	if got := s.ControlsFor("aplomb", "APL-BDE-003"); len(got) != 1 || got[0] != "PR.DS-1" {
		t.Fatalf("ControlsFor(APL-BDE-003) = %v", got)
	}
	for _, l := range Levels {
		if c := s.Framework.Controls; len(c) == 0 {
			t.Fatal(l)
		}
	}
}

func res(status suite.Status, findings ...suite.Finding) *suite.Result {
	r := &suite.Result{Status: status}
	for _, f := range findings {
		r.Findings = append(r.Findings, f)
		r.Counts.Add(f.Severity)
	}
	return r
}

func TestEvaluate(t *testing.T) {
	s, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	bde := suite.Finding{ID: "APL-BDE-001", Severity: suite.SevHigh, Title: suite.T("Disque non chiffré", "Disk not encrypted")}
	runs := []Run{
		{Machine: "PC-01", Tool: "aplomb", Result: res(suite.StatusFail, bde)},
		{Machine: "PC-02", Tool: "aplomb", Result: res(suite.StatusOK)},
		{Machine: "PC-03", Tool: "inconnu", Result: res(suite.StatusOK)},
	}
	c := s.Evaluate(runs, Important)
	st := map[string]Status{}
	for _, r := range c.Controls {
		st[r.Control.ID] = r.Status
	}
	if st["PR.DS-1"] != NonCompliant {
		t.Errorf("PR.DS-1 = %s, want non_conforme", st["PR.DS-1"])
	}
	if st["DE.CM-4"] != Compliant { // Defender sans constat, résultat complet
		t.Errorf("DE.CM-4 = %s, want conforme", st["DE.CM-4"])
	}
	if st["ID.GV-1"] != NotCovered {
		t.Errorf("ID.GV-1 = %s, want non_couvert", st["ID.GV-1"])
	}
	if _, ok := st["ID.SC-4"]; ok {
		t.Error("exigence essential présente au niveau important")
	}
	if len(c.Unmapped) != 1 || c.Unmapped[0] != "inconnu" {
		t.Errorf("Unmapped = %v", c.Unmapped)
	}
	b, i := c.Level(Basic), c.Level(Important)
	if b.Total == 0 || i.Total <= b.Total || i.NonCompliant == 0 || b.Evaluated == 0 {
		t.Errorf("niveaux incohérents : %+v %+v", b, i)
	}
	md := c.Markdown("fr")
	for _, want := range []string{"PR.DS-1", "aplomb:APL-BDE-001", "Correspondance à valider", "non couvertes"} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown sans %q", want)
		}
	}
	if !strings.Contains(c.SummaryLine("nl"), "Dekking") {
		t.Error(c.SummaryLine("nl"))
	}
}

func TestEvaluateTruncatedAndChecks(t *testing.T) {
	s, _ := Default()
	r := res(suite.StatusWarn)
	r.Counts.Medium = 25 // 25 constats, aucun listé : verdict inconnu
	c := s.Evaluate([]Run{{Machine: "PC", Tool: "aplomb", Result: r}}, Basic)
	for _, cr := range c.Controls {
		if cr.Control.ID == "DE.CM-4" && cr.Status != Indeterminate {
			t.Fatalf("DE.CM-4 = %s, want indetermine", cr.Status)
		}
	}
	r.Checks = []suite.Check{{ID: "APL-SYS-011", Status: suite.CheckPass}, {ID: "APL-USB-001", Status: suite.CheckPass}, {ID: "APL-BDE-001", Status: suite.CheckFail}}
	c = s.Evaluate([]Run{{Machine: "PC", Tool: "aplomb", Result: r}}, Important)
	for _, cr := range c.Controls {
		switch cr.Control.ID {
		case "PR.PT-2": // APL-SYS-011 et APL-USB-001, passés
			if cr.Status != Compliant {
				t.Errorf("PR.PT-2 = %s, want conforme (checks)", cr.Status)
			}
		case "PR.DS-1": // APL-BDE-001 en échec
			if cr.Status != NonCompliant {
				t.Errorf("PR.DS-1 = %s, want non_conforme (checks)", cr.Status)
			}
		case "PR.IP-4":
			if cr.Status != NotCovered {
				t.Errorf("PR.IP-4 = %s", cr.Status)
			}
		}
	}
	if c.Level(Basic).KeyTotal == 0 {
		t.Error("aucune mesure clé au niveau basic")
	}
	// Exécution en erreur : rien n'est évalué.
	c = s.Evaluate([]Run{{Machine: "PC", Tool: "aplomb", Result: res(suite.StatusError)}}, Basic)
	if c.Level(Basic).Evaluated != 0 {
		t.Error("résultat en erreur pris en compte")
	}
}

func TestLoadRejectsUnknownControl(t *testing.T) {
	s, _ := Default()
	s.Mappings["x"] = &Mapping{Tool: "x", Rules: []Rule{{Finding: "X-*", Controls: []string{"ZZ.ZZ-9"}}}}
	if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "ZZ.ZZ-9") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseLevel(t *testing.T) {
	if l, ok := ParseLevel("Essentiel"); !ok || l != Essential {
		t.Fatal(l)
	}
	if _, ok := ParseLevel("x"); ok {
		t.Fatal("x accepté")
	}
}
