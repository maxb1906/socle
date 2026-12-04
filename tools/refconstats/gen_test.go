package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	js := filepath.Join(dir, "essai.json")
	_ = os.WriteFile(js, []byte(`{"contract":"2.0","tool":"essai","version":"1.0.0","entries":[{"id":"ESS:1","severity":"high","title":{"fr":"Titre <b>","en":"Title"}}]}`), 0o644)
	cats, err := Load("../../referentiel/constats", []string{js})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	n, err := Generate(cats, out)
	if err != nil || n < 66 {
		t.Fatalf("%d %v", n, err)
	}
	b, _ := os.ReadFile(filepath.Join(out, "essai", "ESS_1.html"))
	if !strings.Contains(string(b), "Titre &lt;b&gt;") || strings.Contains(string(b), "<script") {
		t.Errorf("page : %s", b)
	}
	b, _ = os.ReadFile(filepath.Join(out, "aplomb", "APL-SYS-012.html"))
	if !strings.Contains(string(b), "PR.IP-12") {
		t.Error("exigences CyFun absentes")
	}
	idx, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if !strings.Contains(string(idx), `href="essai/ESS_1.html"`) || !strings.Contains(string(idx), `href="aplomb/APL-SYS-012.html"`) {
		t.Error("index incomplet")
	}
	_ = os.WriteFile(js, []byte(`{"tool":"essai","entries":[{"id":"X","severity":"grave","title":{"fr":"a","en":"b"}}]}`), 0o644)
	if _, err := Load(t.TempDir(), []string{js}); err == nil {
		t.Error("catalogue invalide accepté")
	}
}
