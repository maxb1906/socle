package datadir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	d := t.TempDir()
	if got := Resolve("presse", d); got != d {
		t.Fatal(got)
	}
	t.Setenv("PRESSE_DATA", filepath.Join(d, "env"))
	if got := Resolve("presse", ""); got != filepath.Join(d, "env") {
		t.Fatal(got)
	}
	t.Setenv("PRESSE_DATA", "")
	exe, _ := os.Executable()
	if got := Resolve("presse", ""); filepath.Base(got) != "presse-data" {
		t.Fatal(got)
	} else if filepath.Dir(got) == filepath.Dir(exe) {
		if _, err := os.Stat(got); err == nil {
			t.Fatal("Resolve ne doit pas créer le dossier")
		}
	}
	if EnvVar("rodage-cli") != "RODAGE_CLI_DATA" {
		t.Fatal(EnvVar("rodage-cli"))
	}
}

func TestWritable(t *testing.T) {
	d := filepath.Join(t.TempDir(), "x")
	if !Writable(d) {
		t.Fatal("non inscriptible")
	}
	if _, err := os.Stat(d); !os.IsNotExist(err) {
		t.Fatal("dossier de test laissé")
	}
	s := Sub("outil", t.TempDir(), "journal")
	if fi, err := os.Stat(s); err != nil || !fi.IsDir() {
		t.Fatal(err)
	}
}
