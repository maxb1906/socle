package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	report "github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/suite"
)

func testTool() *Tool {
	return &Tool{
		Name: "essai", Title: suite.T("Essai", "Test"), Version: "1.2.3", Schema: "essai/1", Writes: true,
		Commands: []*Command{
			{Name: "scan", Output: true, Desc: suite.T("Analyse", "Scan"), Flags: []FlagSpec{{Name: "minutes", Kind: "int"}, {Name: "deep", Kind: "bool"}},
				Run: func(c *Context) (*Outcome, error) {
					return &Outcome{Status: suite.StatusWarn, Summary: []suite.Text{suite.T("Résumé", "Summary")},
						Findings: []suite.Finding{{ID: "b", Severity: suite.SevLow, Title: suite.T("b", "b")}, {ID: "a", Severity: suite.SevCritical, Title: suite.T("a", "a")}},
						Data:     map[string]any{"minutes": c.Opts.Int("minutes", 0), "deep": c.Opts.Bool("deep"), "args": c.Opts.Args},
						Report:   &report.Document{Title: "Essai"},
						Checks:   []suite.Check{{ID: "a", Status: suite.CheckFail}, {ID: "c", Status: suite.CheckPass}}}, nil
				}},
			{Name: "clean", Output: true, Writes: true, Risk: RiskLow,
				Run: func(c *Context) (*Outcome, error) {
					return &Outcome{Status: suite.StatusOK, Reboot: c.Apply(), Data: c.Mode()}, nil
				}},
			{Name: "boom", Output: true, Run: func(*Context) (*Outcome, error) { return nil, errors.New("prérequis absent") }},
			{Name: "panic", Run: func(*Context) (*Outcome, error) { panic("x") }},
			{Name: "list", Run: func(*Context) (*Outcome, error) { return &Outcome{Text: "liste\n", Data: []string{"a"}}, nil }},
		},
	}
}

