package console

import (
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
	"github.com/maxb1906/socle/v2/suite"
)

// Une édition sans distant (Casse, Établi) : nom, dossier de données,
// commande propre, entrées hors bilan, distant bloqué sauf profil « remote ».
func TestEditionLocalOnly(t *testing.T) {
	ed := &edition.Edition{ID: "casse", Name: "Casse", Dir: "Casse", Kind: suite.T3("Dépannage", "Probleemoplossing", "Troubleshooting"),
		Tools: []string{"aplomb", "releve"}, Version: "9.9.9",
		Profiles: fstest.MapFS{
			"local.yaml":   {Data: []byte("id: local\nlabel: {fr: Local, en: Local}\nsteps:\n  - {tool: aplomb, profile: rapide}\n")},
			"distant.yaml": {Data: []byte("id: distant\nremote: true\nlabel: {fr: Distant, en: Remote}\nsteps:\n  - {tool: aplomb, profile: rapide}\n")},
		},
		Launchers: []edition.Launcher{{ID: "feuillet", Tool: "feuillet", Section: "bureautique", Label: suite.T3("Feuillet", "Feuillet", "Feuillet")}},
		Commands: []edition.Command{{Name: "bonjour", Help: suite.T3("salut", "hallo", "hello"), Run: func(_ []string, _ io.Reader, w, _ io.Writer) int {
			_, _ = w.Write([]byte("bonjour\n"))
			return 0
		}}},
	}
	Setup(ed)
	defer func() { edition.Set(nil); version = "dev" }()
	dir := testkit.Suite(t)
	if c, out, _ := cli(t, dir, "version"); c != 0 || !strings.Contains(out, "casse 9.9.9") {
		t.Fatalf("version %d %q", c, out)
	}
	if c, out, _ := cli(t, dir, "help"); c != 0 || !strings.Contains(out, "Casse") || strings.Contains(out, "Géomètre") || !strings.Contains(out, "bonjour") {
		t.Fatalf("aide %d %q", c, out)
	}
	if c, out, _ := cli(t, dir, "bonjour"); c != 0 || out != "bonjour\n" {
		t.Fatalf("commande d'édition %d %q", c, out)
	}
	if c, out, _ := cli(t, dir, "launch"); c != 0 || !strings.Contains(out, "feuillet") {
		t.Fatalf("launch %d %q", c, out)
	}
	if c, _, _ := cli(t, dir, "launch", "inconnu"); c != 7 {
		t.Fatalf("launch inconnu %d", c)
	}
	if c, _, errs := cli(t, dir, "run", "--profile", "local", "--target", "PC-01", "--yes"); c == 0 || !strings.Contains(errs, "distant est désactivé") {
		t.Fatalf("distant non bloqué : %d\n%s", c, errs)
	}
	if _, _, errs := cli(t, dir, "run", "--profile", "distant", "--target", "PC-01", "--yes"); strings.Contains(errs, "distant est désactivé") {
		t.Fatalf("profil remote: true bloqué :\n%s", errs)
	}
}
