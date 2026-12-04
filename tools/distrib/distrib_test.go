package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRelease(t *testing.T) {
	dir := t.TempDir()
	sums := filepath.Join(dir, "SHA256SUMS")
	a := strings.Repeat("ab", 32)
	b := strings.Repeat("cd", 32)
	_ = os.WriteFile(sums, []byte(a+"  ./windows-amd64/feuillet.exe\n"+a+"  feuillet-2.1.0-windows-amd64.zip\n"+b+" *feuillet-2.1.0-windows-arm64.zip\n"), 0o644)
	out := t.TempDir()
	if err := run("../../docs/distribution/distrib.yaml", "feuillet", "2.1.0", sums, out); err != nil {
		t.Fatal(err)
	}
	wdir := filepath.Join(out, "winget", "manifests", "m", "Maxb1906", "Feuillet", "2.1.0")
	var inst wingetInstallers
	raw, err := os.ReadFile(filepath.Join(wdir, "Maxb1906.Feuillet.installer.yaml"))
	if err != nil || yaml.Unmarshal(raw, &inst) != nil {
		t.Fatal(err)
	}
	if len(inst.Installers) != 2 || inst.Installers[0].Architecture != "x64" || inst.Installers[1].InstallerSha256 != strings.ToUpper(b) ||
		inst.Installers[1].InstallerUrl != "https://github.com/maxb1906/feuillet/releases/download/v2.1.0/feuillet-2.1.0-windows-arm64.zip" ||
		inst.NestedInstallerFiles[0].PortableCommandAlias != "feuillet" || inst.ManifestVersion != "1.6.0" {
		t.Fatalf("installer : %+v", inst)
	}
	for _, f := range []string{"Maxb1906.Feuillet.yaml", "Maxb1906.Feuillet.locale.fr-FR.yaml", "Maxb1906.Feuillet.locale.en-US.yaml", "Maxb1906.Feuillet.locale.nl-NL.yaml"} {
		raw, err := os.ReadFile(filepath.Join(wdir, f))
		if err != nil || !strings.Contains(string(raw), "$schema=https://aka.ms/winget-manifest.") {
			t.Errorf("%s : %v", f, err)
		}
	}
	loc, _ := os.ReadFile(filepath.Join(wdir, "Maxb1906.Feuillet.locale.fr-FR.yaml"))
	if !strings.Contains(string(loc), "License: GPL-3.0-only") || !strings.Contains(string(loc), "ManifestType: defaultLocale") {
		t.Errorf("locale : %s", loc)
	}
	var sc map[string]any
	raw, _ = os.ReadFile(filepath.Join(out, "scoop", "bucket", "feuillet.json"))
	if err := json.Unmarshal(raw, &sc); err != nil {
		t.Fatal(err)
	}
	arch := sc["architecture"].(map[string]any)
	if sc["persist"] != "feuillet-data" || arch["arm64"].(map[string]any)["hash"] != b || !strings.Contains(string(raw), "v$version/feuillet-$version-windows-amd64.zip") {
		t.Fatalf("scoop : %s", raw)
	}
	// Archive absente, version invalide, paquet inconnu.
	_ = os.WriteFile(sums, []byte(a+"  feuillet-2.1.0-windows-amd64.zip\n"), 0o644)
	for _, c := range [][2]string{{"feuillet", "2.1.0"}, {"feuillet", "v2"}, {"inconnu", "2.1.0"}} {
		if err := run("../../docs/distribution/distrib.yaml", c[0], c[1], sums, out); err == nil {
			t.Errorf("%v accepté", c)
		}
	}
}

func TestConfigChecks(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.yaml")
	_ = os.WriteFile(p, []byte("proprietaire: x\nediteur: x\nlicence: GPL-3.0-only\npaquets:\n  a:\n    id: pasdepoint\n    nom: A\n    depot: a\n    exe: sous/a.exe\n    alias: A B\n"), 0o644)
	_, err := LoadConfig(p)
	if err == nil || !strings.Contains(err.Error(), "id winget") || !strings.Contains(err.Error(), "alias") || !strings.Contains(err.Error(), "court") {
		t.Fatalf("%v", err)
	}
}
