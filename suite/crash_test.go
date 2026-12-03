package suite

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

// Un outil qui panique : code 3, rapport local dans --out (artefact « log »)
// et dans --data/plantages, lacune « crash », résultat valide.
func TestRunPanicWritesCrashReport(t *testing.T) {
	out, data := filepath.Join(t.TempDir(), "out"), filepath.Join(t.TempDir(), "data")
	tool := exampleTool(func(context.Context, *Request, *Emitter) (*Result, error) { panic("oops") })
	var so, se bytes.Buffer
	code := MainWith([]string{"run", "--profile", "rapide", "--out", out, "--data", data, "--run-id", "r1"}, tool, &so, &se, Options{NoSignals: true, NoChdir: true})
	if code != ExitError {
		t.Fatalf("code %d", code)
	}
	r, err := ReadResult(filepath.Join(out, ResultFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Artifacts) != 1 || r.Artifacts[0].Path != CrashFile || r.Artifacts[0].Kind != KindLog {
		t.Fatalf("artefacts : %+v", r.Artifacts)
	}
	if len(r.Gaps) != 1 || r.Gaps[0].Reason != GapCrash {
		t.Fatalf("lacunes : %+v", r.Gaps)
	}
	if m, _ := filepath.Glob(filepath.Join(data, "plantages", "plantage-*.txt")); len(m) != 1 {
		t.Fatalf("rapport dans --data : %v", m)
	}
	if m, _ := filepath.Glob(filepath.Join(data, "plantages", "en-cours-*.txt")); len(m) != 0 {
		t.Fatalf("sortie fatale laissée : %v", m)
	}
	if err := ValidateResult(r); err != nil {
		t.Fatal(err)
	}
}
