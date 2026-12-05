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

// cli exécute geometre avec un dossier de données et des outils de test.
func cli(t *testing.T, tools string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	full := append([]string{"--lang", "fr", "--data", t.TempDir(), "--tools", tools}, args...)
	code := run(context.Background(), full, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionHelpAndUsage(t *testing.T) {
	if c, out, _ := cli(t, t.TempDir(), "version"); c != 0 || !strings.Contains(out, "geometre") {
		t.Fatalf("version %d %q", c, out)
	}
	if c, _, _ := cli(t, t.TempDir(), "inconnue"); c != 7 { // contrat v2 : mauvaise utilisation
		t.Errorf("commande inconnue : %d", c)
	}
	var out, errb bytes.Buffer
	if c := run(context.Background(), []string{"--lang", "es", "version"}, nil, &out, &errb); c != 7 {
		t.Errorf("langue inconnue : %d", c)
	}
}

func TestToolsVerify(t *testing.T) {
	dir := testkit.Suite(t)
	c, out, errs := cli(t, dir, "tools", "--verify")
	if c != 0 {
		t.Fatalf("tools --verify : %d\n%s\n%s", c, out, errs)
	}
	for _, want := range []string{"aplomb", "rodage", "trousseau", "prêt"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q absent :\n%s", want, out)
		}
	}
	// Sans manifeste : code 2.
	if c, _, _ := cli(t, t.TempDir(), "tools"); c != 2 {
		t.Errorf("sans manifeste : %d", c)
	}
}

func TestRunBilanPosteLocal(t *testing.T) {
	dir := testkit.Suite(t)
	c, out, errs := cli(t, dir, "run", "--profile", "bilan-poste", "--target", "local", "--yes", "--no-pdf")
	if c != 2 {
		t.Fatalf("code %d (attendu 2 : Aplomb critique)\n%s\n%s", c, out, errs)
	}
	for _, want := range []string{"aplomb", "releve", "cadastre", "rodage", "jalon", "Dossier d'intervention"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q absent du résumé :\n%s", want, out)
		}
	}
	if !strings.Contains(errs, "Confirmation") || !strings.Contains(errs, "SMBv1") {
		t.Errorf("confirmation / événements :\n%s", errs)
	}
}

func TestRunRefusals(t *testing.T) {
	dir := testkit.Suite(t)
	// Distant sans référence ni runner distant : refusé (code 3).
	if c, _, errs := cli(t, dir, "run", "--profile", "bilan-poste", "--target", "PC-01", "--yes"); c != 3 || !strings.Contains(errs, "référence") {
		t.Errorf("distant : %d\n%s", c, errs)
	}
	// Comparaison : exactement deux cibles.
	if c, _, _ := cli(t, dir, "run", "--profile", "comparaison", "--target", "local", "--yes"); c != 3 {
		t.Errorf("comparaison : %d", c)
	}
	// Réponse négative à la confirmation.
	if c, _, _ := cli(t, dir, "run", "--profile", "bilan-poste"); c != 6 { // refusé
		t.Errorf("sans confirmation : %d", c)
	}
	if c, _, _ := cli(t, dir, "run", "--profile", "inconnu", "--yes"); c != 7 {
		t.Errorf("profil inconnu : %d", c)
	}
}

func TestRunRemoteSimulated(t *testing.T) {
	dir := testkit.Suite(t)
	t.Setenv("GEOMETRE_PS_SHELL", testkit.FakePS(t))
	c, out, errs := cli(t, dir, "run", "--profile", "bilan-poste", "--target", "pc-01,unreachable", "--yes", "--no-pdf",
		"--client", "ACME", "--ticket", "T-7", "--technician", "Max")
	if c != 3 {
		// unreachable : erreur (préflight) ⇒ pire statut « error » ⇒ code 3.
		t.Fatalf("code %d\n%s\n%s", c, out, errs)
	}
	if !strings.Contains(out, "PC-01") || !strings.Contains(out, "WinRM n'est pas activé") {
		t.Errorf("résumé :\n%s", out)
	}
	if c, out, _ := cli(t, dir, "preflight", "--target", "pc-01,denied"); c != 2 || !strings.Contains(out, "Accès refusé") || !strings.Contains(out, "prête") {
		t.Errorf("preflight %d :\n%s", c, out)
	}
}

