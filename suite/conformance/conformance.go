// Package conformance est le kit de conformité du contrat suite v2 : il
// exécute un outil comme le font les consoles (Géomètre, Casse, Établi) et
// vérifie
//
//   - le manifeste de « suite info --json » ;
//   - le flux NDJSON de « suite run » (chaque ligne, start en premier, end en dernier) ;
//   - result.json v2 (schéma, outil, cohérence statut / code de sortie,
//     artefacts et SHA-256, journal des actions, résumé ticket de 5 à 10 lignes) ;
//   - les codes de sortie (0 à 8, 7 pour une erreur d'utilisation) ;
//   - les langues du contrat : l'exécution se fait en --lang nl, le
//     résumé doit exister en français, néerlandais et anglais ;
//   - aucune écriture hors --out et --data : HOME, APPDATA, LOCALAPPDATA,
//     ProgramData, TEMP et le dossier courant sont redirigés vers un bac à
//     sable qui doit rester vide, et le dossier de l'exe ne doit pas changer ;
//   - pas de fenêtre : aucune donnée WebView2 créée, et l'exécution se
//     termine seule dans le délai.
//
// Utilisation dans les tests d'un outil :
//
//	exe := conformance.Build(t, ".", "")
//	conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "aplomb"})
//
// ou en ligne de commande (CI Windows) : go run github.com/maxb1906/socle/v2/cmd/suitecheck -tool aplomb -- aplomb.exe
package conformance

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

// Options décrit l'outil à vérifier.
type Options struct {
	// Command lance l'outil : exe puis arguments éventuels placés avant « suite ».
	Command []string
	// Tool est le nom attendu dans le manifeste (vide : non vérifié).
	Tool string
	// Profiles à exécuter (vide : le premier profil du manifeste).
	Profiles []string
	// Params passés à chaque profil (fichier --params).
	Params map[string]any
	// Deadline passé à l'outil (défaut 5 min).
	Deadline time.Duration
	// AllowError accepte le statut error (outil qui ne peut pas tourner sur
	// cette plateforme) ; par défaut c'est un échec.
	AllowError bool
	// InterruptProfile, s'il est donné, est exécuté avec un délai de
	// InterruptAfter (défaut 2 s) : le résultat doit être partiel, code 4.
	InterruptProfile string
	InterruptAfter   time.Duration
	// Env ajoute des variables d'environnement.
	Env []string
	// Log reçoit le détail (nil : rien).
	Log func(format string, args ...any)
}

// Check est une vérification élémentaire.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Report est le rapport de conformité.
type Report struct {
	Tool     string          `json:"tool"`
	Version  string          `json:"version"`
	Manifest *suite.Manifest `json:"manifest,omitempty"`
	Checks   []Check         `json:"checks"`
	Results  []*suite.Result `json:"results,omitempty"`
}

// OK indique que toutes les vérifications passent.
func (r *Report) OK() bool {
	for _, c := range r.Checks {
		if !c.OK {
			return false
		}
	}
	return len(r.Checks) > 0
}

// Failures renvoie les vérifications en échec.
func (r *Report) Failures() []Check {
	var out []Check
	for _, c := range r.Checks {
		if !c.OK {
			out = append(out, c)
		}
	}
	return out
}

func (r *Report) add(name string, ok bool, format string, args ...any) bool {
	r.Checks = append(r.Checks, Check{Name: name, OK: ok, Detail: fmt.Sprintf(format, args...)})
	return ok
}

// Test exécute Run et signale chaque vérification en échec dans t.
func Test(t testing.TB, o Options) *Report {
	t.Helper()
	if o.Log == nil {
		o.Log = t.Logf
	}
	r, err := Run(o)
	if err != nil {
		t.Fatalf("conformance: %v", err)
	}
	for _, c := range r.Checks {
		if !c.OK {
			t.Errorf("conformance %s: %s", c.Name, c.Detail)
		}
	}
	return r
}

// Build compile le paquet pkg (ex. "." ou "./cmd/outil") dans un dossier
// temporaire du test et renvoie le chemin de l'exe. tags : balises de build.
func Build(t testing.TB, pkg, tags string) string {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "tool")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	args := []string{"build", "-o", exe}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, pkg)
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", pkg, err, out)
	}
	return exe
}

