package dossier

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maxb1906/socle/v2/suite"
)

// WriteHashes écrit annexes/empreintes.txt : le SHA-256 de chaque fichier du
// dossier (format sha256sum, chemins relatifs « / »), à l'exception de
// lui-même. À écrire en dernier (après le PDF et le journal).
func WriteHashes(dir string) (string, error) {
	var lines []string
	self := filepath.Join(dir, filepath.FromSlash(FileHashes))
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || p == self {
			return nil
		}
		sum, _, err := suite.FileSHA256(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		lines = append(lines, fmt.Sprintf("%s  %s", sum, filepath.ToSlash(rel)))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i][66:] < lines[j][66:] })
	if err := os.MkdirAll(filepath.Dir(self), 0o755); err != nil {
		return "", err
	}
	return self, os.WriteFile(self, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// VerifyHashes revérifie annexes/empreintes.txt ; renvoie les fichiers
// absents ou modifiés.
func VerifyHashes(dir string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(FileHashes)))
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		sum, rel, ok := strings.Cut(l, "  ")
		if !ok {
			continue
		}
		got, _, err := suite.FileSHA256(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || got != sum {
			bad = append(bad, rel)
		}
	}
	return bad, nil
}