func run(t *testing.T, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := testTool().MainIO(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestContract(t *testing.T) {
	code, out, _ := run(t, "--contract")
	var info Info
	if code != 0 || json.Unmarshal([]byte(out), &info) != nil {
		t.Fatal(code, out)
	}
	if info.Contract != Version || info.Tool != "essai" || len(info.Commands) != 5 || !info.Commands[1].Writes {
		t.Fatalf("%+v", info)
	}
}

func TestScanOutputs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out dir")
	code, out, _ := run(t, "scan", "pos1", "--out", dir, "--minutes", "5", "--deep", "--lang", "en")
	if code != suite.ExitWarn {
		t.Fatal(code, out)
	}
	if !strings.Contains(out, "Summary") || !strings.Contains(out, "Warnings") {
		t.Fatal(out)
	}
	res, ex, err := ReadResult(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := suite.ValidateResult(res); err != nil {
		t.Fatal(err)
	}
	if res.Contract != "2" || res.Findings[0].ID != "a" || res.Counts.Critical != 1 || res.ExitCode() != 1 || len(res.Checks) != 2 || ex.Mode != "read-only" || ex.Schema != "essai/1" {
		t.Fatalf("%+v %+v", res, ex)
	}
	var data struct {
		Minutes int
		Deep    bool
		Args    []string
	}
	if json.Unmarshal(ex.Data, &data) != nil || data.Minutes != 5 || !data.Deep || data.Args[0] != "pos1" {
		t.Fatal(string(ex.Data))
	}
	for _, f := range []string{ReportFile, MarkdownFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatal(f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
		t.Fatal("manifest.json ne doit plus être écrit (absorbé par result.json v2)")
	}
	if bad, err := VerifyArtifacts(dir); err != nil || len(bad) > 0 || len(res.Artifacts) == 0 {
		t.Fatal(bad, err)
	}
}

func TestDryRunApply(t *testing.T) {
	dir := t.TempDir()
	code, out, _ := run(t, "clean", "--out", dir)
	if code != 0 || !strings.Contains(out, "Simulation") {
		t.Fatal(code, out)
	}
	code, out, _ = run(t, "clean", "--out", dir, "--apply", "--json")
	var res Result
	var ex Extra
	if json.Unmarshal([]byte(out), &res) != nil || json.Unmarshal(res.Extra, &ex) != nil || code != suite.ExitReboot || ex.Mode != "apply" {
		t.Fatal(code, out)
	}
	if code, _, _ := run(t, "clean", "--dry-run", "--apply"); code != suite.ExitUsage {
		t.Fatal(code)
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := run(t, "boom", "--out", dir)
	if code != suite.ExitError || !strings.Contains(errs, "prérequis absent") {
		t.Fatal(code, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, ResultFile)); err != nil {
		t.Fatal("result.json absent après erreur")
	}
	if code, _, _ := run(t, "panic", "--data", t.TempDir()); code != suite.ExitError {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "inconnue"); code != suite.ExitUsage {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "scan", "--nope"); code != suite.ExitUsage {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "scan", "--minutes", "x"); code != suite.ExitUsage {
		t.Fatal(code)
	}
	if code, _, _ := run(t); code != suite.ExitUsage {
		t.Fatal("sans GUI")
	}
}

func TestListAndHelp(t *testing.T) {
	code, out, _ := run(t, "list")
	if code != 0 || out != "liste\n" {
		t.Fatal(out)
	}
	_, out, _ = run(t, "list", "--json")
	if strings.TrimSpace(out) != "[\n  \"a\"\n]" {
		t.Fatal(out)
	}
	_, out, _ = run(t, "--help")
	if !strings.Contains(out, "--minutes <int>") {
		t.Fatal(out)
	}
}

func TestSuiteProfiles(t *testing.T) {
	tool := testTool()
	tool.Suite = &SuiteSpec{Domain: "test", Scope: suite.ScopeMachine, Profiles: []SuiteProfile{
		{Profile: suite.Profile{ID: "rapide", Label: suite.T("Rapide", "Quick")}, Command: "scan",
			Args: func(r *suite.Request) []string { return []string{"--minutes", r.Param("minutes", "1")} }},
		{Profile: suite.Profile{ID: "nettoyage", Label: suite.T("Nettoyage", "Cleanup"), Params: map[string]any{"apply": false}}, Command: "clean",
			Args: func(r *suite.Request) []string {
				if r.ParamBool("apply", false) {
					return []string{"--apply"}
				}
				return nil
			}},
	}}
	var out, errb bytes.Buffer
	if c := tool.MainIO([]string{"suite", "info", "--json"}, &out, &errb); c != 0 {
		t.Fatal(c, errb.String())
	}
	dir := t.TempDir()
	out.Reset()
	c := tool.MainIO([]string{"suite", "run", "--profile", "rapide", "--out", dir, "--data", t.TempDir(), "--lang", "nl"}, &out, &errb)
	if c != suite.ExitWarn {
		t.Fatal(c, errb.String())
	}
	res, ex, err := ReadResult(dir)
	if err != nil || res.RunID == "" || ex.Command != "scan" || len(res.Ticket) < suite.TicketMin {
		t.Fatalf("%v %+v %+v", err, res, ex)
	}
	if bad, err := VerifyArtifacts(dir); err != nil || len(bad) > 0 {
		t.Fatal(bad, err)
	}
	dir2 := t.TempDir()
	c = tool.MainIO([]string{"suite", "run", "--profile", "nettoyage", "--out", dir2, "--data", t.TempDir()}, &out, &errb)
	if _, ex, _ := ReadResult(dir2); c != suite.ExitOK || ex.Mode != "dry-run" {
		t.Fatal(c, ex)
	}
}

// --data est une option commune (demande du lot etabli) : le rapport de
// plantage d'une commande va dans <--data>/plantages.
func TestCommonDataOption(t *testing.T) {
	dir := t.TempDir()
	code, _, _ := run(t, "panic", "--data", dir)
	if code != suite.ExitError {
		t.Fatalf("code %d", code)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "plantages", "plantage-*.txt")); len(m) != 1 {
		t.Fatalf("rapport dans --data : %v", m)
	}
}