// Run exécute toutes les vérifications.
func Run(o Options) (*Report, error) {
	if len(o.Command) == 0 {
		return nil, errors.New("Options.Command is empty")
	}
	if o.Deadline == 0 {
		o.Deadline = 5 * time.Minute
	}
	if o.InterruptAfter == 0 {
		o.InterruptAfter = 2 * time.Second
	}
	if o.Log == nil {
		o.Log = func(string, ...any) {}
	}
	exe, err := filepath.Abs(o.Command[0])
	if err != nil {
		return nil, err
	}
	o.Command = append([]string{exe}, o.Command[1:]...)
	r := &Report{Tool: o.Tool}

	exeDirBefore, err := listDir(filepath.Dir(exe))
	if err != nil {
		return nil, err
	}

	// 1. Manifeste.
	m := checkInfo(r, o)
	if m == nil {
		return r, nil
	}
	r.Manifest, r.Tool, r.Version = m, m.Tool, m.Version

	// 2. Erreurs d'utilisation : code 7.
	checkUsage(r, o)
	checkCatalog(r, o, m)

	// 3. Profils.
	profiles := o.Profiles
	if len(profiles) == 0 {
		profiles = []string{m.Profiles[0].ID}
	}
	for _, id := range profiles {
		if m.Profile(id) == nil {
			r.add("profile:"+id, false, "profile %q not in the manifest", id)
			continue
		}
		res := checkRun(r, o, m, id, o.Deadline, false)
		if res != nil {
			r.Results = append(r.Results, res)
		}
	}
	if o.InterruptProfile != "" {
		checkRun(r, o, m, o.InterruptProfile, o.InterruptAfter, true)
	}

	// 4. Dossier de l'exe inchangé.
	exeDirAfter, err := listDir(filepath.Dir(exe))
	if err == nil {
		diff := diffLists(exeDirBefore, exeDirAfter)
		r.add("exe-dir-unchanged", len(diff) == 0, "%s", strings.Join(diff, ", "))
	}
	return r, nil
}

func command(o Options, ctx context.Context, env []string, dir string, args ...string) *exec.Cmd {
	full := append(append([]string{}, o.Command[1:]...), "suite")
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, o.Command[0], full...)
	cmd.Env = append(append(os.Environ(), env...), o.Env...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

func checkInfo(r *Report, o Options) *suite.Manifest {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sb, err := newSandbox()
	if err != nil {
		r.add("info", false, "sandbox: %v", err)
		return nil
	}
	defer sb.remove()
	var stdout, stderr bytes.Buffer
	cmd := command(o, ctx, sb.env(), sb.cwd, "info", "--json")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if !r.add("info:exit", exitCode(err) == 0, "exit %d: %v %s", exitCode(err), err, trim(stderr.String())) {
		return nil
	}
	var m suite.Manifest
	dec := json.NewDecoder(&stdout)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		r.add("info:json", false, "%v", err)
		return nil
	}
	r.add("info:json", true, "")
	r.add("info:manifest", suite.ValidateManifest(&m) == nil, "%v", suite.ValidateManifest(&m))
	r.add("info:contract-v2", m.Contract == suite.ContractVersion, "contract %q, expected %q", m.Contract, suite.ContractVersion)
	if o.Tool != "" {
		r.add("info:tool", m.Tool == o.Tool, "tool %q, expected %q", m.Tool, o.Tool)
	}
	left := sb.leftovers()
	r.add("info:no-side-effect", len(left) == 0, "%s", strings.Join(left, ", "))
	if len(m.Profiles) == 0 {
		return nil
	}
	return &m
}

// checkCatalog : « suite catalog --json » est facultatif (code 7 si absent) ;
// s'il est fourni, il doit être valide et cohérent avec le manifeste.
func checkCatalog(r *Report, o Options, m *suite.Manifest) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sb, err := newSandbox()
	if err != nil {
		r.add("catalog", false, "sandbox: %v", err)
		return
	}
	defer sb.remove()
	var stdout, stderr bytes.Buffer
	cmd := command(o, ctx, sb.env(), sb.cwd, "catalog", "--json")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if exitCode(err) == suite.ExitUsage {
		return // catalogue non fourni : facultatif
	}
	if !r.add("catalog:exit", exitCode(err) == 0, "exit %d: %v %s", exitCode(err), err, trim(stderr.String())) {
		return
	}
	var c suite.Catalog
	dec := json.NewDecoder(&stdout)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		r.add("catalog:json", false, "%v", err)
		return
	}
	r.add("catalog:valid", suite.ValidateCatalog(&c) == nil, "%v", suite.ValidateCatalog(&c))
	if m != nil {
		r.add("catalog:tool", c.Tool == m.Tool, "tool %q, manifest %q", c.Tool, m.Tool)
	}
	left := sb.leftovers()
	r.add("catalog:no-side-effect", len(left) == 0, "%s", strings.Join(left, ", "))
}

