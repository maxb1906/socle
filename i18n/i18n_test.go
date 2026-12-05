package i18n

import (
	"testing"
	"testing/fstest"
)

func TestCommonComplete(t *testing.T) {
	if m := Default.Missing(); len(m) > 0 {
		t.Fatalf("clés manquantes: %v", m)
	}
	if m := Default.FormatMismatch(); len(m) > 0 {
		t.Fatalf("verbes fmt incohérents: %v", m)
	}
}

func TestTAndFallback(t *testing.T) {
	b := NewBundle()
	fsys := fstest.MapFS{
		"l/fr.json": {Data: []byte(`{"a":"bonjour %s","b":"seulement fr"}`)},
		"l/nl.json": {Data: []byte(`{"a":"hallo %s"}`)},
		"l/en.json": {Data: []byte(`{"a":"hello %s","c":"only en"}`)},
	}
	if err := b.Load(fsys, "l", "t"); err != nil {
		t.Fatal(err)
	}
	if got := b.T("nl", "a", "Jan"); got != "hallo Jan" {
		t.Fatal(got)
	}
	if got := b.T("nl", "c"); got != "only en" {
		t.Fatal("repli anglais", got)
	}
	if got := b.T("fr", "zz"); got != "zz" {
		t.Fatal("clé inconnue", got)
	}
	if len(b.Missing()) != 4 { // nl:b, en:b, fr:c, nl:c
		t.Fatalf("Missing: %v", b.Missing())
	}
	if err := b.Load(fstest.MapFS{"x/fr.json": {Data: []byte(`{}`)}}, "x", "x"); err == nil {
		t.Fatal("fichier de langue manquant accepté")
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"fr-BE": "fr", "nl_BE.UTF-8": "nl", "EN": "en", "de-BE": "de", "es": "", "": ""} {
		if got := Normalize(in); got != want {
			t.Errorf("%q→%q", in, got)
		}
	}
	t.Setenv("CASSE_LANG", "nl-BE")
	if Detect() != "nl" {
		t.Fatal("CASSE_LANG ignoré")
	}
}

func TestRecorder(t *testing.T) {
	b := NewBundle()
	b.msgs["fr"] = map[string]string{"k": "%d imprimantes"}
	b.msgs["nl"] = map[string]string{"k": "%d printers (nl)"}
	b.msgs["en"] = map[string]string{"k": "%d printers"}
	rec := NewRecorder()
	l := Localizer{Lang: "fr", Bundle: b, Rec: rec}
	s := l.T("k", 3)
	if got, ok := rec.Translate(b, s, "nl"); !ok || got != "3 printers (nl)" {
		t.Fatal(got, ok)
	}
	if got, ok := rec.Translate(b, "texte libre", "en"); ok || got != "texte libre" {
		t.Fatal(got, ok)
	}
}

func TestOptionalGerman(t *testing.T) {
	b := NewBundle()
	fsys := fstest.MapFS{
		"a/fr.json": {Data: []byte(`{"x":"X %d","y":"Y"}`)}, "a/nl.json": {Data: []byte(`{"x":"X %d","y":"Y"}`)},
		"a/en.json": {Data: []byte(`{"x":"X %d en","y":"Y en"}`)}, "a/de.json": {Data: []byte(`{"x":"X %d de"}`)},
		"b/fr.json": {Data: []byte(`{"z":"Z"}`)}, "b/nl.json": {Data: []byte(`{"z":"Z"}`)}, "b/en.json": {Data: []byte(`{"z":"Z en"}`)},
	}
	if err := b.Load(fsys, "a", "a"); err != nil {
		t.Fatal(err)
	}
	if err := b.Load(fsys, "b", "b"); err != nil {
		t.Fatal(err)
	}
	if b.T("de", "x", 2) != "X 2 de" || b.T("de", "y") != "Y en" || b.T("de", "z") != "Z en" {
		t.Error(b.T("de", "x", 2), b.T("de", "y"))
	}
	m := b.Missing()
	if len(m) != 1 || m[0] != "de:y (a)" {
		t.Errorf("%v", m) // b n'a pas de de.json : pas exigé
	}
	if l := b.Languages(); len(l) != 3 {
		t.Error(l) // b sans de.json : l'allemand n'est pas annoncé
	}
}

func TestAvailable(t *testing.T) {
	if Available("fr") != "fr" || Available("xx") != Fallback {
		t.Error("Available")
	}
	t.Setenv("CASSE_LANG", "de-BE")
	want := Fallback
	for _, l := range Default.Languages() {
		if l == "de" {
			want = "de"
		}
	}
	if Detect() != want {
		t.Error(Detect())
	}
}
