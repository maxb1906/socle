package edgegui

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestInlinePage(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":      {Data: []byte(`<html><head><link rel="stylesheet" href="uikit/casse.css"></head><body><script src="uikit/casse.js"></script><script src="app.js"></script></body></html>`)},
		"uikit/casse.css": {Data: []byte("body{color:red}")},
		"uikit/casse.js":  {Data: []byte("var a='</script>';")},
		"app.js":          {Data: []byte("go();")},
	}
	p, err := InlinePage(fsys, "index.html")
	if err != nil || strings.Contains(p, `src="`) || strings.Contains(p, "href=") || !strings.Contains(p, "body{color:red}") || !strings.Contains(p, `<\/script>`) {
		t.Fatal(p, err)
	}
}

func TestMarkHost(t *testing.T) {
	p := MarkHost(`<!doctype html><html><head><meta charset="utf-8"></head><body><script>x()</script></body></html>`)
	i, j := strings.Index(p, "window.__casseHost=true"), strings.Index(p, "x()")
	if i < 0 || i > j || !strings.Contains(p, `<head><script>window.__casseHost=true;</script><meta`) {
		t.Fatal(p)
	}
	if q := MarkHost("<p>sans en-tête</p>"); !strings.HasPrefix(q, "<script>window.__casseHost=true;") {
		t.Fatal(q)
	}
}
