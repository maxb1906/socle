package safety

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/maxb1906/socle/v2/report"
)

// Journal consigne les actions en JSON Lines (une ligne par étape) et les
// garde en mémoire pour les inclure dans le rapport.
type Journal struct {
	mu      sync.Mutex
	path    string
	f       *os.File
	entries []report.Action
}

// DefaultDir renvoie le dossier des journaux : %LOCALAPPDATA%\Casse\journal
// sous Windows, $XDG_STATE_HOME ou ~/.local/state/casse/journal ailleurs.
func DefaultDir(suite string) string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, suite, "journal")
	}
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, suite, "journal")
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".local", "state", suite, "journal")
	}
	return filepath.Join(os.TempDir(), suite, "journal")
}

// OpenJournal ouvre (ou crée) le journal du jour pour un outil. Si dir est
// vide, DefaultDir est utilisé. En cas d'échec d'ouverture du fichier, le
// journal reste en mémoire seulement (jamais bloquant).
func OpenJournal(dir, suite, tool string) *Journal {
	if dir == "" {
		dir = DefaultDir(suite)
	}
	j := &Journal{}
	if err := os.MkdirAll(dir, 0o700); err == nil {
		p := filepath.Join(dir, tool+"-"+time.Now().Format("2006-01-02")+".jsonl")
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			j.f, j.path = f, p
		}
	}
	return j
}

// MemoryJournal crée un journal non persistant.
func MemoryJournal() *Journal { return &Journal{} }

// Path renvoie le fichier du journal (vide si en mémoire).
func (j *Journal) Path() string { return j.path }

// Write ajoute une entrée.
func (j *Journal) Write(e report.Action) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	j.entries = append(j.entries, e)
	if j.f != nil {
		b, _ := json.Marshal(e)
		_, _ = j.f.Write(append(b, '\n'))
		_ = j.f.Sync()
	}
}

// Entries renvoie une copie des entrées de la session.
func (j *Journal) Entries() []report.Action {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]report.Action(nil), j.entries...)
}

// Close ferme le fichier.
func (j *Journal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f != nil {
		err := j.f.Close()
		j.f = nil
		return err
	}
	return nil
}
