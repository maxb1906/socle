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
	if b.Translator("de").Lang() != "en" || b.Translator("nl").Lang() != "fr" || b.Translator("xx").Lang() != "fr" {
		t.Error("fallback")
	}
	if err := b.CheckComplete(); err == nil {
		t.Error("missing key not detected")
	}
	if b.Catalog("en")["only_fr"] != "seul" {
		t.Error("catalog")
	}
}

func TestGerman(t *testing.T) {
	fsys := fstest.MapFS{
		"fr.json": {Data: []byte(`{"a":"A fr","b":"B fr","c":"C fr"}`)},
		"en.json": {Data: []byte(`{"a":"A en","b":"B en"}`)},
		"de.json": {Data: []byte(`{"a":"A de"}`)},
	}
	b, err := New(fsys)
	if err != nil {
		t.Fatal(err)
	}
	de := b.Translator("de-BE")
	if de.Lang() != "de" || de.T("a") != "A de" || de.T("b") != "B en" || de.T("c") != "C fr" {
		t.Error(de.T("a"), de.T("b"), de.T("c"))
	}
	if m := b.Messages("de"); m["a"] != "A de" || m["b"] != "B en" || m["c"] != "C fr" {
		t.Error(m)
	}
	if x := b.Text("a"); x.DE != "A de" || x.In("de") != "A de" {
		t.Error(x)
	}
	if err := b.CheckComplete(); err == nil {
		t.Error("de incomplet accepté")
	}
	b2, _ := New(fstest.MapFS{"fr.json": {Data: []byte(`{"a":"A"}`)}, "en.json": {Data: []byte(`{"a":"A"}`)}})
	if x := b2.Text("a"); x.DE != "" || b2.Translator("de").Lang() != "en" {
		t.Error("sans catalogue de")
	}
}

func TestGermanAllOrNothing(t *testing.T) {
	common := fstest.MapFS{"fr.json": {Data: []byte(`{"a":"A"}`)}, "en.json": {Data: []byte(`{"a":"A"}`)}, "de.json": {Data: []byte(`{"a":"A de"}`)}}
	tool := fstest.MapFS{"fr.json": {Data: []byte(`{"b":"B"}`)}, "en.json": {Data: []byte(`{"b":"B en"}`)}}
	b := MustNew(common, tool)
	if b.HasLang(DE) || b.CheckComplete() != nil || b.Tf("de", "b") != "B en" {
		t.Error("outil sans de.json : allemand annoncé ou incomplet")
	}
}
