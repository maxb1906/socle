package app

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

func testTool() *Tool {
	return &Tool{ID: "demo", TitleKey: "app.about", Commands: []Command{
		{Name: "check", Summary: "app.run", Run: func(c *Context, args []string) (*report.Report, error) {
			r := c.NewReport("app.findings")
			r.Add(report.Finding{Code: "x", Severity: report.SevWarning, Title: "attention"})
			return r, nil
		}},
		{Name: "fix", Summary: "app.run", Run: func(c *Context, args []string) (*report.Report, error) {
			p := safety.New("demo", "fix").Add(safety.Action{ID: "a", Description: "faire", Run: func(context.Context) error { return nil }})
			_, err := safety.Execute(c, p, c.Confirm, c.Journal)
			return nil, err
		}},
		{Name: "bad", Run: func(c *Context, args []string) (*report.Report, error) { return nil, Usagef("argument manquant") }},
	}, Methods: map[string]Method{
		"echo": func(c *Context, a json.RawMessage) (any, error) { return string(a), nil },
		"fix": func(c *Context, a json.RawMessage) (any, error) {
			p := safety.New("demo", "fix").Add(safety.Action{ID: "a", Run: func(context.Context) error { return nil }})
			res, err := safety.Execute(c, p, c.Confirm, c.Journal)
			if err != nil {
				return nil, err
			}
			return res.Done, nil
		},
	}}
}

func TestExtractCommon(t *testing.T) {
	cf, rest, err := ExtractCommon([]string{"scan", "--json", "a.json", "10.0.0.0/24", "--lang=nl", "-y"})
	if err != nil || cf.JSON != "a.json" || cf.Lang != "nl" || !cf.Yes || strings.Join(rest, " ") != "scan 10.0.0.0/24" {
		t.Fatalf("%+v %v %v", cf, rest, err)
	}
	if _, _, err := ExtractCommon([]string{"--json"}); err == nil {
		t.Fatal("valeur manquante acceptée")
	}
}

func TestRunCLI(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
	dir := t.TempDir()
	var out, errb bytes.Buffer
	jp := filepath.Join(dir, "r.json")
	code := runCLI(testTool(), []string{"check", "--json", jp, "--html", filepath.Join(dir, "r.html"), "--lang", "fr"}, strings.NewReader(""), &out, &errb)
	if code != report.ExitWarnings {
		t.Fatalf("code %d %s", code, errb.String())
	}
	f, _ := os.Open(jp)
	r, err := report.Parse(f)
	f.Close()
	if err != nil || r.Language != "fr" || len(r.Findings) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	if !strings.Contains(out.String(), "attention") {
		t.Fatal("ticket absent de la sortie")
	}
	if c := runCLI(testTool(), []string{"nope"}, nil, &out, &errb); c != report.ExitUsage {
		t.Fatal("commande inconnue", c)
	}
	if c := runCLI(testTool(), []string{"bad"}, nil, &out, &errb); c != report.ExitUsage {
		t.Fatal("usage", c)
	}
	// Confirmation : refus sans "oui", acceptation avec "oui" ou --yes.
	if c := runCLI(testTool(), []string{"fix", "--lang", "fr"}, strings.NewReader("non\n"), &out, &errb); c != report.ExitRefused {
		t.Fatal("refus", c)
	}
	if c := runCLI(testTool(), []string{"fix", "--lang", "fr"}, strings.NewReader("oui\n"), &out, &errb); c != report.ExitOK {
		t.Fatal("oui", c)
	}
	if c := runCLI(testTool(), []string{"fix", "--yes"}, strings.NewReader(""), &out, &errb); c != report.ExitOK {
		t.Fatal("--yes", c)
	}
	if c := runCLI(testTool(), []string{"fix", "--yes", "--dry-run"}, strings.NewReader(""), &out, &errb); c != report.ExitRefused {
		t.Fatal("--dry-run doit primer", c)
	}
}

func TestBridge(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
	var events []string
	evCh := make(chan map[string]any, 1)
	b := NewBridge(testTool(), nil, func(name string, data any) {
		events = append(events, name)
		if name == "safety:confirm" {
			evCh <- data.(map[string]any)
		}
	})
	t.Cleanup(func() { _ = b.Close() })
	s, err := b.CallJSON(context.Background(), "echo", `{"a":1}`)
	if err != nil || s != `"{\"a\":1}"` {
		t.Fatal(s, err)
	}
	if _, err := b.CallJSON(context.Background(), "app.setLang", `{"lang":"nl-BE"}`); err != nil || b.Lang() != "nl" {
		t.Fatal(err)
	}
	info, err := b.CallJSON(context.Background(), "app.info", "")
	if err != nil || !strings.Contains(info, `"lang":"nl"`) {
		t.Fatal(err)
	}
	// Confirmation GUI asynchrone.
	done := make(chan string, 1)
	go func() { r, err := b.CallJSON(context.Background(), "fix", ""); done <- r + errString(err) }()
	select {
	case ev := <-evCh:
		if _, err := b.CallJSON(context.Background(), "safety.answer", `{"id":"`+ev["id"].(string)+`","ok":true}`); err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pas d'événement de confirmation")
	}
	if r := <-done; r != "1" {
		t.Fatalf("résultat %q", r)
	}
	if _, err := b.CallJSON(context.Background(), "nope", ""); err == nil {
		t.Fatal("méthode inconnue acceptée")
	}
}

func errString(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func TestParseFlags(t *testing.T) {
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	c := fs.String("community", "public", "")
	v := fs.Bool("v1", false, "")
	pos, err := ParseFlags(fs, []string{"10.0.0.5", "--community", "secret", "--v1", "x"})
	if err != nil || *c != "secret" || !*v || strings.Join(pos, ",") != "10.0.0.5,x" {
		t.Fatal(pos, err, *c, *v)
	}
	if _, err := ParseFlags(fs, []string{"--inconnu"}); err == nil {
		t.Fatal("drapeau inconnu accepté")
	}
}
