// Package audit tient le journal des actions de la console (§ 6) : qui,
// quand, depuis où, quelle cible, quel outil et quelle version, empreintes
// poussées et rapatriées. Journal JSON Lines chaîné par SHA-256 (paquet
// socle/journal, même principe que Scellé), écrit à la fois dans le dossier
// d'intervention (annexes/journal.jsonl) et dans geometre-data/journal/.
package audit

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sync"
	"time"

	"github.com/maxb1906/socle/v2/journal"

	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
)

// Logger écrit dans le journal du dossier et dans le journal global.
type Logger struct {
	mu       sync.Mutex
	journals []*journal.Journal
	Actor    string // technicien (référence) et compte Windows
	From     string // machine de la console
	RunID    string
}

// Open ouvre (ou reprend) les journaux ; globalDir peut être vide.
func Open(dossierFile, globalDir, technician, runID string) (*Logger, error) {
	l := &Logger{RunID: runID}
	host, _ := os.Hostname()
	l.From = host
	account := ""
	if u, err := user.Current(); err == nil {
		account = u.Username
	}
	switch {
	case technician != "" && account != "":
		l.Actor = technician + " (" + account + ")"
	case technician != "":
		l.Actor = technician
	default:
		l.Actor = account
	}
	if err := os.MkdirAll(filepath.Dir(dossierFile), 0o755); err != nil {
		return nil, err
	}
	j, err := journal.Open(dossierFile)
	if err != nil {
		return nil, err
	}
	l.journals = append(l.journals, j)
	if globalDir != "" {
		if err := os.MkdirAll(globalDir, 0o755); err == nil {
			p := filepath.Join(globalDir, "journal-"+time.Now().Format("2006")+".jsonl")
			if g, err := journal.Open(p); err == nil {
				l.journals = append(l.journals, g)
			} else {
				// Journal global altéré : il est conservé et un nouveau est ouvert à côté.
				p = filepath.Join(globalDir, fmt.Sprintf("journal-%s-%d.jsonl", time.Now().Format("2006"), time.Now().Unix()))
				if g, err := journal.Open(p); err == nil {
					l.journals = append(l.journals, g)
				}
			}
		}
	}
	return l, nil
}

// Log consigne une action.
func (l *Logger) Log(action string, m *orchestrator.Machine, j *orchestrator.Job, result string, detail map[string]string) {
	if l == nil {
		return
	}
	e := journal.Entry{Actor: l.Actor, From: l.From, Action: action, Result: result, Detail: map[string]string{"run_id": l.RunID}}
	for k, v := range detail {
		if v != "" {
			e.Detail[k] = v
		}
	}
	if m != nil {
		e.Target = m.Target.Host
		if m.Target.Local {
			e.Target = m.Target.Name + " (local)"
		}
	}
	if j != nil {
		e.Tool = j.Step.Tool
		if j.Version != "" {
			e.Tool += " " + j.Version
		}
		if j.Machine != "" && m == nil {
			e.Target = j.Machine
		}
		switch action {
		case "step_start", "push":
			e.SHA256 = j.SHA256
			if v := detail["sha256"]; v != "" {
				e.SHA256 = v
			}
		case "step_end":
			if j.Result != nil {
				e.Detail["artifacts"] = fmt.Sprint(len(j.Result.Artifacts))
			}
			if j.Err != "" {
				e.Detail["error"] = j.Err + " " + j.ErrDetail
			}
		}
		if p := detail["path"]; p != "" {
			e.Path = p
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, jn := range l.journals {
		_, _ = jn.Append(e)
	}
}

// Func renvoie le journal sous la forme attendue par l'orchestrateur.
func (l *Logger) Func() orchestrator.Audit { return l.Log }

// Close ferme les journaux.
func (l *Logger) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, j := range l.journals {
		_ = j.Close()
	}
	l.journals = nil
}
