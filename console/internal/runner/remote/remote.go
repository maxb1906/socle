// Package remote exécute les outils sur d'autres machines par PowerShell
// Remoting (WinRM), piloté par la console : un processus powershell.exe par
// cible, script embarqué (session.ps1), Kerberos de la session courante
// (aucun mot de passe manipulé), HTTPS préféré, NTLM seulement sur
// acceptation explicite, jamais de CredSSP, aucun agent ni service installé.
//
// Déroulé par cible (§ 5.3) : préflight, poussée des seuls exe nécessaires
// (SHA-256 vérifié à l'arrivée), exécution de « suite run » avec événements
// relayés en direct, rapatriement de --out, nettoyage du dossier de travail
// (y compris en cas d'échec ou d'annulation), fermeture de la session.
package remote

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/procutil"
	"github.com/maxb1906/socle/v2/console/internal/runner/local"
	"github.com/maxb1906/socle/v2/suite"
)

// Script est le script de session embarqué.
//
//go:embed session.ps1
var Script []byte

// Credential est un compte explicite (hors domaine), gardé en mémoire
// uniquement et transmis au script par son entrée standard.
type Credential struct {
	User     string
	Password string
}

// Options règle l'exécution distante.
type Options struct {
	// Shell lance le script : par défaut Windows PowerShell 5.1 de System32.
	Shell []string
	// WorkDir reçoit le script (machine de la console).
	WorkDir    string
	RemoteRoot string
	RunID      string
	NTLM       bool
	HTTPSOnly  bool
	Keep       bool // --keep-remote (débogage)
	Credential *Credential
	// Console décrit la console pour l'empreinte transmise à Scellé.
	ConsoleHost string
	ConsoleUser string
}

// Runner ouvre des sessions distantes.
type Runner struct {
	Opt Options
	// Audit consigne les poussées et rapatriements dans le journal.
	Audit  orchestrator.Audit
	once   sync.Once
	script string
	err    error
}

// SetAudit branche le journal des actions (bilan.AuditSetter).
func (r *Runner) SetAudit(a orchestrator.Audit) { r.Audit = a }

// DefaultShell renvoie la commande de Windows PowerShell 5.1.
func DefaultShell() []string {
	ps := "powershell.exe"
	if root := os.Getenv("SystemRoot"); root != "" {
		ps = filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	}
	return []string{ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}
}

// scriptPath écrit le script embarqué dans le dossier de travail.
func (r *Runner) scriptPath() (string, error) {
	r.once.Do(func() {
		sum := sha256.Sum256(Script)
		if err := os.MkdirAll(r.Opt.WorkDir, 0o755); err != nil {
			r.err = err
			return
		}
		r.script = filepath.Join(r.Opt.WorkDir, "geometre-session-"+hex.EncodeToString(sum[:4])+".ps1")
		// BOM UTF-8 : sans lui, Windows PowerShell 5.1 lit le script en ANSI.
		body := append([]byte("\xef\xbb\xbf"), Script...)
		if b, err := os.ReadFile(r.script); err == nil && bytes.Equal(b, body) {
			return
		}
		r.err = os.WriteFile(r.script, body, 0o644)
	})
	return r.script, r.err
}

