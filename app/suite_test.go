package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/suite"
)

func contractTool() *Tool {
	t := testTool()
	t.Contract = &Contract{Domain: "test", Scope: suite.ScopeMachine, Profiles: []Profile{
		{Profile: suite.Profile{ID: "rapide", Label: suite.T3("Rapide", "Snel", "Quick")}, Command: "check"},
		{Profile: suite.Profile{ID: "ecrit", Label: suite.T3("Écrit", "Schrijft", "Writes")}, Command: "fix"},
		{Profile: suite.Profile{ID: "bilan", Label: suite.T3("Bilan", "Overzicht", "Summary")}, Run: func(c *Context, _ *suite.Request) (*report.Report, error) {
			r := c.NewReport("app.findings")
			r.Add(report.Finding{Code: "y", Severity: report.SevProblem, Title: c.T("app.error")})
			return r, nil
		}},
	}}
	return t
}

func TestSuiteRun(t *testing.T) {
	out, data := t.TempDir(), t.TempDir()
	var o, e bytes.Buffer
	code := suite.MainWith([]string{"run", "--profile", "rapide", "--out", out, "--data", data, "--lang", "nl"},
		SuiteTool(contractTool()), &o, &e, suite.Options{NoSignals: true, NoChdir: true})
	if code != suite.ExitWarn {
		t.Fatalf("code %d : %s", code, e.String())
	}
	res, err := suite.ReadResult(filepath.Join(out, suite.ResultFile))
	if err != nil {
		t.Fatal(err)
	}
	if res.Contract != "2" || len(res.Findings) != 1 || res.Findings[0].Severity != suite.SevMedium || res.Summary.NL == "" {
		t.Fatalf("%+v", res)
	}
	for _, f := range []string{SuiteReportJSON, SuiteReportHTML, SuiteTicket} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}
	if !strings.Contains(o.String(), `"type":"finding"`) {
		t.Error("constat non émis")
	}
}

func TestSuiteRefusesWrites(t *testing.T) {
	out := t.TempDir()
	var o, e bytes.Buffer
	code := suite.MainWith([]string{"run", "--profile", "ecrit", "--out", out, "--data", t.TempDir()},
		SuiteTool(contractTool()), &o, &e, suite.Options{NoSignals: true, NoChdir: true})
	if code != suite.ExitRefused {
		t.Fatalf("code %d : %s", code, e.String())
	}
}

func TestLegacyExitCodes(t *testing.T) {
	var out, errb bytes.Buffer
	if c := runCLI(testTool(), []string{"bad"}, nil, &out, &errb); c != report.ExitUsage {
		t.Fatal(c)
	}
	if c := runCLI(testTool(), []string{"bad", "--legacy-exit-codes"}, nil, &out, &errb); c != 4 {
		t.Fatal(c)
	}
}

func TestRecorderTranslatesFindings(t *testing.T) {
	rec := i18n.NewRecorder()
	l := i18n.Localizer{Lang: "fr", Bundle: i18n.Default, Rec: rec}
	s := l.T("app.error")
	if en, ok := rec.Translate(i18n.Default, s, "en"); !ok || en == s {
		t.Fatalf("%q %v", en, ok)
	}
}

func TestSuiteRunFunc(t *testing.T) {
	out := t.TempDir()
	var o, e bytes.Buffer
	code := suite.MainWith([]string{"run", "--profile", "bilan", "--out", out, "--data", t.TempDir(), "--lang", "nl"},
		SuiteTool(contractTool()), &o, &e, suite.Options{NoSignals: true, NoChdir: true})
	if code != suite.ExitFail {
		t.Fatalf("code %d : %s", code, e.String())
	}
	res, err := suite.ReadResult(filepath.Join(out, suite.ResultFile))
	if err != nil || res.Findings[0].Severity != suite.SevHigh || res.Findings[0].Title.NL == res.Findings[0].Title.FR {
		t.Fatalf("%v %+v", err, res)
	}
}
