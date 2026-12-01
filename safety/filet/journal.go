// Package safety implémente le garde-fou d'écriture commun de la suite :
// simulation (plan), confirmation, filet (point de restauration, export .reg,
// corbeille), journal JSON horodaté et annulation.
package filet

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Statuts d'une entrée de journal.
const (
	EntryDone    = "done"
	EntryFailed  = "failed"
	EntrySkipped = "skipped"
	EntryUndone  = "undone"
	EntryInfo    = "info"
)

// UndoInfo décrit comment annuler une action.
//
// Kind vaut :
//   - "trash" : Data["item"] = identifiant dans la corbeille ;
//   - "reg" : Data["file"] = export .reg à réimporter, Data["delete"] =
//     clé créée par l'action à supprimer (facultatif) ;
//   - "rename" : Data["from"] → Data["to"] a été renommé ; on renomme à
//     l'inverse ;
//   - autre valeur : annulation propre à l'outil.
type UndoInfo struct {
	Kind string            `json:"kind"`
	Data map[string]string `json:"data"`
}

// Entry est une ligne de journal.jsonl. Elle ne contient jamais de secret.
type Entry struct {
	ID         string    `json:"id"`
	Time       time.Time `json:"time"`
	Tool       string    `json:"tool"`
	Run        string    `json:"run"`    // identifiant de l'exécution
	Action     string    `json:"action"` // identifiant de l'action (profiles.delete…)
	Target     string    `json:"target"`
	Status     string    `json:"status"`
	Detail     string    `json:"detail,omitempty"`
	Error      string    `json:"error,omitempty"`
	Reversible bool      `json:"reversible"`
	Undo       *UndoInfo `json:"undo,omitempty"`
	Ref        string    `json:"ref,omitempty"` // entrée annulée (Status undone)
}

// Journal écrit les entrées dans journal.jsonl (dossier de sortie) et dans
// l'historique persistant de l'outil (pour « undo » lors d'une exécution
// ultérieure).
type Journal struct {
	mu      sync.Mutex
	tool    string
	run     string
	paths   []string
	seq     int
	entries []Entry
}

// NewJournal crée un journal. Les chemins vides sont ignorés ; les dossiers
// parents sont créés.
func NewJournal(tool string, paths ...string) (*Journal, error) {
	j := &Journal{tool: tool, run: time.Now().Format("20060102-150405")}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return nil, err
		}
		j.paths = append(j.paths, p)
	}
	return j, nil
}

// Run renvoie l'identifiant de l'exécution.
func (j *Journal) Run() string { return j.run }

// Record complète (ID, heure, outil) et écrit une entrée.
func (j *Journal) Record(e Entry) (Entry, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.seq++
	e.ID = fmt.Sprintf("%s-%03d", j.run, j.seq)
	e.Time = time.Now()
	e.Tool = j.tool
	e.Run = j.run
	b, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	for _, p := range j.paths {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return e, err
		}
		_, werr := f.Write(append(b, '\n'))
		cerr := f.Close()
		if werr != nil {
			return e, werr
		}
		if cerr != nil {
			return e, cerr
		}
	}
	j.entries = append(j.entries, e)
	return e, nil
}

// Entries renvoie les entrées écrites pendant cette exécution.
func (j *Journal) Entries() []Entry {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]Entry(nil), j.entries...)
}

// ReadEntries lit un fichier JSONL d'entrées (lignes invalides ignorées).
func ReadEntries(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.ID != "" {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// HistoryItem est une entrée de l'historique avec son état d'annulation.
type HistoryItem struct {
	Entry
	Undone bool `json:"undone"`
}

// History lit l'historique persistant et marque les entrées déjà annulées.
// Les entrées sont renvoyées de la plus récente à la plus ancienne.
func History(path string) ([]HistoryItem, error) {
	entries, err := ReadEntries(path)
	if err != nil {
		return nil, err
	}
	undone := map[string]bool{}
	for _, e := range entries {
		if e.Status == EntryUndone && e.Ref != "" {
			undone[e.Ref] = true
		}
	}
	var out []HistoryItem
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Status == EntryUndone {
			continue
		}
		out = append(out, HistoryItem{Entry: e, Undone: undone[e.ID]})
	}
	return out, nil
}

// FindHistory cherche une entrée de l'historique par identifiant.
func FindHistory(path, id string) (HistoryItem, error) {
	items, err := History(path)
	if err != nil {
		return HistoryItem{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return HistoryItem{}, fmt.Errorf("entrée %s introuvable dans l'historique", id)
}
