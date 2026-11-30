package suite

import (
	"encoding/json"
	"io"
	"sync"
	"time"
)

// Types d'événements NDJSON (une ligne JSON par événement sur la sortie standard).
const (
	EvStart    = "start"
	EvPhase    = "phase"
	EvProgress = "progress"
	EvLog      = "log"
	EvFinding  = "finding"
	EvEnd      = "end"
)

// Niveaux de journal des événements log.
const (
	LevelDebug = "debug"
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Event est un événement du flux NDJSON. Seuls les champs propres au type
// sont renseignés.
type Event struct {
	Type string    `json:"type"`
	TS   time.Time `json:"ts"`
	// start
	Tool    string `json:"tool,omitempty"`
	Version string `json:"version,omitempty"`
	Profile string `json:"profile,omitempty"`
	RunID   string `json:"run_id,omitempty"`
	// phase
	Phase string `json:"phase,omitempty"`
	Label *Text  `json:"label,omitempty"`
	// progress (0-100)
	Pct *int `json:"pct,omitempty"`
	// log
	Level string `json:"level,omitempty"`
	Msg   string `json:"msg,omitempty"`
	// finding
	Finding *Finding `json:"finding,omitempty"`
	// end
	Status Status `json:"status,omitempty"`
	Exit   *int   `json:"exit,omitempty"`
}

// Emitter écrit les événements NDJSON ; sûr en accès concurrent. Un Emitter
// nil n'écrit rien.
type Emitter struct {
	mu   sync.Mutex
	w    io.Writer
	now  func() time.Time
	last int
	tap  func(Event)
}

// NewEmitter écrit sur w (nil : aucun événement).
func NewEmitter(w io.Writer) *Emitter {
	return &Emitter{w: w, now: time.Now, last: -1}
}

// Tap enregistre une fonction appelée pour chaque événement (tests, journal).
func (e *Emitter) Tap(f func(Event)) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.tap = f
	e.mu.Unlock()
}

// Emit écrit un événement (horodaté s'il ne l'est pas).
func (e *Emitter) Emit(ev Event) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if ev.TS.IsZero() {
		ev.TS = e.now().UTC()
	}
	if e.tap != nil {
		e.tap(ev)
	}
	if e.w == nil {
		return
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	b = append(b, '\n')
	_, _ = e.w.Write(b)
}

// Phase annonce une étape (id stable + libellé FR/EN).
func (e *Emitter) Phase(id string, label Text) {
	e.Emit(Event{Type: EvPhase, Phase: id, Label: &label})
}

// Progress publie l'avancement (borné à 0-100, jamais en recul).
func (e *Emitter) Progress(pct int) {
	if e == nil {
		return
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	e.mu.Lock()
	if pct <= e.last {
		e.mu.Unlock()
		return
	}
	e.last = pct
	e.mu.Unlock()
	e.Emit(Event{Type: EvProgress, Pct: &pct})
}

// Log publie une ligne de journal.
func (e *Emitter) Log(level, msg string) {
	e.Emit(Event{Type: EvLog, Level: level, Msg: msg})
}

// Info publie une ligne de journal de niveau info.
func (e *Emitter) Info(msg string) { e.Log(LevelInfo, msg) }

// Warn publie une ligne de journal de niveau warn.
func (e *Emitter) Warn(msg string) { e.Log(LevelWarn, msg) }

// Finding publie un point d'attention dès qu'il est connu.
func (e *Emitter) Finding(f Finding) {
	e.Emit(Event{Type: EvFinding, Finding: &f})
}
