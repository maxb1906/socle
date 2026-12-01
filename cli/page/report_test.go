package page

import (
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

func doc() *Document {
	return &Document{
		Lang: "fr", ToolName: "Loupe", Version: "1.0.0", Title: "Diagnostic <test>",
		Host: suite.Host{Name: "PC-01", OS: "Windows 11"}, User: `ACME\jdupont`,
		Started: time.Now().Add(-time.Minute), Ended: time.Now(), Status: suite.StatusWarn, Mode: "read-only",
		Summary:  []string{"Démarrage lent"},
		Findings: []suite.Finding{{ID: "a", Severity: suite.SevHigh, Title: suite.T("Service lent", "Slow service"), Hint: suite.T("Mettre à jour\nDifférer", "Update")}},
		Gaps:     []suite.Gap{{Reason: "not_admin", Impact: suite.T("Minidumps non lus", "Minidumps not read")}},
		Sections: []Section{{ID: "s", Title: "Démarrage", Blocks: []Block{
			KVBlock("Durée", "42 s"),
			TableBlock([]string{"A", "B"}, [][]string{{"1", "2"}}, "fail"),
			ChartBlock(Chart{Kind: "line", Labels: []string{"j1", "j2"}, Values: []float64{30, 60}, Unit: "s", Threshold: 45}),
			ChartBlock(Chart{Kind: "bar", Labels: []string{"x"}, Values: []float64{0.5}}),
			NoteBlock("warn", "Attention"),
			ListBlock("un", "deux"),
			{Signatures: []string{"Technicien", "Utilisateur"}},
		}}},
	}
}

func TestHTML(t *testing.T) {
	b, err := doc().HTML()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"<!doctype html>", "Diagnostic &lt;test&gt;", "Service lent", "→ Différer", "<svg", "polyline", "Minidumps non lus", "Technicien", "Avertissements", "Droits administrateur requis", `class="fail"`} {
		if !strings.Contains(s, want) {
			t.Errorf("absent : %q", want)
		}
	}
	if strings.Contains(s, "http://") && !strings.Contains(s, "http://www.w3.org/2000/svg") {
		t.Error("ressource externe")
	}
}

func TestHTMLEnglishAndMarkdown(t *testing.T) {
	d := doc()
	d.Lang = "en"
	d.Verdict = "COMPLIANT"
	b, _ := d.HTML()
	if !strings.Contains(string(b), "Slow service") || !strings.Contains(string(b), "COMPLIANT") {
		t.Fatal("en")
	}
	md := d.Markdown()
	for _, want := range []string{"### Loupe", "**Computer** : PC-01", "[High] Slow service — Update", "Minidumps not read"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown sans %q :\n%s", want, md)
		}
	}
}

func TestNiceCeil(t *testing.T) {
	for in, want := range map[float64]float64{7: 10, 42: 50, 120: 200, 0.3: 0.5} {
		if got := niceCeil(in); got != want {
			t.Errorf("niceCeil(%v)=%v", in, got)
		}
	}
}
