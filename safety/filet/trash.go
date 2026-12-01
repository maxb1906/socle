package filet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultRetention est la durée de conservation par défaut de la corbeille.
const DefaultRetention = 7 * 24 * time.Hour

// Trash est la corbeille de l'outil : les dossiers et fichiers y sont
// déplacés (instantané sur le même volume) au lieu d'être supprimés.
type Trash struct {
	Root      string
	Retention time.Duration
}

// TrashItem est un élément de la corbeille.
type TrashItem struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Original string    `json:"original"`
	Stored   string    `json:"stored"`
	Moved    time.Time `json:"moved"`
	Size     int64     `json:"size"`
	Expires  time.Time `json:"expires"`
}

const itemFile = "item.json"

// ErrConflict signale que l'emplacement d'origine est de nouveau occupé.
var ErrConflict = errors.New("l'emplacement d'origine existe déjà")

// Put déplace path dans la corbeille.
func (t *Trash) Put(path, label string) (TrashItem, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return TrashItem{}, err
	}
	if _, err := os.Lstat(abs); err != nil {
		return TrashItem{}, err
	}
	now := time.Now()
	id := now.Format("20060102-150405.000000")
	id = strings.ReplaceAll(id, ".", "-")
	dir := filepath.Join(t.Root, now.Format("2006-01-02"), id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return TrashItem{}, err
	}
	size, _ := DirSize(abs)
	dest := filepath.Join(dir, filepath.Base(abs))
	if err := move(abs, dest); err != nil {
		_ = os.RemoveAll(dir)
		return TrashItem{}, err
	}
	ret := t.Retention
	if ret <= 0 {
		ret = DefaultRetention
	}
	item := TrashItem{ID: id, Label: label, Original: abs, Stored: dest, Moved: now, Size: size, Expires: now.Add(ret)}
	b, _ := json.MarshalIndent(item, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, itemFile), b, 0o600); err != nil {
		return item, err
	}
	return item, nil
}

// List renvoie les éléments présents, du plus récent au plus ancien.
func (t *Trash) List() ([]TrashItem, error) {
	var out []TrashItem
	matches, err := filepath.Glob(filepath.Join(t.Root, "*", "*", itemFile))
	if err != nil {
		return nil, err
	}
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		var it TrashItem
		if json.Unmarshal(b, &it) == nil && it.ID != "" {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Moved.After(out[j].Moved) })
	return out, nil
}

// Get renvoie un élément par identifiant.
func (t *Trash) Get(id string) (TrashItem, error) {
	items, err := t.List()
	if err != nil {
		return TrashItem{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return TrashItem{}, fmt.Errorf("élément %s absent de la corbeille", id)
}

// Restore remet un élément à son emplacement d'origine.
func (t *Trash) Restore(id string) (TrashItem, error) {
	it, err := t.Get(id)
	if err != nil {
		return it, err
	}
	if _, err := os.Lstat(it.Original); err == nil {
		return it, fmt.Errorf("%w : %s", ErrConflict, it.Original)
	}
	if err := os.MkdirAll(filepath.Dir(it.Original), 0o755); err != nil {
		return it, err
	}
	if err := move(it.Stored, it.Original); err != nil {
		return it, err
	}
	return it, os.RemoveAll(filepath.Dir(it.Stored))
}

// Delete supprime définitivement un élément.
func (t *Trash) Delete(id string) error {
	it, err := t.Get(id)
	if err != nil {
		return err
	}
	return removeAllForce(filepath.Dir(it.Stored))
}

// Expired renvoie les éléments dont la rétention est dépassée.
func (t *Trash) Expired(now time.Time) ([]TrashItem, error) {
	items, err := t.List()
	if err != nil {
		return nil, err
	}
	var out []TrashItem
	for _, it := range items {
		if now.After(it.Expires) {
			out = append(out, it)
		}
	}
	return out, nil
}

// move renomme, ou copie puis supprime si la source et la destination ne
// sont pas sur le même volume.
func move(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	var le *os.LinkError
	if !errors.As(err, &le) {
		return err
	}
	if cerr := copyTree(src, dst); cerr != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("déplacement impossible (%w), copie impossible : %w", err, cerr)
	}
	return removeAllForce(src)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		case info.Mode()&fs.ModeSymlink != 0:
			l, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(l, target) //nolint:gosec // copie d'un dossier de la corbeille vers son emplacement d'origine, lien recréé tel quel
		case info.Mode()&fs.ModeIrregular != 0:
			return nil // jonction ou point d'analyse : non copié
		}
		return CopyFile(p, target, info.Mode().Perm())
	})
}

// CopyFile copie un fichier (dossiers parents créés).
func CopyFile(src, dst string, perm fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// removeAllForce supprime un arbre en retirant au besoin l'attribut lecture
// seule des fichiers.
func removeAllForce(p string) error {
	if err := os.RemoveAll(p); err == nil {
		return nil
	}
	_ = filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err == nil {
			_ = os.Chmod(q, 0o700) //nolint:gosec // dossier de la corbeille de l'outil, retrait des attributs lecture seule
		}
		return nil
	})
	return os.RemoveAll(p)
}

// DirSize renvoie la taille totale d'un fichier ou d'un dossier (erreurs de
// lecture ignorées, liens non suivis).
func DirSize(p string) (int64, error) {
	var total int64
	err := filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // erreurs de lecture ignorées (documenté)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total, err
}
