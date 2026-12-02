// Package local exécute les outils sur la machine de la console : « suite
// run » en processus enfant (sans fenêtre), événements NDJSON lus ligne à
// ligne, sorties directement dans le dossier d'intervention, données dans
// geometre-data/outils/<outil>.
package local

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/procutil"
)

// Runner ouvre des sessions locales.
type Runner struct {
	// DataDir renvoie le dossier --data de l'outil.
	DataDir func(tool string) string
	// WorkDir reçoit les fichiers de paramètres.
	WorkDir string
}

// Open implémente orchestrator.Runner (aucun préflight en local).
func (r *Runner) Open(ctx context.Context, m *orchestrator.Machine) (orchestrator.Session, error) {
	m.Arch = catalog.LocalArch()
	m.OS = runtime.GOOS
	return &session{r: r}, nil
}

type session struct{ r *Runner }

func (s *session) Arch() string                    { return catalog.LocalArch() }
func (s *session) Close(ctx context.Context) error { return nil }

// MaxStderr borne la sortie d'erreur conservée d'un outil.
const MaxStderr = 64 << 10

// Run exécute l'outil et relaie ses événements.
func (s *session) Run(ctx context.Context, j *orchestrator.Job, tool *catalog.Status, args []string, onEvent func(suite.Event)) (int, error) {
	// Intégrité vérifiée juste avant l'exécution.
	if tool.Entry != nil {
		if err := catalog.VerifyFile(tool.Path, tool.Entry); err != nil {
			return suite.ExitError, &orchestrator.KeyError{Key: "job.err.integrity", Detail: err.Error()}
		}
	}
	data := s.r.DataDir(j.Step.Tool)
	if err := os.MkdirAll(data, 0o755); err != nil {
		return suite.ExitError, err
	}
	full := append([]string{}, args...)
	full = append(full, "--out", j.OutDir, "--data", data)
	for i, a := range full {
		if a == orchestrator.ParamsToken {
			p, err := WriteParams(s.r.WorkDir, j)
			if err != nil {
				return suite.ExitError, err
			}
			defer func() { _ = os.Remove(p) }()
			full[i] = p
		}
	}
	return Exec(ctx, tool.Path, full, filepath.Dir(tool.Path), j, onEvent)
}

// WriteParams écrit les paramètres d'une étape dans dir (hors --out).
func WriteParams(dir string, j *orchestrator.Job) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	b, err := json.Marshal(j.Params)
	if err != nil {
		return "", err
	}
	name := strings.NewReplacer(`\`, "_", "/", "_").Replace(j.Rel) + ".params.json"
	p := filepath.Join(dir, name)
	return p, os.WriteFile(p, b, 0o600)
}

// Exec lance une commande « suite run » et relaie le flux NDJSON ; les
// lignes qui ne sont pas des événements valides sont journalisées. En cas
// d'annulation, l'outil reçoit d'abord une demande d'arrêt (résultat
// partiel), puis est tué après 15 s.
func Exec(ctx context.Context, exe string, args []string, dir string, j *orchestrator.Job, onEvent func(suite.Event)) (int, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	procutil.Hide(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return suite.ExitError, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &limited{w: &stderr, n: MaxStderr}
	if err := cmd.Start(); err != nil {
		return suite.ExitError, &orchestrator.KeyError{Key: "job.err.start", Detail: err.Error()}
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			interrupt(cmd.Process)
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				_ = cmd.Process.Kill()
			}
		case <-done:
		}
	}()
	Relay(stdout, onEvent)
	err = cmd.Wait()
	close(done)
	j.Stderr = stderr.String()
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if ok := asExit(err, &ee); ok {
		return ee.ExitCode(), nil
	}
	return suite.ExitError, err
}

// Relay lit un flux NDJSON d'outil et transmet chaque événement valide.
func Relay(r io.Reader, onEvent func(suite.Event)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		ev, err := suite.ParseEvent(line)
		if err != nil || ev == nil {
			msg := string(line)
			if len(msg) > 300 {
				msg = msg[:300] + "…"
			}
			onEvent(suite.Event{Type: suite.EvLog, TS: time.Now().UTC(), Level: suite.LevelWarn, Msg: msg})
			continue
		}
		onEvent(*ev)
	}
}

type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.n <= 0 {
		return len(p), nil
	}
	q := p
	if len(q) > l.n {
		q = q[:l.n]
	}
	l.n -= len(q)
	_, err := l.w.Write(q)
	return len(p), err
}

func asExit(err error, target **exec.ExitError) bool {
	return errors.As(err, target)
}
