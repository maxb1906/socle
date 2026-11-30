package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChain(t *testing.T) {
	p := filepath.Join(t.TempDir(), "journal.jsonl")
	j, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"push", "run", "fetch"} {
		if _, err := j.Append(Entry{Action: a, Target: "PC-01"}); err != nil {
			t.Fatal(err)
		}
	}
	j.Close()
	// Reprise : la chaîne continue.
	j, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	e, _ := j.Append(Entry{Action: "cleanup"})
	j.Close()
	if e.Seq != 4 {
		t.Fatalf("seq %d", e.Seq)
	}
	entries, head, err := VerifyFile(p)
	if err != nil || len(entries) != 4 || head == Genesis {
		t.Fatalf("%v %d", err, len(entries))
	}
	// Altération détectée.
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "PC-01", "PC-02", 1)), 0o644)
	if _, _, err := VerifyFile(p); err == nil {
		t.Fatal("tampering not detected")
	}
	if _, err := Open(p); err == nil {
		t.Fatal("Open accepted a broken journal")
	}
	// Ligne supprimée détectée.
	lines := strings.SplitAfter(string(b), "\n")
	_ = os.WriteFile(p, []byte(lines[0]+lines[2]), 0o644)
	if _, _, err := VerifyFile(p); err == nil {
		t.Fatal("removal not detected")
	}
}
