package suite

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func exampleTool(f func(ctx context.Context, req *Request, em *Emitter) (*Result, error)) Tool {
	return ToolFunc{M: Manifest{Tool: "exemple", Version: "1.2.0", Domain: "test", Scope: ScopeMachine,
		Profiles: []Profile{{ID: "rapide", Label: T("Rapide", "Quick"), Params: map[string]any{"cibles": "a,b", "duree": "5m"}}}}, F: f}
}

func run(t *testing.T, tool Tool, extra ...string) (int, []Event, *Result, string) {
	t.Helper()
	out, data := filepath.Join(t.TempDir(), "out"), filepath.Join(t.TempDir(), "data")
	var stdout, stderr bytes.Buffer
	args := append([]string{"run", "--profile", "rapide", "--out", out, "--data", data, "--run-id", "r1"}, extra...)
	code := MainWith(args, tool, &stdout, &stderr, Options{NoSignals: true, NoChdir: true})
	var evs []Event
	sc := bufio.NewScanner(&stdout)
	for sc.Scan() {
		e, err := ParseEvent(sc.Bytes())
		if err != nil {
			t.Fatalf("event %s: %v", sc.Text(), err)
		}
		evs = append(evs, *e)
	}
	res, _ := ReadResult(filepath.Join(out, ResultFile))
	return code, evs, res, out
}

func TestRunWritesResultAndEvents(t *testing.T) {
	tool := exampleTool(func(ctx context.Context, req *Request, em *Emitter) (*Result, error) {
		if got := req.ParamList("cibles"); len(got) != 2 || got[1] != "b" {
			t.Errorf("ParamList = %v", got)
		}
		if req.ParamDuration("duree", 0) != 5*time.Minute || req.ReportLang != "en" {
			t.Errorf("params/lang: %v %q", req.ParamDuration("duree", 0), req.ReportLang)
		}
		if os.TempDir() != filepath.Join(req.Data, "tmp", "r1") {
			t.Errorf("TempDir = %s", os.TempDir())
		}
		em.Phase("p", T("P", "P"))
		em.Progress(40)
		em.Progress(20) // ignoré : pas de recul
		_ = os.WriteFile(filepath.Join(req.Out, "rapport.html"), []byte("x"), 0o644)
		var fs []Finding
		for i := 0; i < 25; i++ {
			fs = append(fs, Finding{ID: "EX-" + string(rune('A'+i)), Severity: SevLow, Title: T("t", "t")})
		}
		fs = append(fs, Finding{ID: "EX-CRIT", Severity: SevCritical, Title: T("c", "c")})
		return &Result{Summary: T("r", "s"), Findings: fs}, nil
	})
	code, evs, res, out := run(t, tool, "--lang", "fr", "--report-lang", "en")
	if code != ExitFail || res == nil || res.Status != StatusFail {
		t.Fatalf("code %d res %+v", code, res)
	}
	if len(res.Findings) != MaxFindings || res.Findings[0].ID != "EX-CRIT" || res.Counts.Low != 25 || res.Counts.Critical != 1 {
		t.Errorf("findings: %d first %s counts %+v", len(res.Findings), res.Findings[0].ID, res.Counts)
	}
	if len(res.Artifacts) != 1 || res.Artifacts[0].Kind != KindReport || res.Artifacts[0].Size != 1 {
		t.Errorf("artifacts %+v", res.Artifacts)
	}
	if evs[0].Type != EvStart || evs[len(evs)-1].Type != EvEnd || *evs[len(evs)-1].Exit != ExitFail {
		t.Errorf("events %+v", evs)
	}
	nprog := 0
	for _, e := range evs {
		if e.Type == EvProgress {
			nprog++
		}
	}
	if nprog != 1 {
		t.Errorf("progress events: %d", nprog)
	}
	if _, err := os.Stat(filepath.Join(out, ResultFile)); err != nil {
		t.Fatal(err)
	}
}

