package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPropagateKeepsToolKeys(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "logo.png"), []byte("png"), 0o644)
	_ = os.WriteFile(filepath.Join(dst, FileName), []byte("# Aplomb\nprofile: serveur # commentaire\nlang: en\nformats: [html, json]\n"), 0o644)
	c := Common{Technician: " Max ", Lang: "FR", Issuer: Issuer{Company: "ACME", Color: "#zzz", Logo: "logo.png"}}
	if err := Propagate(c, src, dst); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dst, FileName))
	s := string(b)
	for _, want := range []string{"profile: serveur # commentaire", "formats: [html, json]", "technician: Max", "lang: fr", "company: ACME", "# Aplomb"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	got, err := Load(dst)
	if err != nil || got.Technician != "Max" || got.Issuer.Color != "" || got.Issuer.Logo != "logo.png" {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := os.Stat(filepath.Join(dst, "logo.png")); err != nil {
		t.Error("logo not copied")
	}
}

func TestSafeLogo(t *testing.T) {
	for p, ok := range map[string]bool{"logo.png": true, "img/l.png": true, "../x.png": false, "/etc/x": false, `C:\x.png`: false, "a/../../b": false} {
		if SafeLogo(p) != ok {
			t.Errorf("%s: %v", p, !ok)
		}
	}
}
