package console

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/planifie"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
)

func TestPlanifierAndPlannedRun(t *testing.T) {
	var calls []string
	schtasks = func(args ...string) (string, error) { calls = append(calls, strings.Join(args, " ")); return "", nil }
	defer func() { schtasks = planifie.Schtasks }()
	tools, data := testkit.Suite(t), t.TempDir()
	c := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		code := run(context.Background(), append([]string{"--lang", "fr", "--data", data, "--tools", tools}, args...), strings.NewReader(""), &out, &errb)
		return code, out.String() + errb.String()
	}
	until := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	if code, out := c("planifier", "creer", "--profil", "bilan-poste", "--jusqu-au", until, "--garder", "1", "--client", "ACME", "--oui", "suivi"); code != 0 {
		t.Fatalf("creer : %d\n%s", code, out)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], `/Create /TN \Geometre\suivi /XML`) {
		t.Fatalf("schtasks : %q", calls)
	}
	if code, out := c("planifier", "creer", "--profil", "materiel", "--jusqu-au", until, "--oui", "stress"); code != 7 {
		t.Fatalf("profil stress accepté : %d\n%s", code, out)
	}
	if code, out := c("planifier"); code != 0 || !strings.Contains(out, "suivi") {
		t.Fatalf("lister : %d\n%s", code, out)
	}
	// Deux exécutions planifiées : marquées, rotation à 1 dossier.
	for i := 0; i < 2; i++ {
		if code, out := c("run", "--profile", "bilan-poste", "--target", "local", "--planifie", "suivi", "--client", "ACME"); code != 2 {
			t.Fatalf("run planifié : %d\n%s", code, out)
		}
	}
	l := dossier.List(data + "/dossiers")
	if len(l) != 1 || l[0].Intervention.Planned != "suivi" {
		t.Fatalf("dossiers : %+v", l)
	}
	if code, out := c("planifier", "supprimer", "suivi"); code != 0 {
		t.Fatalf("supprimer : %d\n%s", code, out)
	}
	if code, _ := c("planifier", "supprimer", "suivi"); code != 7 {
		t.Error("suppression d'une planification inconnue acceptée")
	}
}
