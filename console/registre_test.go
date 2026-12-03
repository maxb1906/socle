package console

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/console/internal/testkit"
)

// Bilan réel (outils de test) puis registre, tendances, remise et référentiel.
func TestRegistreAndReferentielCommands(t *testing.T) {
	tools, data := testkit.Suite(t), t.TempDir()
	c := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		code := run(context.Background(), append([]string{"--lang", "fr", "--data", data, "--tools", tools}, args...), strings.NewReader(""), &out, &errb)
		return code, out.String() + errb.String()
	}
	for i := 0; i < 2; i++ {
		if code, out := c("run", "--profile", "bilan-poste", "--target", "local", "--yes", "--no-pdf", "--client", "ACME", "--site", "Siège"); code != 2 {
			t.Fatalf("run %d : %d\n%s", i, code, out)
		}
	}
	code, out := c("registre", "--client", "acme")
	if code != 0 || strings.Count(out, "  bilan-poste  ") != 2 || !strings.Contains(out, "ACME") {
		t.Fatalf("registre : %d\n%s", code, out)
	}
	html := filepath.Join(t.TempDir(), "t.html")
	if code, out := c("registre", "tendances", "--client", "ACME", "--html", html); code != 0 {
		t.Fatalf("tendances : %d\n%s", code, out)
	}
	if b, _ := os.ReadFile(html); !strings.Contains(string(b), "Constats persistants") {
		t.Errorf("page de tendances :\n%s", b)
	}
	list := dossierList(t, data)
	code, out = c("registre", "remise", list[0])
	if code != 0 || !strings.Contains(out, "remise_") {
		t.Fatalf("remise : %d\n%s", code, out)
	}
	code, out = c("referentiel", "--niveau", "basic")
	if code != 0 || !strings.Contains(out, "CyberFundamentals") || !strings.Contains(out, "Basic") {
		t.Fatalf("referentiel : %d\n%s", code, out)
	}
	if code, _ := c("referentiel", "--niveau", "maximal"); code != 7 {
		t.Errorf("niveau inconnu : %d", code)
	}
}
