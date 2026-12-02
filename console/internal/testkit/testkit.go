// Package testkit monte, pour les tests sur la devbox, une suite d'outils
// factices (testdata/faketool) qui renvoient les result.json de fixtures.
package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
)

var (
	buildOnce sync.Once
	built     string
	buildErr  error
)

// root renvoie la racine du module (dossier contenant go.mod).
func root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// FakeTool compile testdata/faketool une seule fois par processus de test.
func FakeTool(t testing.TB) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "geometre-faketool-")
		if err != nil {
			buildErr = err
			return
		}
		built = filepath.Join(dir, "faketool"+exeSuffix())
		cmd := exec.Command("go", "build", "-o", built, "./testdata/faketool")
		cmd.Dir = root()
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = &buildError{err, string(out)}
		}
	})
	if buildErr != nil {
		t.Fatalf("faketool: %v", buildErr)
	}
	return built
}

type buildError struct {
	err error
	out string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }

// Suite crée un dossier outils/ avec les outils factices demandés (tous par
// défaut) pour l'architecture locale, et son manifest.json.
func Suite(t testing.TB, tools ...string) string {
	t.Helper()
	exe := FakeTool(t)
	dir := filepath.Join(t.TempDir(), "outils")
	arch := catalog.LocalArch()
	if len(tools) == 0 {
		for _, k := range catalog.Known() {
			if catalog.Own(k.ID) {
				tools = append(tools, k.ID)
			}
		}
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	meta := map[string]catalog.Meta{}
	for _, id := range tools {
		p := filepath.Join(dir, arch, catalog.ExeName(id, runtime.GOOS))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o755); err != nil { //nolint:gosec // G703 : chemin choisi par le technicien ou dossier de test
			t.Fatal(err)
		}
		meta[id] = catalog.Meta{Version: "1.0.0-test", Source: "testdata/faketool"}
	}
	m, err := catalog.Generate(dir, "test", runtime.GOOS, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.WriteManifest(filepath.Join(dir, catalog.ManifestFile), m); err != nil {
		t.Fatal(err)
	}
	return dir
}

var (
	psOnce sync.Once
	psPath string
	psErr  error
)

// FakePS compile testdata/fakeps (simulateur du script de session distante).
func FakePS(t testing.TB) string {
	t.Helper()
	psOnce.Do(func() {
		dir, err := os.MkdirTemp("", "geometre-fakeps-")
		if err != nil {
			psErr = err
			return
		}
		psPath = filepath.Join(dir, "fakeps"+exeSuffix())
		cmd := exec.Command("go", "build", "-o", psPath, "./testdata/fakeps")
		cmd.Dir = root()
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			psErr = &buildError{err, string(out)}
		}
	})
	if psErr != nil {
		t.Fatalf("fakeps: %v", psErr)
	}
	return psPath
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
