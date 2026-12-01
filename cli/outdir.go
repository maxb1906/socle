package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// OutDir est le dossier de sortie d'une exécution (--out).
type OutDir struct {
	Root string
}

// CreateOutDir crée le dossier de sortie (droits restreints au propriétaire).
func CreateOutDir(root string) (*OutDir, error) {
	if root == "" {
		return nil, fmt.Errorf("dossier de sortie vide")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, err
	}
	return &OutDir{Root: abs}, nil
}

// Path renvoie le chemin absolu d'un fichier relatif au dossier de sortie.
func (o *OutDir) Path(rel ...string) string {
	return filepath.Join(append([]string{o.Root}, rel...)...)
}

// Artefact renvoie le chemin d'une pièce jointe dans artefacts/ et crée les
// dossiers intermédiaires.
func (o *OutDir) Artefact(rel ...string) (string, error) {
	p := filepath.Join(append([]string{o.Root, ArtefactsDir}, rel...)...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	return p, nil
}

// WriteFile écrit un fichier relatif au dossier de sortie.
func (o *OutDir) WriteFile(rel string, data []byte) error {
	p := o.Path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// WriteJSON écrit v en JSON indenté.
func (o *OutDir) WriteJSON(rel string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return o.WriteFile(rel, append(b, '\n'))
}

// Hashes calcule l'empreinte SHA-256 de tous les fichiers du dossier, sauf
// ceux dont le chemin relatif figure dans exclude.
func (o *OutDir) Hashes(exclude ...string) ([]FileHash, error) {
	skip := map[string]bool{}
	for _, e := range exclude {
		skip[e] = true
	}
	var out []FileHash
	err := filepath.WalkDir(o.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(o.Root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if skip[rel] {
			return nil
		}
		sum, size, err := HashFile(p)
		if err != nil {
			return err
		}
		out = append(out, FileHash{Path: rel, SHA256: sum, Size: size})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// HashFile renvoie le SHA-256 (hexadécimal) et la taille d'un fichier.
func HashFile(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// ArtefactDir crée et renvoie le dossier artefacts/.
func (o *OutDir) ArtefactDir() (string, error) {
	p := filepath.Join(o.Root, ArtefactsDir)
	return p, os.MkdirAll(p, 0o700)
}

// PruneArtefacts supprime artefacts/ s'il est resté vide.
func (o *OutDir) PruneArtefacts() {
	p := filepath.Join(o.Root, ArtefactsDir)
	if entries, err := os.ReadDir(p); err == nil && len(entries) == 0 {
		_ = os.Remove(p)
	}
}
