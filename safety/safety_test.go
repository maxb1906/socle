package safety

import (
	"bufio"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRefusedRunsNothing(t *testing.T) {
	ran := false
	p := New("t", "purge").Add(Action{ID: "a", Description: "purge", Run: func(context.Context) error { ran = true; return nil },
		Simulate: func(context.Context) ([]string, error) { return []string{"job1.spl", "job2.spl"}, nil }})
	j := MemoryJournal()
	res, err := Execute(context.Background(), p, Deny, j)
	if !errors.Is(err, ErrRefused) || ran || res.Accepted {
		t.Fatalf("refus non respecté: %v %v", err, ran)
	}
	if len(res.Summary.Steps[0].Effects) != 2 {
		t.Fatal("simulation absente du récapitulatif")
	}
	ph := phases(j)
	if ph != "simulated,refused" {
		t.Fatalf("journal: %s", ph)
	}
}

func TestSimulateHasNoEffect(t *testing.T) {
	ran := false
	p := New("t", "x").Add(Action{ID: "a", Run: func(context.Context) error { ran = true; return nil }})
	s := p.Simulate(context.Background())
	if ran || len(s.Steps) != 1 || !strings.Contains(s.Text(), "x") {
		t.Fatal("simulation a eu un effet")
	}
}

func TestBackupFailureBlocksRun(t *testing.T) {
	ran := 0
	p := New("t", "x").
		Add(Action{ID: "a", Backup: func(context.Context) ([]string, error) { return nil, errors.New("disque plein") },
			Run: func(context.Context) error { ran++; return nil }}).
		Add(Action{ID: "b", Run: func(context.Context) error { ran++; return nil }})
	yes := ConfirmFunc(func(context.Context, Summary) (bool, error) { return true, nil })
	j := MemoryJournal()
	res, err := Execute(context.Background(), p, yes, j)
	if err == nil || ran != 0 || res.Failed != 1 {
		t.Fatalf("sauvegarde ignorée: ran=%d err=%v", ran, err)
	}
	if phases(j) != "simulated,simulated,confirmed,failed,skipped" {
		t.Fatalf("journal: %s", phases(j))
	}
}

func TestSuccessAndPersistentJournal(t *testing.T) {
	dir := t.TempDir()
	j := OpenJournal(dir, "casse", "presse")
	p := New("presse", "x").Add(Action{ID: "a", Target: "HP",
		Backup: func(context.Context) ([]string, error) { return []string{"/tmp/b"}, nil },
		Run:    func(context.Context) error { return nil }})
	yes := ConfirmFunc(func(context.Context, Summary) (bool, error) { return true, nil })
	res, err := Execute(context.Background(), p, yes, j)
	if err != nil || res.Done != 1 {
		t.Fatal(err)
	}
	j.Close()
	f, err := os.Open(j.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	for sc := bufio.NewScanner(f); sc.Scan(); n++ {
		if !strings.Contains(sc.Text(), `"time":"20`) {
			t.Fatalf("entrée non horodatée: %s", sc.Text())
		}
	}
	if n != 4 { // simulated, confirmed, backup, done
		t.Fatalf("%d lignes", n)
	}
}

func TestNilConfirmer(t *testing.T) {
	if _, err := Execute(context.Background(), New("t", "x"), nil, nil); err == nil {
		t.Fatal("confirmation absente acceptée")
	}
}

func phases(j *Journal) string {
	var p []string
	for _, e := range j.Entries() {
		p = append(p, e.Phase)
	}
	return strings.Join(p, ",")
}
