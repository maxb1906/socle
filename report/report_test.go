package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func sample() *Report {
	r := New("casse", "presse", "1.0.0", "fr", "Diagnostic d'impression")
	r.Host = Host{Name: "PC-ACCUEIL", OS: "Windows 11 23H2", User: "jdupont"}
	r.Add(Finding{Code: "presse.supply.empty", Severity: SevProblem, Title: "Toner noir vide", Subject: "HP M404 (10.0.0.5)",
		Evidence: map[string]string{"oid": "1.3.6.1.2.1.43.11.1.1.9.1.1", "value": "0"}})
	r.Add(Finding{Code: "presse.ok", Severity: SevOK, Title: "Imprimante joignable"})
	r.Add(Finding{Code: "presse.x", Severity: SevWarning, Title: "<script>alert(1)</script>"})
	r.AddLimit("Révocation non vérifiée hors ligne")
	r.AddSection(Section{ID: "s", Title: "Files", Tables: []Table{{Columns: []string{"a", "b"}, Rows: [][]string{{"1", "2"}}}}})
	r.Actions = append(r.Actions, Action{Tool: "presse", Plan: "p", Action: "a", Phase: "done"})
	_ = r.SetData(map[string]int{"n": 1})
	r.Finish()
	return r
}

func TestRoundTrip(t *testing.T) {
	r := sample()
	var b bytes.Buffer
	if err := r.WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	got, err := Parse(&b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tool != "presse" || len(got.Findings) != 3 || got.Findings[0].Severity != SevProblem {
		t.Fatalf("aller-retour incorrect: %+v", got.Findings)
	}
	if _, err := Parse(strings.NewReader(`{"schema_version":"2.0"}`)); err == nil {
		t.Fatal("version 2 acceptée")
	}
}

func TestExitCode(t *testing.T) {
	r := New("casse", "t", "1", "en", "x")
	if r.ExitCode() != ExitOK {
		t.Fatal("vide != OK")
	}
	r.Add(Finding{Severity: SevWarning})
	if r.ExitCode() != ExitWarnings {
		t.Fatal("warning")
	}
	c := New("casse", "u", "1", "en", "y")
	c.Add(Finding{Severity: SevCritical})
	r.Children = append(r.Children, c)
	if r.ExitCode() != ExitProblems {
		t.Fatal("enfant critique non pris en compte")
	}
}

func TestHTMLEscapedAndSelfContained(t *testing.T) {
	var b bytes.Buffer
	if err := sample().WriteHTML(&b); err != nil {
		t.Fatal(err)
	}
	h := b.String()
	if strings.Contains(h, "<script>alert") {
		t.Fatal("HTML non échappé")
	}
	for _, s := range []string{"Constats", "Toner noir vide", "Limites de l", "Journal des actions"} {
		if !strings.Contains(h, s) {
			t.Fatalf("manque %q", s)
		}
	}
	if regexp.MustCompile(`(?i)(src|href)=["']https?:`).MatchString(h) {
		t.Fatal("ressource externe dans le HTML")
	}
}

func TestTicket(t *testing.T) {
	for _, lang := range []string{"fr", "nl", "en"} {
		r := sample()
		r.Language = lang
		for i := 0; i < 20; i++ {
			r.Add(Finding{Severity: SevWarning, Title: fmt.Sprintf("w%d", i)})
		}
		r.Finish()
		tk := r.Ticket(10)
		n := strings.Count(tk, "\n") + 1
		if n < 5 || n > 10 {
			t.Fatalf("%s: %d lignes:\n%s", lang, n, tk)
		}
		if !strings.Contains(strings.Split(tk, "\n")[2], "Toner") && !strings.Contains(tk, "Toner") {
			t.Fatalf("problème principal absent:\n%s", tk)
		}
	}
	empty := New("casse", "mire", "1", "fr", "Écrans")
	empty.Finish()
	if n := strings.Count(empty.Ticket(10), "\n") + 1; n < 5 {
		t.Fatalf("ticket vide trop court: %d", n)
	}
}

// Validation minimale contre le schéma JSON (sous-ensemble : type,
// required, properties, items, enum, $ref locaux).
func TestSchemaValidation(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal(JSONSchema, &schema); err != nil {
		t.Fatal(err)
	}
	r := sample()
	r.Children = []*Report{sample()}
	var b bytes.Buffer
	_ = r.WriteJSON(&b)
	var doc any
	_ = json.Unmarshal(b.Bytes(), &doc)
	if errs := validate(schema, schema, doc, "$"); len(errs) > 0 {
		t.Fatalf("non conforme: %v", errs)
	}
	// Un rapport invalide doit être rejeté.
	bad := map[string]any{"schema_version": "1.0", "findings": []any{map[string]any{"code": "x", "severity": "fatal", "title": "t"}}}
	if errs := validate(schema, schema, bad, "$"); len(errs) == 0 {
		t.Fatal("rapport invalide accepté")
	}
}

func validate(root, s map[string]any, v any, path string) []string {
	if ref, ok := s["$ref"].(string); ok {
		if ref == "#" {
			return validate(root, root, v, path)
		}
		name := strings.TrimPrefix(ref, "#/$defs/")
		return validate(root, root["$defs"].(map[string]any)[name].(map[string]any), v, path)
	}
	var errs []string
	if typ, ok := s["type"].(string); ok {
		okType := false
		switch typ {
		case "object":
			_, okType = v.(map[string]any)
		case "array":
			_, okType = v.([]any)
		case "string":
			_, okType = v.(string)
		case "boolean":
			_, okType = v.(bool)
		case "number", "integer":
			_, okType = v.(float64)
		}
		if !okType {
			return []string{path + ": type " + typ}
		}
	}
	if enum, ok := s["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			if e == v {
				found = true
			}
		}
		if !found {
			errs = append(errs, fmt.Sprintf("%s: %v hors enum", path, v))
		}
	}
	if obj, ok := v.(map[string]any); ok {
		if req, ok := s["required"].([]any); ok {
			for _, k := range req {
				if _, ok := obj[k.(string)]; !ok {
					errs = append(errs, path+": manque "+k.(string))
				}
			}
		}
		if props, ok := s["properties"].(map[string]any); ok {
			for k, sub := range props {
				if val, ok := obj[k]; ok {
					errs = append(errs, validate(root, sub.(map[string]any), val, path+"."+k)...)
				}
			}
		}
	}
	if arr, ok := v.([]any); ok {
		if items, ok := s["items"].(map[string]any); ok {
			for i, it := range arr {
				errs = append(errs, validate(root, items, it, fmt.Sprintf("%s[%d]", path, i))...)
			}
		}
	}
	return errs
}