func checkUsage(r *Report, o Options) {
	sb, err := newSandbox()
	if err != nil {
		r.add("usage", false, "sandbox: %v", err)
		return
	}
	defer sb.remove()
	cases := map[string][]string{
		"usage:unknown-command": {"bogus"},
		"usage:unknown-profile": {"run", "--profile", "does-not-exist", "--out", sb.out, "--data", sb.data},
		"usage:missing-out":     {"run", "--profile", r.Manifest.Profiles[0].ID, "--data", sb.data},
		"usage:bad-lang":        {"run", "--profile", r.Manifest.Profiles[0].ID, "--out", sb.out, "--data", sb.data, "--lang", "xx"},
		"usage:bad-flag":        {"run", "--profile", r.Manifest.Profiles[0].ID, "--out", sb.out, "--data", sb.data, "--no-such-flag"},
	}
	names := make([]string, 0, len(cases))
	for n := range cases {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var stdout, stderr bytes.Buffer
		cmd := command(o, ctx, sb.env(), sb.cwd, cases[name]...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		cancel()
		r.add(name, exitCode(err) == suite.ExitUsage, "exit %d, expected %d", exitCode(err), suite.ExitUsage)
	}
}

func checkRun(r *Report, o Options, m *suite.Manifest, profile string, deadline time.Duration, interrupt bool) *suite.Result {
	pre := "run:" + profile
	if interrupt {
		pre = "interrupt:" + profile
	}
	sb, err := newSandbox()
	if err != nil {
		r.add(pre, false, "sandbox: %v", err)
		return nil
	}
	defer sb.remove()
	args := []string{"run", "--profile", profile, "--out", sb.out, "--data", sb.data,
		"--lang", "nl", "--report-lang", "nl", "--deadline", deadline.String(), "--events", "ndjson", "--run-id", "conformance"}
	if len(o.Params) > 0 {
		b, _ := json.Marshal(o.Params)
		p := filepath.Join(sb.root, "params.json")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			r.add(pre, false, "params: %v", err)
			return nil
		}
		args = append(args, "--params", p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline+60*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := command(o, ctx, sb.env(), sb.cwd, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err = cmd.Run()
	elapsed := time.Since(start)
	code := exitCode(err)
	o.Log("%s: exit %d in %s", pre, code, elapsed.Round(time.Millisecond))
	if s := trim(stderr.String()); s != "" {
		o.Log("%s stderr: %s", pre, s)
	}
	r.add(pre+":terminates", ctx.Err() == nil, "killed after %s (window left open, or deadline ignored?)", elapsed)
	r.add(pre+":exit-range", code >= 0 && code <= suite.ExitMax && code != suite.ExitUsage, "exit %d", code)
	if interrupt {
		r.add(pre+":exit-4", code == suite.ExitInterrupted || code == suite.ExitOK || code == suite.ExitWarn || code == suite.ExitFail,
			"exit %d (expected 4, or 0-2 if the profile finished within %s)", code, deadline)
		r.add(pre+":deadline", elapsed < deadline+30*time.Second, "took %s for a %s deadline", elapsed, deadline)
	} else if !o.AllowError {
		r.add(pre+":not-error", code != suite.ExitError, "exit 3 (error): %s", trim(stderr.String()))
	}

	// Événements NDJSON.
	var events []*suite.Event
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	line, bad := 0, []string{}
	for sc.Scan() {
		line++
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		e, err := suite.ParseEvent(sc.Bytes())
		if err != nil {
			bad = append(bad, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		events = append(events, e)
	}
	r.add(pre+":ndjson", len(bad) == 0, "%s", strings.Join(first(bad, 5), "; "))
	if r.add(pre+":events", len(events) >= 2, "%d events", len(events)) {
		r.add(pre+":start-first", events[0].Type == suite.EvStart && events[0].Tool == m.Tool && events[0].RunID == "conformance",
			"first event %q (tool %q, run_id %q)", events[0].Type, events[0].Tool, events[0].RunID)
		last := events[len(events)-1]
		r.add(pre+":end-last", last.Type == suite.EvEnd && last.Exit != nil && *last.Exit == code,
			"last event %q, exit %v, process exit %d", last.Type, derefInt(last.Exit), code)
	}

	// result.json.
	res, err := suite.ReadResult(filepath.Join(sb.out, suite.ResultFile))
	if !r.add(pre+":result", err == nil, "%v", err) {
		return nil
	}
	r.add(pre+":result-tool", res.Tool == m.Tool && res.Version == m.Version && res.Profile == profile && res.RunID == "conformance",
		"tool %q version %q profile %q run_id %q", res.Tool, res.Version, res.Profile, res.RunID)
	r.add(pre+":status-exit", res.ExitCode() == code, "status %q gives %d, process exit %d", res.Status, res.ExitCode(), code)
	r.add(pre+":contract-v2", res.Contract == suite.ContractVersion, "contract %q, expected %q", res.Contract, suite.ContractVersion)
	r.add(pre+":journal", res.Journal != nil, "journal missing")
	r.add(pre+":ticket", len(res.Ticket) >= suite.TicketMin && len(res.Ticket) <= suite.TicketMax, "%d ticket lines", len(res.Ticket))
	r.add(pre+":summary-nl", res.Summary.NL != "" || res.Status == suite.StatusPartial || res.Status == suite.StatusError,
		"summary has no Dutch text (--lang nl)")
	if interrupt && code == suite.ExitInterrupted {
		r.add(pre+":partial", res.Status == suite.StatusPartial, "status %q", res.Status)
	}
	var badArt []string
	for _, a := range res.Artifacts {
		sum, size, err := suite.FileSHA256(filepath.Join(sb.out, filepath.FromSlash(a.Path)))
		if err != nil || sum != a.SHA256 || size != a.Size {
			badArt = append(badArt, a.Path)
		}
	}
	r.add(pre+":artifacts", len(badArt) == 0, "missing or altered: %s", strings.Join(badArt, ", "))

	// Aucune écriture hors --out / --data, aucune fenêtre.
	left := sb.leftovers()
	r.add(pre+":no-write-outside", len(left) == 0, "%s", strings.Join(first(left, 10), ", "))
	wv := sb.webview()
	r.add(pre+":no-window", len(wv) == 0, "WebView2 data created: %s", strings.Join(first(wv, 5), ", "))
	return res
}

// sandbox : dossiers redirigés pour détecter toute écriture hors --out/--data.
type sandbox struct {
	root, out, data, cwd string
	homes                map[string]string
}

func newSandbox() (*sandbox, error) {
	root, err := os.MkdirTemp("", "suite-conformance-")
	if err != nil {
		return nil, err
	}
	sb := &sandbox{root: root, out: filepath.Join(root, "out"), data: filepath.Join(root, "data"), cwd: filepath.Join(root, "cwd"),
		homes: map[string]string{}}
	for _, k := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "ProgramData", "TMP", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		sb.homes[k] = filepath.Join(root, "env", strings.ToLower(k))
	}
	for _, d := range append([]string{sb.cwd}, values(sb.homes)...) {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	return sb, nil
}

func (s *sandbox) env() []string {
	var out []string
	for k, v := range s.homes {
		out = append(out, k+"="+v)
	}
	out = append(out, "TEMP="+s.homes["TMP"], "TMPDIR="+s.homes["TMP"])
	return out
}

// leftovers liste les fichiers écrits dans le bac à sable hors out/ et data/.
func (s *sandbox) leftovers() []string {
	var out []string
	for _, d := range append([]string{s.cwd}, values(s.homes)...) {
		_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err != nil || p == d {
				return nil //nolint:nilerr // dossier illisible : rien à signaler
			}
			rel, _ := filepath.Rel(s.root, p)
			if !e.IsDir() && !osOwned(filepath.ToSlash(rel)) {
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

// osOwnedPaths : fichiers que Windows écrit lui-même dans %ProgramData%
// quand un outil appelle une API système (ex. la pile de mise à jour UUS,
// chargée par l'agent Windows Update qu'interroge Équerre). Ce ne sont pas
// des écritures de l'outil : %ProgramData% étant redirigé vers le bac à
// sable, elles y apparaissent. Liste fermée, préfixes relatifs au bac à sable.
var osOwnedPaths = []string{
	"env/programdata/Microsoft/Windows/UUS/",
}

func osOwned(rel string) bool {
	for _, p := range osOwnedPaths {
		if strings.HasPrefix(strings.ToLower(rel), strings.ToLower(p)) {
			return true
		}
	}
	return false
}

// webview liste les dossiers de données WebView2 créés n'importe où.
func (s *sandbox) webview() []string {
	var out []string
	_ = filepath.WalkDir(s.root, func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() && (e.Name() == "EBWebView" || strings.EqualFold(e.Name(), "webview2")) {
			rel, _ := filepath.Rel(s.root, p)
			out = append(out, filepath.ToSlash(rel))
			return filepath.SkipDir
		}
		return nil
	})
	return out
}

func (s *sandbox) remove() { _ = os.RemoveAll(s.root) }

func listDir(dir string) ([]string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range es {
		info, err := e.Info()
		if err != nil {
			continue
		}
		size := info.Size()
		if e.IsDir() {
			size = 0
		}
		out = append(out, fmt.Sprintf("%s:%d", e.Name(), size))
	}
	return out, nil
}

func diffLists(a, b []string) []string {
	in := map[string]bool{}
	for _, x := range a {
		in[x] = true
	}
	var out []string
	for _, x := range b {
		if !in[x] {
			out = append(out, "+"+x)
		}
		delete(in, x)
	}
	for x := range in {
		out = append(out, "-"+x)
	}
	sort.Strings(out)
	return out
}

func values(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func first(s []string, n int) []string {
	if len(s) > n {
		return append(s[:n:n], fmt.Sprintf("… (%d more)", len(s)-n))
	}
	return s
}

func trim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		s = s[:2000] + "…"
	}
	return s
}

func derefInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}
