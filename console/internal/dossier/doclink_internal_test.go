package dossier

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocLink(t *testing.T) {
	if docLink("", "aplomb", "APL-SYS-012") != "" {
		t.Error("lien sans base")
	}
	if got := docLink("https://suites.example/constats/", "aplomb", "APL-SYS-012"); got != "https://suites.example/constats/aplomb/APL-SYS-012.html" {
		t.Error(got)
	}
	dir := t.TempDir()
	if docLink(dir, "aplomb", "APL-SYS-012") != "" {
		t.Error("page locale absente : lien quand même")
	}
	_ = os.MkdirAll(filepath.Join(dir, "aplomb"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "aplomb", "APL-SYS-012.html"), []byte("x"), 0o644)
	if got := docLink(dir, "aplomb", "APL-SYS-012"); !strings.HasPrefix(got, "file:///") || !strings.HasSuffix(got, "/aplomb/APL-SYS-012.html") {
		t.Error(got)
	}
}