// msg est une réponse du script (« @@G <json> »).
type msg struct {
	Op     string `json:"op"`
	OK     bool   `json:"ok"`
	Key    string `json:"key"`
	Detail string `json:"detail"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	At     string `json:"at"`
	raw    []byte
}

type session struct {
	r      *Runner
	m      *orchestrator.Machine
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	ctrl   chan msg
	exit   chan int
	done   chan struct{}
	stderr syncBuffer
	mu     sync.Mutex
	onLine func([]byte)
	pushed map[string]msg
	arch   string
	opened time.Time
	broken bool
	closed bool
	trace  io.Closer
}

// Open lance le processus PowerShell de la cible et fait le préflight.
func (r *Runner) Open(ctx context.Context, m *orchestrator.Machine) (orchestrator.Session, error) {
	pre, s, err := r.start(ctx, m)
	m.Preflight = pre
	if err != nil {
		if s != nil {
			s.kill()
		}
		return nil, err
	}
	return s, nil
}

// Preflight fait seulement le préflight d'une machine (commande preflight).
func (r *Runner) Preflight(ctx context.Context, m *orchestrator.Machine) (*orchestrator.Preflight, error) {
	pre, s, err := r.start(ctx, m)
	if s != nil {
		_ = s.Close(ctx)
	}
	return pre, err
}

func (r *Runner) start(ctx context.Context, m *orchestrator.Machine) (*orchestrator.Preflight, *session, error) {
	script, err := r.scriptPath()
	if err != nil {
		return nil, nil, err
	}
	shell := r.Opt.Shell
	if len(shell) == 0 {
		shell = DefaultShell()
	}
	root := r.Opt.RemoteRoot
	if root == "" {
		root = `C:\ProgramData\` + edition.Current().Dir
	}
	args := append(append([]string{}, shell[1:]...), script, "-Computer", m.Target.Host, "-RunId", r.Opt.RunID, "-RemoteRoot", root)
	if r.Opt.NTLM {
		args = append(args, "-AllowNTLM")
	}
	if r.Opt.HTTPSOnly {
		args = append(args, "-HttpsOnly")
	}
	if r.Opt.Keep {
		args = append(args, "-KeepRemote")
	}
	s := &session{r: r, m: m, ctrl: make(chan msg, 16), exit: make(chan int, 1), done: make(chan struct{}), pushed: map[string]msg{}, opened: time.Now().UTC()}
	s.cmd = exec.Command(shell[0], args...)
	procutil.Hide(s.cmd)
	s.cmd.Stderr = r.traceWriter(m, s)
	if s.stdin, err = s.cmd.StdinPipe(); err != nil {
		return nil, nil, err
	}
	stdout, err := s.cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := s.cmd.Start(); err != nil {
		return nil, nil, &orchestrator.KeyError{Key: "preflight.powershell", Detail: err.Error()}
	}
	go s.read(stdout)
	if _, err := s.wait(ctx, "ready", time.Minute); err != nil {
		return nil, s, err
	}
	if c := r.Opt.Credential; c != nil {
		if err := s.send(map[string]any{"op": "cred", "user": c.User, "pass": c.Password}); err != nil {
			return nil, s, err
		}
		if _, err := s.wait(ctx, "cred", 30*time.Second); err != nil {
			return nil, s, err
		}
	}
	if err := s.send(map[string]any{"op": "preflight"}); err != nil {
		return nil, s, err
	}
	resp, err := s.wait(ctx, "preflight", 3*time.Minute)
	if err != nil {
		return nil, s, err
	}
	var pre orchestrator.Preflight
	if err := json.Unmarshal(resp.raw, &pre); err != nil {
		return nil, s, err
	}
	if pre.Host == "" {
		pre.Host = m.Target.Host
	}
	m.OS = pre.OS
	s.arch = pre.Arch
	if !pre.OK {
		for _, c := range pre.Checks {
			if !c.OK {
				return &pre, s, &orchestrator.KeyError{Key: c.Key, Detail: c.Detail}
			}
		}
		return &pre, s, &orchestrator.KeyError{Key: "preflight.remote.fail"}
	}
	return &pre, s, nil
}

// read distribue les lignes du script : réponses, événements d'outil, code de sortie.
func (s *session) read(r io.Reader) {
	defer close(s.done)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	for sc.Scan() {
		line := sc.Bytes()
		switch {
		case bytes.HasPrefix(line, []byte("@@G ")):
			var m msg
			raw := append([]byte(nil), line[4:]...)
			if err := json.Unmarshal(raw, &m); err != nil {
				// Réponse indécodable : erreur de protocole immédiate (plutôt
				// qu'une attente jusqu'au délai).
				d := string(raw)
				if len(d) > 300 {
					d = d[:300]
				}
				m = msg{Op: "error", Key: "job.err.protocol", Detail: err.Error() + ": " + d}
			}
			m.raw = raw
			s.ctrl <- m
		case bytes.HasPrefix(line, []byte("@@T ")):
			s.mu.Lock()
			cb := s.onLine
			s.mu.Unlock()
			if cb != nil {
				cb(append([]byte(nil), line[4:]...))
			}
		case bytes.HasPrefix(line, []byte("@@EXIT ")):
			n, err := strconv.Atoi(strings.TrimSpace(string(line[7:])))
			if err != nil {
				n = suite.ExitError
			}
			select {
			case s.exit <- n:
			default:
			}
		}
	}
}

func (s *session) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.stdin.Write(append(b, '\n'))
	return err
}

// ErrBroken : le processus PowerShell s'est arrêté.
var ErrBroken = errors.New("powershell session ended")

func (s *session) wait(ctx context.Context, op string, timeout time.Duration) (msg, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case m := <-s.ctrl:
			if m.Op != op && m.Op != "error" {
				continue
			}
			if !m.OK && m.Op != "preflight" {
				return m, &orchestrator.KeyError{Key: firstNonEmpty(m.Key, "job.err.remote_run"), Detail: m.Detail}
			}
			return m, nil
		case <-ctx.Done():
			s.broken = true
			return msg{}, ctx.Err()
		case <-t.C:
			s.broken = true
			return msg{}, &orchestrator.KeyError{Key: "job.err.remote_timeout", Detail: op}
		case <-s.done:
			s.broken = true
			return msg{}, &orchestrator.KeyError{Key: "job.err.remote_ended", Detail: strings.TrimSpace(lastLines(s.stderr.String(), 3))}
		}
	}
}

func (s *session) Arch() string { return s.arch }

// footprint décrit, pour Scellé, ce que la console a laissé sur la machine.
func (s *session) footprint(dst string, push msg) []any {
	u, h := s.r.Opt.ConsoleUser, s.r.Opt.ConsoleHost
	pre := s.m.Preflight
	transport, auth := "", ""
	if pre != nil {
		transport, auth = pre.Transport, pre.Auth
	}
	return []any{
		fmt.Sprintf("Console "+edition.Current().Name+" : session PowerShell Remoting (WinRM %s, %s) ouverte le %s par %s depuis %s ; ouverture de session réseau (type 3) consignée par Windows si l'audit est actif.", transport, auth, s.opened.Format(time.RFC3339), u, h),
		fmt.Sprintf("Console "+edition.Current().Name+" : dossier de travail créé %s (supprimé à la fin de l'intervention).", filepath.Dir(filepath.Dir(dst))),
		fmt.Sprintf("Console "+edition.Current().Name+" : exécutable poussé %s (SHA-256 %s) le %s.", push.Path, push.SHA256, push.At),
	}
}

// Run pousse l'exe (une fois par session), exécute l'étape et rapatrie --out.
func (s *session) Run(ctx context.Context, j *orchestrator.Job, tool *catalog.Status, args []string, onEvent func(suite.Event)) (int, error) {
	if s.broken {
		return suite.ExitError, &orchestrator.KeyError{Key: "job.err.remote_ended"}
	}
	if tool.Entry == nil {
		return suite.ExitError, &orchestrator.KeyError{Key: "job.err.integrity", Detail: "no manifest entry"}
	}
	// Intégrité locale revérifiée avant chaque poussée.
	if err := catalog.VerifyFile(tool.Path, tool.Entry); err != nil {
		return suite.ExitError, &orchestrator.KeyError{Key: "job.err.integrity", Detail: err.Error()}
	}
	dst := "bin/" + filepath.Base(tool.Path)
	push, ok := s.pushed[dst]
	if !ok {
		if err := s.send(map[string]any{"op": "push", "src": tool.Path, "dst": dst, "sha256": tool.Entry.SHA256}); err != nil {
			return suite.ExitError, err
		}
		var err error
		if push, err = s.wait(ctx, "pushed", 10*time.Minute); err != nil {
			return s.failed(err)
		}
		s.pushed[dst] = push
		s.log("push", j, map[string]string{"path": push.Path, "sha256": push.SHA256})
	}
	params := map[string]any{}
	for k, v := range j.Params {
		params[k] = v
	}
	if j.Step.Tool == "scelle" {
		params["console_footprint"] = s.footprint(push.Path, push)
	}
	pj, err := json.Marshal(params)
	if err != nil {
		return suite.ExitError, err
	}
	s.mu.Lock()
	s.onLine = func(line []byte) { local.Relay(bytes.NewReader(append(line, '\n')), onEvent) }
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.onLine = nil
		s.mu.Unlock()
	}()
	if err := s.send(map[string]any{"op": "run", "tool": j.Step.Tool, "key": j.Key, "exe": dst, "args": args, "params": string(pj)}); err != nil {
		return suite.ExitError, err
	}
	if _, err := s.wait(ctx, "started", 2*time.Minute); err != nil {
		return s.failed(err)
	}
	exit := suite.ExitError
	select {
	case exit = <-s.exit:
	case <-ctx.Done():
		s.broken = true
		return s.failed(ctx.Err())
	case <-s.done:
		s.broken = true
		return s.failed(&orchestrator.KeyError{Key: "job.err.remote_ended", Detail: lastLines(s.stderr.String(), 3)})
	}
	if _, err := s.wait(ctx, "ran", time.Minute); err != nil {
		return s.failed(err)
	}
	if err := s.send(map[string]any{"op": "fetch", "key": j.Key, "dst": j.OutDir}); err != nil {
		return exit, err
	}
	if _, err := s.wait(ctx, "fetched", 30*time.Minute); err != nil {
		return s.failed(err)
	}
	s.log("fetch", j, map[string]string{"dst": j.Rel})
	return exit, nil
}

func (s *session) failed(err error) (int, error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return suite.ExitInterrupted, &orchestrator.KeyError{Key: "job.err.cancelled"}
	}
	return suite.ExitError, err
}

func (s *session) log(action string, j *orchestrator.Job, detail map[string]string) {
	if a := s.r.Audit; a != nil {
		a(action, s.m, j, "ok", detail)
	}
}

// Close nettoie le dossier de travail distant et ferme la session ; après
// une annulation ou une erreur, un nouveau processus arrête les outils et
// nettoie.
func (s *session) Close(ctx context.Context) error {
	if s.closed {
		return nil
	}
	s.closed = true
	if !s.broken {
		if err := s.send(map[string]any{"op": "cleanup"}); err == nil {
			_, err = s.wait(ctx, "cleaned", 3*time.Minute)
			s.kill()
			if err == nil {
				return nil
			}
		}
	}
	s.kill()
	return s.r.abort(ctx, s.m)
}

func (s *session) kill() {
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.stdin.Close()
		select {
		case <-s.done:
		case <-time.After(2 * time.Second):
			_ = s.cmd.Process.Kill()
		}
		_ = s.cmd.Wait()
	}
	if s.trace != nil {
		_ = s.trace.Close()
	}
}

// abort arrête les outils restés actifs et nettoie, depuis un nouveau processus.
func (r *Runner) abort(_ context.Context, m *orchestrator.Machine) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	_, s, err := r.startRaw(ctx, m)
	if err != nil {
		return err
	}
	defer s.kill()
	if err := s.send(map[string]any{"op": "abort"}); err != nil {
		return err
	}
	_, err = s.wait(ctx, "cleaned", 3*time.Minute)
	return err
}

// startRaw lance le script sans préflight (abandon).
func (r *Runner) startRaw(ctx context.Context, m *orchestrator.Machine) (*orchestrator.Preflight, *session, error) {
	script, err := r.scriptPath()
	if err != nil {
		return nil, nil, err
	}
	shell := r.Opt.Shell
	if len(shell) == 0 {
		shell = DefaultShell()
	}
	root := firstNonEmpty(r.Opt.RemoteRoot, `C:\ProgramData\`+edition.Current().Dir)
	args := append(append([]string{}, shell[1:]...), script, "-Computer", m.Target.Host, "-RunId", r.Opt.RunID, "-RemoteRoot", root)
	if r.Opt.NTLM {
		args = append(args, "-AllowNTLM")
	}
	if r.Opt.Keep {
		args = append(args, "-KeepRemote")
	}
	s := &session{r: r, m: m, ctrl: make(chan msg, 16), exit: make(chan int, 1), done: make(chan struct{}), pushed: map[string]msg{}}
	s.cmd = exec.Command(shell[0], args...)
	procutil.Hide(s.cmd)
	s.cmd.Stderr = &s.stderr
	if s.stdin, err = s.cmd.StdinPipe(); err != nil {
		return nil, nil, err
	}
	stdout, err := s.cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := s.cmd.Start(); err != nil {
		return nil, nil, err
	}
	go s.read(stdout)
	if _, err := s.wait(ctx, "ready", time.Minute); err != nil {
		return nil, s, err
	}
	if c := r.Opt.Credential; c != nil {
		_ = s.send(map[string]any{"op": "cred", "user": c.User, "pass": c.Password})
		if _, err := s.wait(ctx, "cred", 30*time.Second); err != nil {
			return nil, s, err
		}
	}
	return nil, s, nil
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " / ")
}

// traceWriter ajoute la trace du script (sortie d'erreur) au journal de
// diagnostic de la cible, dans le dossier de travail de la console.
func (r *Runner) traceWriter(m *orchestrator.Machine, s *session) io.Writer {
	name := "session-" + orchestrator.SafeName(m.Target.Host) + ".log"
	f, err := os.OpenFile(filepath.Join(r.Opt.WorkDir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return &s.stderr
	}
	fmt.Fprintf(f, "--- %s %s\n", time.Now().UTC().Format(time.RFC3339), r.Opt.RunID)
	s.trace = f
	return io.MultiWriter(&s.stderr, f)
}

// syncBuffer est un tampon sûr en accès concurrent (stderr du processus).
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.b.Len() > 64<<10 {
		return len(p), nil
	}
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Supported indique si l'exécution distante est possible depuis cette machine.
func Supported() bool { return runtime.GOOS == "windows" }