func TestRunErrorAndPanic(t *testing.T) {
	code, _, res, _ := run(t, exampleTool(func(context.Context, *Request, *Emitter) (*Result, error) {
		return nil, errors.New("boom")
	}))
	if code != ExitError || res.Status != StatusError || res.Summary.EN != "Execution failed: boom" {
		t.Fatalf("code %d res %+v", code, res)
	}
	code, _, res, _ = run(t, exampleTool(func(context.Context, *Request, *Emitter) (*Result, error) {
		panic("oops")
	}))
	if code != ExitError || res.Status != StatusError {
		t.Fatalf("panic: code %d %+v", code, res)
	}
}

func TestDeadline(t *testing.T) {
	// L'outil ignore le contexte : le harnais rend la main au délai, résultat partiel.
	code, _, res, _ := run(t, exampleTool(func(ctx context.Context, req *Request, em *Emitter) (*Result, error) {
		time.Sleep(5 * time.Second)
		return nil, nil
	}), "--deadline", "1s")
	if code != ExitInterrupted || res.Status != StatusPartial || len(res.Gaps) != 1 {
		t.Fatalf("code %d res %+v", code, res)
	}
	// L'outil respecte le contexte.
	code, _, res, _ = run(t, exampleTool(func(ctx context.Context, req *Request, em *Emitter) (*Result, error) {
		<-ctx.Done()
		return &Result{Summary: T("partiel", "partial")}, nil
	}), "--deadline", "1s")
	if code != ExitInterrupted || res.Summary.FR != "partiel" {
		t.Fatalf("code %d res %+v", code, res)
	}
}

func TestUsageErrors(t *testing.T) {
	tool := exampleTool(func(context.Context, *Request, *Emitter) (*Result, error) { return &Result{}, nil })
	var o, e bytes.Buffer
	for _, args := range [][]string{
		{}, {"bogus"}, {"run"}, {"run", "--profile", "x", "--out", "o", "--data", "d"},
		{"run", "--profile", "rapide", "--data", "d"}, {"run", "--profile", "rapide", "--out", "o"},
		{"run", "--profile", "rapide", "--out", t.TempDir(), "--data", t.TempDir(), "--events", "xml"},
	} {
		if c := Main(args, tool, &o, &e); c != ExitUsage {
			t.Errorf("%v: %d", args, c)
		}
	}
	o.Reset()
	if c := Main([]string{"info", "--json"}, tool, &o, &e); c != ExitOK {
		t.Fatal(c)
	}
	var m Manifest
	if err := json.Unmarshal(o.Bytes(), &m); err != nil || m.Contract != "2" || m.Profiles[0].Admin != AdminNo {
		t.Fatalf("%v %+v", err, m)
	}
}

func TestValidateRejects(t *testing.T) {
	r := &Result{Contract: "2", Tool: "X", Status: "bof", Findings: []Finding{{ID: "", Severity: "grave"}},
		Artifacts: []Artifact{{Path: "../x", SHA256: "z", Kind: "?"}}}
	err := ValidateResult(r)
	var ve ValidationError
	if !errors.As(err, &ve) || len(ve) < 10 {
		t.Fatalf("%v", err)
	}
	if !SafeRelPath("a/b.html") || SafeRelPath("../a") || SafeRelPath("/a") || SafeRelPath(`C:\a`) || SafeRelPath("a/../../b") {
		t.Error("SafeRelPath")
	}
}

func TestSchemasEmbedded(t *testing.T) {
	for _, n := range []string{"result", "manifest", "event"} {
		b, err := Schemas.ReadFile("schema/" + n + ".schema.json")
		if err != nil || !json.Valid(b) {
			t.Errorf("%s: %v", n, err)
		}
	}
}

func TestStatusAndText(t *testing.T) {
	if StatusPartial.ExitCode() != 4 || StatusError.ExitCode() != 3 || StatusWarn.ExitCode() != 1 {
		t.Error("exit codes")
	}
	if StatusError.Rank() <= StatusFail.Rank() || StatusOK.Rank() != 0 {
		t.Error("rank")
	}
	if T("a", "").In("en") != "a" || T("a", "b").In("en") != "b" {
		t.Error("Text.In")
	}
}
