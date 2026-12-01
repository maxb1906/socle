package named

import (
	"testing"
	"testing/fstest"
)

func TestBundle(t *testing.T) {
	fsys := fstest.MapFS{
		"i18n/fr.json": {Data: []byte(`{"hello":"Bonjour {name}","n":"{1} sur {2}","only_fr":"seul"}`)},
		"i18n/en.json": {Data: []byte(`{"hello":"Hello {name}","n":"{1} of {2}"}`)},
	}
	b, err := Load(fsys, "i18n")
	if err != nil {
		t.Fatal(err)
	}
	en := b.Translator("en")
	if en.T("hello", "name", "Max") != "Hello Max" || en.N("n", 1, 3) != "1 of 3" || en.T("only_fr") != "seul" || en.T("zz") != "zz" {
		t.Error("T/N")
	}
	if b.Translator("de").Lang() != "fr" {
		t.Error("fallback")
	}
	if err := b.CheckComplete(); err == nil {
		t.Error("missing key not detected")
	}
	if b.Catalog("en")["only_fr"] != "seul" {
		t.Error("catalog")
	}
}
