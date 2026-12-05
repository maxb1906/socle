package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// TestEmbeddedCatalogsAreComplete : mêmes clés et mêmes variables en FR et EN.
func TestEmbeddedCatalogsAreComplete(t *testing.T) {
	if err := Default().CheckComplete(); err != nil {
		t.Fatal(err)
	}
}

// TestUsedKeysExist : toute clé littérale utilisée dans le code Go ou dans
// l'interface existe dans les catalogues.
func TestUsedKeysExist(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	known := map[string]bool{}
	for _, k := range Default().Keys(FR) {
		known[k] = true
	}
	reGo := regexp.MustCompile(`\bT\("([a-z0-9_]+\.[a-z0-9_.-]*[a-z0-9_])"`)
	reTS := regexp.MustCompile(`\b(?:t\(|key: )'([a-z0-9_]+\.[a-z0-9_.-]*[a-z0-9_])'`)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // fichier illisible : ignoré
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "dist" || d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && p != root {
			return filepath.SkipDir
		}
		var re *regexp.Regexp
		switch {
		case strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go"):
			re = reGo
		case strings.HasSuffix(p, ".svelte") || (strings.HasSuffix(p, ".ts") && !strings.Contains(p, "mock")):
			re = reTS
		default:
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil //nolint:nilerr // fichier illisible : ignoré
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if !known[m[1]] {
				rel, _ := filepath.Rel(root, p)
				t.Errorf("%s : clé absente %q", rel, m[1])
			}
		}
		return nil
	})
}

func TestNorm(t *testing.T) {
	for in, want := range map[string]string{"fr-BE": FR, "en_US.UTF-8": EN, "de-BE": DE, "es": "", "": ""} {
		if Norm(in) != want {
			t.Errorf("%q → %q", in, Norm(in))
		}
	}
}
