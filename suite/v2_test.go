package suite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextNL(t *testing.T) {
	x := T3("bonjour", "hallo", "hello")
	if x.In("nl") != "hallo" || x.In("en") != "hello" || x.In("fr") != "bonjour" {
		t.Fatal(x)
	}
	y := T("bonjour", "hello")
	if y.In("nl") != "hello" {
		t.Fatal("repli nl → en")
	}
}

func TestExitCodesV2(t *testing.T) {
	cases := []struct {
		r    Result
		code int
	}{
		{Result{Status: StatusOK}, ExitOK},
		{Result{Status: StatusOK, RebootRequired: true}, ExitReboot},
		{Result{Status: StatusWarn, RebootRequired: true}, ExitReboot},
		{Result{Status: StatusFail, RebootRequired: true}, ExitFail},
		{Result{Status: StatusDenied}, ExitNoRights},
		{Result{Status: StatusRefused}, ExitRefused},
		{Result{Status: StatusPartial}, ExitInterrupted},
	}
	for _, c := range cases {
		if got := c.r.ExitCode(); got != c.code {
			t.Errorf("%+v: %d, want %d", c.r, got, c.code)
		}
		if c.r.Status != StatusOK && StatusForExit(c.code) != c.r.Status && c.code != ExitReboot {
			t.Errorf("StatusForExit(%d) = %s", c.code, StatusForExit(c.code))
		}
	}
}

func runWith(t *testing.T, err error, res *Result) (*Result, int) {
	t.Helper()
	tool := exampleTool(func(context.Context, *Request, *Emitter) (*Result, error) { return res, err })
	out, data := t.TempDir(), t.TempDir()
	var o, e bytes.Buffer
	code := MainWith([]string{"run", "--profile", "rapide", "--out", out, "--data", data, "--lang", "nl"}, tool, &o, &e, Options{NoSignals: true, NoChdir: true})
	r, rerr := ReadResult(filepath.Join(out, ResultFile))
	if rerr != nil {
		t.Fatalf("%v\n%s", rerr, e.String())
	}
	return r, code
}

func TestTypedErrors(t *testing.T) {
	r, code := runWith(t, fmt.Errorf("purge: %w", ErrDenied), nil)
	if code != ExitNoRights || r.Status != StatusDenied || r.Summary.NL == "" {
		t.Fatalf("%d %+v", code, r)
	}
	r, code = runWith(t, ErrRefused, nil)
	if code != ExitRefused || r.Status != StatusRefused {
		t.Fatalf("%d %+v", code, r)
	}
	r, code = runWith(t, nil, &Result{Status: StatusOK, RebootRequired: true, Summary: T("a", "b"),
		Journal: []Action{{Action: "x", Phase: PhaseDone}}})
	if code != ExitReboot || len(r.Journal) != 1 || r.Journal[0].Tool != "exemple" || r.Journal[0].Time.IsZero() {
		t.Fatalf("%d %+v", code, r)
	}
}

func TestTicket(t *testing.T) {
	r, _ := runWith(t, nil, &Result{Summary: T3("Résumé.", "Samenvatting.", "Summary."),
		Findings: []Finding{{ID: "A-1", Severity: SevHigh, Title: T3("Grave", "Ernstig", "Severe")}}})
	if len(r.Ticket) < TicketMin || len(r.Ticket) > TicketMax {
		t.Fatalf("%d lignes : %q", len(r.Ticket), r.Ticket)
	}
	if !strings.Contains(strings.Join(r.Ticket, "\n"), "Ernstig") {
		t.Fatalf("ticket non rendu en nl : %q", r.Ticket)
	}
	long := make([]string, 14)
	for i := range long {
		long[i] = fmt.Sprintf("ligne %d", i)
	}
	if n := len(NormalizeTicket(long, r, "fr")); n != TicketMax {
		t.Fatal(n)
	}
	if got := NormalizeTicket([]string{"a\nb"}, r, "fr"); len(got) < TicketMin {
		t.Fatal(got)
	}
	b, _ := json.Marshal(r)
	var back Result
	if err := json.Unmarshal(b, &back); err != nil || ValidateResult(&back) != nil {
		t.Fatal(err, ValidateResult(&back))
	}
	back.Ticket = []string{"trop court"}
	if ValidateResult(&back) == nil {
		t.Fatal("ticket d'une ligne accepté")
	}
	back.Contract = "1"
	back.Ticket, back.Journal = nil, nil
	if err := ValidateResult(&back); err != nil {
		t.Fatalf("v1 refusé : %v", err)
	}
	_ = os.Getenv
}

func TestSanitizeID(t *testing.T) {
	for in, want := range map[string]string{"equerre.licences.windows|": "equerre.licences.windows", "a b/c": "a-b-c", "": "finding", "|||": "finding"} {
		if got := SanitizeID(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}
