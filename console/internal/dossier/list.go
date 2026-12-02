package dossier

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry est un dossier d'intervention de l'historique.
type Entry struct {
	ID           string `json:"id"` // chemin relatif à dossiers/, « / »
	Dir          string `json:"dir"`
	Intervention Intervention
}

// List renvoie les dossiers d'intervention de root, les plus récents d'abord.
func List(root string) []Entry {
	var out []Entry
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil //nolint:nilerr // dossier illisible : ignoré
		}
		b, err := os.ReadFile(filepath.Join(p, FileIntervention))
		if err != nil {
			return nil //nolint:nilerr // pas un dossier d'intervention
		}
		var iv Intervention
		if json.Unmarshal(b, &iv) != nil {
			return nil //nolint:nilerr // intervention illisible : ignorée
		}
		rel, _ := filepath.Rel(root, p)
		out = append(out, Entry{ID: filepath.ToSlash(rel), Dir: p, Intervention: iv})
		return filepath.SkipDir
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Intervention.Started.After(out[j].Intervention.Started) })
	return out
}

// Find renvoie le dossier d'identifiant id (chemin relatif, ou suffixe unique).
func Find(root, id string) *Entry {
	id = strings.Trim(filepath.ToSlash(id), "/")
	var match []Entry
	for _, e := range List(root) {
		if e.ID == id {
			return &e
		}
		if strings.HasSuffix(e.ID, "/"+id) || strings.HasSuffix(e.ID, id) {
			match = append(match, e)
		}
	}
	if len(match) == 1 {
		return &match[0]
	}
	return nil
}
