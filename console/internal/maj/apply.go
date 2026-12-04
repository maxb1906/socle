package maj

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

// rename est remplaçable par les tests (échec de bascule simulé).
var rename = os.Rename

// Record est maj.json, écrit dans le dossier de sauvegarde.
type Record struct {
	From     string    `json:"from"`
	To       string    `json:"to"`
	Time     time.Time `json:"time"`
	Source   string    `json:"source"`
	Replaced []string  `json:"replaced"` // fichiers de tête remplacés (sauvegardés)
	Added    []string  `json:"added"`    // fichiers de tête ajoutés
	Outils   bool      `json:"outils"`   // outils/ sauvegardé
}

// RecordFile est le nom du descriptif d'une sauvegarde.
const RecordFile = "maj.json"

// BackupRoot renvoie <console>-data/maj.
func BackupRoot(dataDir string) string { return filepath.Join(dataDir, "maj") }

// Apply bascule l'installation de root (dossier de la suite) vers le bundle
// du plan vérifié ; sauvegarde dans <dataDir>/maj/<horodatage>. En cas
// d'échec à mi-chemin, l'état précédent est restauré. Renvoie le dossier de
// sauvegarde.
func Apply(pl *Plan, root, dataDir string, now time.Time) (string, error) {
	if pl == nil || !pl.OK || pl.src == nil {
		return "", errors.New("plan non vérifié")
	}
	staging := filepath.Join(root, ".maj-"+now.Format("20060102-150405"))
	_ = os.RemoveAll(staging)
	if err := extract(pl.src, staging); err != nil {
		_ = os.RemoveAll(staging)
		return "", fmt.Errorf("extraction : %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()
	backup := filepath.Join(BackupRoot(dataDir), now.Format("20060102-150405"))
	if err := os.MkdirAll(backup, 0o755); err != nil {
		return "", err
	}
	rec := Record{From: pl.From, To: pl.To, Time: now.UTC(), Source: pl.Source}
	undo := func(cause error) (string, error) {
		_ = writeRecord(backup, rec)
		if rerr := restore(root, backup, rec); rerr != nil {
			return backup, fmt.Errorf("%w ; restauration incomplète : %w (sauvegarde : %s)", cause, rerr, backup)
		}
		_ = os.RemoveAll(backup)
		return "", cause
	}
	// 1. outils/
	cur := filepath.Join(root, "outils")
	if _, err := os.Stat(cur); err == nil {
		if err := rename(cur, filepath.Join(backup, "outils")); err != nil {
			_ = os.RemoveAll(backup)
			return "", fmt.Errorf("sauvegarde de outils : %w", err)
		}
		rec.Outils = true
	}
	if err := rename(filepath.Join(staging, "outils"), cur); err != nil {
		return undo(fmt.Errorf("mise en place de outils : %w", err))
	}
	// 2. fichiers de tête (consoles, README, LICENSE…).
	ents, err := os.ReadDir(staging)
	if err != nil {
		return undo(err)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		dst := filepath.Join(root, name)
		if _, err := os.Stat(dst); err == nil {
			if err := copyFile(dst, filepath.Join(backup, name)); err != nil {
				return undo(fmt.Errorf("sauvegarde de %s : %w", name, err))
			}
			rec.Replaced = append(rec.Replaced, name)
			if err := moveAside(dst); err != nil {
				return undo(fmt.Errorf("%s : %w", name, err))
			}
		} else {
			rec.Added = append(rec.Added, name)
		}
		if err := rename(filepath.Join(staging, name), dst); err != nil {
			return undo(fmt.Errorf("mise en place de %s : %w", name, err))
		}
	}
	if err := writeRecord(backup, rec); err != nil {
		return backup, err
	}
	prune(dataDir)
	return backup, nil
}

// moveAside écarte un fichier à remplacer : un exe (peut-être en cours
// d'exécution, ce que Windows permet de renommer) devient « .old », les
// autres sont supprimés.
func moveAside(p string) error {
	if !strings.HasSuffix(strings.ToLower(p), ".exe") {
		return os.Remove(p)
	}
	old := p + ".old"
	for i := 2; ; i++ {
		if _, err := os.Stat(old); errors.Is(err, fs.ErrNotExist) {
			break
		}
		if os.Remove(old) == nil {
			break
		}
		old = fmt.Sprintf("%s.old%d", p, i)
	}
	return rename(p, old)
}

func writeRecord(dir string, r Record) error {
	b, _ := json.MarshalIndent(r, "", "  ")
	return os.WriteFile(filepath.Join(dir, RecordFile), append(b, '\n'), 0o644) //nolint:gosec // G703 : dossier de sauvegarde de la console
}

// restore remet l'installation de root dans l'état de la sauvegarde.
func restore(root, backup string, rec Record) error {
	var errs []error
	if rec.Outils {
		cur := filepath.Join(root, "outils")
		trash := filepath.Join(root, ".maj-annule-"+time.Now().Format("150405.000"))
		if _, err := os.Stat(cur); err == nil {
			if err := rename(cur, trash); err != nil {
				errs = append(errs, err)
			}
		}
		if err := rename(filepath.Join(backup, "outils"), cur); err != nil {
			errs = append(errs, err)
		}
		_ = os.RemoveAll(trash)
	}
	for _, name := range rec.Added {
		p := filepath.Join(root, name)
		if _, err := os.Stat(p); err == nil {
			if err := moveAside(p); err != nil {
				errs = append(errs, err)
			}
		}
	}
	for _, name := range rec.Replaced {
		p := filepath.Join(root, name)
		if _, err := os.Stat(p); err == nil {
			if err := moveAside(p); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if err := copyFile(filepath.Join(backup, name), p); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Backups renvoie les sauvegardes (les plus récentes d'abord).
func Backups(dataDir string) []Record {
	ents, _ := os.ReadDir(BackupRoot(dataDir))
	var out []Record
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(BackupRoot(dataDir), e.Name(), RecordFile))
		if err != nil {
			continue
		}
		var r Record
		if json.Unmarshal(b, &r) == nil {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

func latest(dataDir string) (string, *Record) {
	ents, _ := os.ReadDir(BackupRoot(dataDir))
	names := []string{}
	for _, e := range ents {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, n := range names {
		dir := filepath.Join(BackupRoot(dataDir), n)
		b, err := os.ReadFile(filepath.Join(dir, RecordFile))
		if err != nil {
			continue
		}
		var r Record
		if json.Unmarshal(b, &r) == nil {
			return dir, &r
		}
	}
	return "", nil
}

// Rollback restaure la dernière sauvegarde ; renvoie son descriptif.
func Rollback(root, dataDir string) (*Record, error) {
	dir, rec := latest(dataDir)
	if rec == nil {
		return nil, errors.New("aucune sauvegarde de mise à jour")
	}
	if err := restore(root, dir, *rec); err != nil {
		return rec, err
	}
	return rec, os.RemoveAll(dir)
}

// Cleanup supprime, au démarrage de la console, les exe écartés (« .old »)
// et les dossiers d'extraction abandonnés.
func Cleanup(root string) {
	m, _ := filepath.Glob(filepath.Join(root, "*.exe.old*"))
	for _, p := range m {
		_ = os.Remove(p)
	}
	d, _ := filepath.Glob(filepath.Join(root, ".maj-*"))
	for _, p := range d {
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > time.Hour {
			_ = os.RemoveAll(p)
		}
	}
}

func prune(dataDir string) {
	ents, _ := os.ReadDir(BackupRoot(dataDir))
	var names []string
	for _, e := range ents {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, n := range names[min(len(names), Keep):] {
		_ = os.RemoveAll(filepath.Join(BackupRoot(dataDir), n))
	}
}

func extract(src *Source, dst string) error {
	for _, f := range src.Files {
		if !safeName(f) {
			return fmt.Errorf("chemin dangereux : %q", f)
		}
		p := filepath.Join(dst, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		in, err := src.FS.Open(f)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755) //nolint:gosec // G302/G304 : exe extraits dans le dossier de la suite
		if err != nil {
			_ = in.Close()
			return err
		}
		_, err = io.Copy(out, in) //nolint:gosec // G110 : taille totale bornée à l'ouverture (MaxTotal)
		_ = in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // G304 : fichiers de la suite
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755) //nolint:gosec // G302/G304 : idem
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