func TestTargetsImportAndGroup(t *testing.T) {
	dir := testkit.Suite(t)
	data := t.TempDir()
	run1 := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		c := run(context.Background(), append([]string{"--lang", "fr", "--data", data, "--tools", dir}, args...), strings.NewReader(""), &out, &errb)
		return c, out.String() + errb.String()
	}
	if c, out := run1("targets", "import", "arpent", "testdata/imports/arpent-site.json", "--save", "Windows", "--client", "ACME"); c != 0 || !strings.Contains(out, "3 cibles") {
		t.Fatalf("%d %s", c, out)
	}
	if c, out := run1("targets"); c != 0 || !strings.Contains(out, "ACME Siège") {
		t.Fatalf("%d %s", c, out)
	}
	if c, out := run1("targets", "import", "trousseau", "testdata/imports/trousseau-export.json", "--ou", "OU=Postes"); c != 0 || !strings.Contains(out, "2 cible(s)") {
		t.Fatalf("%d %s", c, out)
	}
	// Groupe distant : sans exécution distante possible, refusé (référence fournie).
	if c, out := run1("run", "--profile", "bilan-poste", "--group", "Windows", "--ticket", "T", "--technician", "M", "--yes"); c != 3 || !strings.Contains(out, "PC-ACCUEIL") {
		t.Fatalf("%d %s", c, out)
	}
}

func TestJournalAndVerify(t *testing.T) {
	dir := testkit.Suite(t)
	data := t.TempDir()
	run1 := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		c := run(context.Background(), append([]string{"--lang", "fr", "--data", data, "--tools", dir}, args...), strings.NewReader(""), &out, &errb)
		return c, out.String() + errb.String()
	}
	t.Setenv("GEOMETRE_PS_SHELL", testkit.FakePS(t))
	if c, out := run1("run", "--profile", "incident", "--target", "pc-09", "--client", "ACME", "--site", "Agence", "--ticket", "INC-1", "--technician", "Max", "--yes", "--no-pdf"); c != 2 {
		t.Fatalf("%d %s", c, out)
	}
	list := dossierList(t, data)
	if len(list) != 1 {
		t.Fatalf("dossiers : %v", list)
	}
	j, err := os.ReadFile(filepath.Join(list[0], "annexes", "journal.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"action":"confirm"`, `"action":"push"`, `"action":"step_start"`, `"action":"fetch"`, `"action":"session_close"`, `"action":"run_end"`, "INC-1", "Max"} {
		if !strings.Contains(string(j), want) {
			t.Errorf("journal : %s absent", want)
		}
	}
	// Clé age de l'intervention (aucun destinataire configuré).
	if _, err := os.Stat(filepath.Join(list[0], "annexes", "scelle-identite.agekey")); err != nil {
		t.Error("clé Scellé de l'intervention absente")
	}
	rel, _ := filepath.Rel(filepath.Join(data, "dossiers"), list[0])
	if c, out := run1("dossiers", "verifier", rel); c != 0 || !strings.Contains(out, "intègre") {
		t.Fatalf("vérification : %d %s", c, out)
	}
	// Journal global alimenté.
	if g, _ := filepath.Glob(filepath.Join(data, "journal", "journal-*.jsonl")); len(g) != 1 {
		t.Errorf("journal global : %v", g)
	}
	// Altération détectée.
	_ = os.WriteFile(filepath.Join(list[0], "annexes", "journal.jsonl"), []byte(strings.Replace(string(j), "INC-1", "INC-2", 1)), 0o644)
	if c, _ := run1("dossiers", "verifier", rel); c != 2 {
		t.Errorf("altération non détectée : %d", c)
	}
}

func dossierList(t *testing.T, data string) []string {
	var out []string
	filepath.WalkDir(filepath.Join(data, "dossiers"), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "intervention.json" {
			out = append(out, filepath.Dir(p))
		}
		return nil
	})
	return out
}

// Archive « console seule » (aucun dossier outils) : le blocage explique quoi télécharger.
func TestRunWithoutTools(t *testing.T) {
	c, _, errs := cli(t, t.TempDir(), "run", "--profile", "bilan-poste", "--yes")
	if c != 3 || !strings.Contains(errs, "geometre-suite_") || !strings.Contains(errs, "aplomb : étape grisée — absent : exécutable introuvable") {
		t.Fatalf("%d\n%s", c, errs)
	}
}

// Outil modifié : la raison précise est affichée.
func TestRunModifiedTool(t *testing.T) {
	dir := testkit.Suite(t)
	matches, _ := filepath.Glob(filepath.Join(dir, "*", "releve*"))
	f, _ := os.OpenFile(matches[0], os.O_APPEND|os.O_WRONLY, 0)
	f.Write([]byte("x"))
	f.Close()
	_, _, errs := cli(t, dir, "run", "--profile", "bilan-poste", "--yes", "--no-pdf")
	if !strings.Contains(errs, "releve : étape grisée — MODIFIÉ — refusé : empreinte SHA-256 différente") {
		t.Fatalf("%s", errs)
	}
}
