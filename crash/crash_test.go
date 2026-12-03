package crash

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSanitizeArgs(t *testing.T) {
	got := SanitizeArgs([]string{"redact", "C:\\Clients\\Dupont.pdf", "--password=secret", "--preset", "rrn", "-o", "x.pdf"})
	want := "redact … --password --preset … -o …"
	if strings.Join(got, " ") != want {
		t.Fatalf("SanitizeArgs = %q, want %q", strings.Join(got, " "), want)
	}
	for _, a := range got {
		if strings.Contains(a, "secret") || strings.Contains(a, "Dupont") {
			t.Fatal("donnée conservée")
		}
	}
}

func TestRecoverWritesReport(t *testing.T) {
	dir := t.TempDir()
	code := -1
	var stderr bytes.Buffer
	func() {
		defer Recover("outil", "1.2.3", []string{"run", "C:\\secret"}, dir, &stderr, func(c int) { code = c })
		var p *Report
		_ = p.Tool // panique : pointeur nil
	}()
	if code != 3 {
		t.Fatalf("code = %d", code)
	}
	l := List(dir)
	if len(l) != 1 {
		t.Fatalf("rapports : %v", l)
	}
	b, _ := os.ReadFile(l[0])
	txt := string(b)
	for _, want := range []string{"outil 1.2.3", "nil pointer", "run …", "crash_test.go"} {
		if !strings.Contains(txt, want) {
			t.Errorf("%q absent :\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "secret") {
		t.Error("argument conservé")
	}
	var r Report
	jb, _ := os.ReadFile(strings.TrimSuffix(l[0], ".txt") + ".json")
	if err := json.Unmarshal(jb, &r); err != nil || r.Tool != "outil" || r.Fatal {
		t.Fatalf("json : %v %+v", err, r)
	}
	if !strings.Contains(stderr.String(), l[0]) {
		t.Errorf("stderr : %s", stderr.String())
	}
	dst := t.TempDir()
	if got, err := Collect(dir, dst, time.Time{}); err != nil || len(got) != 2 {
		t.Fatalf("Collect : %v %v", got, err)
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < Keep+5; i++ {
		if _, err := New("o", "1", nil, "x", nil).Write(dir); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(List(dir)); n != Keep {
		t.Fatalf("%d rapports, want %d", n, Keep)
	}
}

// Sous-processus : panique non récupérée après Install → captée par
// SetCrashOutput, convertie en rapport par Salvage à l'exécution suivante.
func TestFatalSalvaged(t *testing.T) {
	if d := os.Getenv("CRASH_HELPER_DIR"); d != "" {
		Install("outil", "9.9", nil, d)
		panic("boum fatal")
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestFatalSalvaged") //nolint:gosec // G204 : binaire de test
	cmd.Env = append(os.Environ(), "CRASH_HELPER_DIR="+dir)
	if err := cmd.Run(); err == nil {
		t.Fatal("le sous-processus aurait dû planter")
	}
	left, _ := filepath.Glob(filepath.Join(dir, "en-cours-*.txt"))
	if len(left) != 1 {
		t.Fatalf("sortie fatale : %v", left)
	}
	got := Salvage("outil", "9.9", dir)
	if len(got) != 1 {
		t.Fatalf("Salvage : %v", got)
	}
	b, _ := os.ReadFile(got[0])
	if !strings.Contains(string(b), "boum fatal") || !strings.Contains(string(b), "erreur fatale") {
		t.Fatalf("rapport :\n%s", b)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "en-cours-*.txt")); len(left) != 0 {
		t.Fatal("en-cours non supprimé")
	}
	// Sortie normale : rien ne reste.
	done := Install("outil", "9.9", nil, dir)
	done()
	if left, _ := filepath.Glob(filepath.Join(dir, "en-cours-*.txt")); len(left) != 0 {
		t.Fatal("en-cours laissé après sortie normale")
	}
}
