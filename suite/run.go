package suite

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/maxb1906/socle/v2/crash"
)

// Tool est ce qu'un outil fournit pour implémenter le contrat.
type Tool interface {
	// Manifest décrit l'outil et ses profils (sans effet de bord).
	Manifest() Manifest
	// Run exécute un profil. Tout ce qui est produit va dans req.Out (ou
	// req.Data pour ce que l'outil documente) ; ctx expire un peu avant le
	// délai demandé pour laisser le temps d'écrire un résultat partiel.
	// Le résultat renvoyé peut être incomplet : Main remplit l'enveloppe
	// (contrat, outil, version, hôte, horodatages, artefacts, compteurs).
	Run(ctx context.Context, req *Request, em *Emitter) (*Result, error)
}

// ToolFunc adapte un manifeste et une fonction en Tool.
type ToolFunc struct {
	M Manifest
	F func(ctx context.Context, req *Request, em *Emitter) (*Result, error)
}

// Manifest implémente Tool.
func (t ToolFunc) Manifest() Manifest { return t.M }

// Run implémente Tool.
func (t ToolFunc) Run(ctx context.Context, req *Request, em *Emitter) (*Result, error) {
	return t.F(ctx, req, em)
}

// Options règle Main (tests).
type Options struct {
	// Now remplace l'horloge.
	Now func() time.Time
	// NoSignals désactive la capture de Ctrl+C (tests).
	NoSignals bool
	// NoChdir laisse le dossier courant inchangé (tests en parallèle).
	NoChdir bool
}

// IsSuiteCommand indique si les arguments d'un outil demandent le mode suite
// (premier argument « suite »), pour l'aiguiller avant toute interface.
func IsSuiteCommand(args []string) bool { return len(args) > 0 && args[0] == "suite" }

// Main exécute « suite info » ou « suite run » ; args commence après
// « suite ». Renvoie le code de sortie du contrat.
func Main(args []string, t Tool, stdout, stderr io.Writer) int {
	return MainWith(args, t, stdout, stderr, Options{})
}

// MainWith est Main avec des options.
func MainWith(args []string, t Tool, stdout, stderr io.Writer, o Options) int {
	if o.Now == nil {
		o.Now = time.Now
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: suite info --json | suite run --profile <id> --out <dir> --data <dir> [--lang fr|nl|en] [--report-lang fr|nl|en] [--params file.json] [--deadline 600s] [--events ndjson]")
		return ExitUsage
	}
	switch args[0] {
	case "info":
		return cmdInfo(args[1:], t, stdout, stderr)
	case "run":
		return cmdRun(args[1:], t, stdout, stderr, o)
	case "catalog":
		return cmdCatalog(args[1:], t, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, "suite info --json | suite run --profile <id> --out <dir> --data <dir> [--lang fr|nl|en] [--report-lang fr|nl|en] [--params file.json] [--deadline 600s] [--events ndjson] | suite catalog --json")
		return ExitOK
	}
	fmt.Fprintf(stderr, "suite: unknown command %q\n", args[0])
	return ExitUsage
}

// FullManifest complète le manifeste de l'outil (contrat, OS, architecture).
func FullManifest(t Tool) Manifest {
	m := t.Manifest()
	if m.Contract == "" {
		m.Contract = ContractVersion
	}
	if m.OS == "" {
		m.OS = runtime.GOOS
	}
	if m.Arch == "" {
		m.Arch = runtime.GOARCH
	}
	for i := range m.Profiles {
		if m.Profiles[i].Params == nil {
			m.Profiles[i].Params = map[string]any{}
		}
		if m.Profiles[i].Admin == "" {
			m.Profiles[i].Admin = AdminNo
		}
	}
	if m.Outputs == nil {
		m.Outputs = []string{}
	}
	return m
}

func cmdInfo(args []string, t Tool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("suite info", flag.ContinueOnError)
	fs.SetOutput(stderr)
	_ = fs.Bool("json", true, "JSON output (always)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	m := FullManifest(t)
	if err := ValidateManifest(&m); err != nil {
		fmt.Fprintln(stderr, "suite: invalid manifest:", err)
		return ExitError
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return ExitError
	}
	return ExitOK
}

// usageError est une erreur d'utilisation (code 7, sans résultat).
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// parseRun analyse les options de « suite run » et prépare la demande.
func parseRun(args []string, m *Manifest, stderr io.Writer) (*Request, bool, error) {
	fs := flag.NewFlagSet("suite run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	profile := fs.String("profile", "", "profile id")
	out := fs.String("out", "", "output folder")
	data := fs.String("data", "", "tool data folder")
	lang := fs.String("lang", "fr", "fr | nl | en")
	reportLang := fs.String("report-lang", "", "fr | nl | en (default: --lang)")
	params := fs.String("params", "", "params.json")
	deadline := fs.Duration("deadline", 0, "deadline (e.g. 600s)")
	events := fs.String("events", "ndjson", "ndjson | none")
	runID := fs.String("run-id", "", "run identifier (set by the console)")
	if err := fs.Parse(args); err != nil {
		return nil, false, usageError{err.Error()}
	}
	if fs.NArg() > 0 {
		return nil, false, usageError{fmt.Sprintf("unexpected argument %q", fs.Arg(0))}
	}
	p := m.Profile(*profile)
	switch {
	case *profile == "":
		return nil, false, usageError{"--profile is required"}
	case p == nil:
		return nil, false, usageError{fmt.Sprintf("unknown profile %q", *profile)}
	case *out == "":
		return nil, false, usageError{"--out is required"}
	case *data == "":
		return nil, false, usageError{"--data is required"}
	case !ValidLang(*lang):
		return nil, false, usageError{"--lang must be fr, nl, en or de"}
	case *reportLang != "" && !ValidLang(*reportLang):
		return nil, false, usageError{"--report-lang must be fr, nl, en or de"}
	case *events != "ndjson" && *events != "none":
		return nil, false, usageError{"--events must be ndjson or none"}
	case *deadline < 0:
		return nil, false, usageError{"--deadline must be positive"}
	}
	req := &Request{Profile: p.ID, Lang: *lang, ReportLang: *reportLang, Deadline: *deadline, RunID: *runID}
	if req.ReportLang == "" {
		req.ReportLang = req.Lang
	}
	if req.RunID == "" {
		req.RunID = NewRunID()
	}
	req.Params = map[string]any{}
	for k, v := range p.Params {
		req.Params[k] = v
	}
	if *params != "" {
		b, err := os.ReadFile(*params)
		if err != nil {
			return nil, false, usageError{"--params: " + err.Error()}
		}
		var extra map[string]any
		if err := json.Unmarshal(b, &extra); err != nil {
			return nil, false, usageError{"--params: " + err.Error()}
		}
		for k, v := range extra {
			req.Params[k] = v
		}
	}
	var err error
	if req.Out, err = filepath.Abs(*out); err != nil {
		return nil, false, usageError{err.Error()}
	}
	if req.Data, err = filepath.Abs(*data); err != nil {
		return nil, false, usageError{err.Error()}
	}
	if err := os.MkdirAll(req.Out, 0o755); err != nil {
		return nil, false, usageError{"--out: " + err.Error()}
	}
	if err := os.MkdirAll(req.Data, 0o755); err != nil {
		return nil, false, usageError{"--data: " + err.Error()}
	}
	return req, *events == "ndjson", nil
}

// grace est le temps réservé, avant le délai, à l'écriture du résultat partiel.
func grace(d time.Duration) time.Duration {
	g := d / 10
	if g > 15*time.Second {
		g = 15 * time.Second
	}
	if g < 200*time.Millisecond {
		g = 200 * time.Millisecond
	}
	if g >= d {
		g = d / 2
	}
	return g
}

func cmdRun(args []string, t Tool, stdout, stderr io.Writer, o Options) int {
	m := FullManifest(t)
	req, ndjson, err := parseRun(args, &m, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "suite:", err)
		return ExitUsage
	}
	var em *Emitter
	if ndjson {
		em = NewEmitter(stdout)
	} else {
		em = NewEmitter(nil)
	}
	em.now = o.Now

	// Fichiers temporaires dans --data (rien ailleurs), supprimés à la fin.
	tmp := filepath.Join(req.Data, "tmp", req.RunID)
	if err := os.MkdirAll(tmp, 0o755); err == nil {
		restore := setTempEnv(tmp)
		defer func() {
			restore()
			_ = os.RemoveAll(tmp)
			_ = os.Remove(filepath.Dir(tmp)) // tmp/ s'il est vide
		}()
	}
	if !o.NoChdir {
		if wd, err := os.Getwd(); err == nil {
			if os.Chdir(req.Out) == nil {
				defer func() { _ = os.Chdir(wd) }()
			}
		}
	}

	ctx := context.Background()
	if !o.NoSignals {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
	}
	hard := ctx
	var cancelHard, cancelSoft context.CancelFunc = func() {}, func() {}
	soft := ctx
	if req.Deadline > 0 {
		hard, cancelHard = context.WithTimeout(ctx, req.Deadline)
		soft, cancelSoft = context.WithTimeout(ctx, req.Deadline-grace(req.Deadline))
	}
	defer cancelHard()
	defer cancelSoft()

	started := o.Now().UTC()
	em.Emit(Event{Type: EvStart, Tool: m.Tool, Version: m.Version, Profile: req.Profile, RunID: req.RunID})

	// Erreurs fatales du runtime : sortie captée dans --data/plantages,
	// convertie en rapport à l'exécution suivante (socle/crash).
	crashDir := filepath.Join(req.Data, crash.DirName)
	defer crash.Install(m.Tool, m.Version, nil, crashDir)()

	type outcome struct {
		res    *Result
		err    error
		panicV any
		stack  []byte
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				st := debug.Stack()
				done <- outcome{nil, fmt.Errorf("panic: %v\n%s", r, st), r, st}
			}
		}()
		res, err := t.Run(soft, req, em)
		done <- outcome{res: res, err: err}
	}()
	var oc outcome
	interrupted := false
	select {
	case oc = <-done:
		interrupted = soft.Err() != nil
	case <-hard.Done():
		// L'outil n'a pas rendu la main dans le délai : résultat partiel.
		interrupted = true
		select {
		case oc = <-done:
		case <-time.After(500 * time.Millisecond):
		}
	}
	res := finalize(oc.res, oc.err, interrupted, &m, req, started, o.Now().UTC(), em)
	if oc.panicV != nil {
		attachCrash(res, &m, req, crashDir, oc.panicV, oc.stack, em)
	}
	code := res.ExitCode()
	if err := WriteResult(req.Out, res); err != nil {
		em.Log(LevelError, "result.json: "+err.Error())
		code = ExitError
		res.Status = StatusError
	}
	em.Emit(Event{Type: EvEnd, Status: res.Status, Exit: &code})
	return code
}

// CrashFile est le rapport de plantage écrit dans --out quand l'outil panique.
const CrashFile = "plantage.txt"

// attachCrash écrit le rapport de plantage dans --data/plantages et dans
// --out (artefact « log ») et ajoute une lacune « crash » au résultat.
func attachCrash(res *Result, m *Manifest, req *Request, dir string, p any, stack []byte, em *Emitter) {
	r := crash.New(m.Tool, m.Version, []string{"suite", "run", "--profile", req.Profile}, p, stack)
	if _, err := r.Write(dir); err != nil {
		em.Log(LevelWarn, "plantage : "+err.Error())
	}
	out := filepath.Join(req.Out, CrashFile)
	if err := os.WriteFile(out, []byte(r.Text()), 0o644); err == nil {
		if sum, size, err := FileSHA256(out); err == nil {
			res.Artifacts = append(res.Artifacts, Artifact{Path: CrashFile, Kind: KindLog, SHA256: sum, Size: size})
		}
	}
	res.Gaps = append(res.Gaps, Gap{Reason: GapCrash, Impact: T3(
		"L'outil a planté : rapport local "+CrashFile+" (rien n'a été envoyé), à joindre au signalement.",
		"De tool is gecrasht: lokaal rapport "+CrashFile+" (er is niets verzonden), toe te voegen aan de melding.",
		"The tool crashed: local report "+CrashFile+" (nothing was sent), attach it to the bug report.")})
}

// finalize complète et normalise le résultat renvoyé par l'outil.
func finalize(res *Result, runErr error, interrupted bool, m *Manifest, req *Request, started, ended time.Time, em *Emitter) *Result {
	if res == nil {
		res = &Result{}
	}
	res.Contract = ContractVersion
	res.Tool = m.Tool
	res.Version = m.Version
	res.Profile = req.Profile
	res.RunID = req.RunID
	if res.Started.IsZero() {
		res.Started = started
	}
	res.Ended = ended
	h := CurrentHost()
	if res.Host.Name == "" {
		res.Host.Name = h.Name
	}
	if res.Host.OS == "" {
		res.Host.OS = h.OS
	}
	if res.Host.Arch == "" {
		res.Host.Arch = h.Arch
	}
	if res.Host.Domain == "" {
		res.Host.Domain = h.Domain
	}
	switch {
	case runErr != nil && !interrupted && errors.Is(runErr, ErrDenied):
		res.Status = StatusDenied
		if res.Summary.IsZero() {
			res.Summary = T3("Droits insuffisants : relancer en administrateur.", "Onvoldoende rechten: opnieuw starten als beheerder.", "Insufficient rights: run again as administrator.")
		}
		res.Gaps = append(res.Gaps, Gap{Reason: GapNotAdmin, Impact: T3(runErr.Error(), runErr.Error(), runErr.Error())})
	case runErr != nil && !interrupted && errors.Is(runErr, ErrRefused):
		res.Status = StatusRefused
		if res.Summary.IsZero() {
			res.Summary = T3("Action refusée : confirmation non donnée, rien n'a été modifié.", "Actie geweigerd: geen bevestiging gegeven, niets gewijzigd.", "Action refused: no confirmation given, nothing was changed.")
		}
	case runErr != nil && !interrupted:
		res.Status = StatusError
		msg := runErr.Error()
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		if res.Summary.IsZero() {
			res.Summary = T3("Échec de l'exécution : "+msg, "Uitvoering mislukt: "+msg, "Execution failed: "+msg)
		}
		em.Log(LevelError, runErr.Error())
	case interrupted:
		res.Status = StatusPartial
		res.Gaps = append(res.Gaps, Gap{Reason: GapTimeout, Impact: T3(
			"Exécution interrompue (délai dépassé ou annulation) : résultat partiel.",
			"Uitvoering onderbroken (termijn overschreden of geannuleerd): gedeeltelijk resultaat.",
			"Run interrupted (deadline exceeded or cancelled): partial result.")})
	case !res.Status.Valid():
		res.Status = statusFromFindings(res.Findings)
	}
	if res.Summary.IsZero() {
		res.Summary = T3("Aucun résumé fourni par l'outil.", "Geen samenvatting door het hulpmiddel.", "No summary provided by the tool.")
	}
	// Compteurs : ceux de l'outil s'il les donne (tous les points), sinon le top.
	sort.SliceStable(res.Findings, func(i, j int) bool {
		return res.Findings[i].Severity.Rank() < res.Findings[j].Severity.Rank()
	})
	if res.Counts.Total() == 0 {
		for _, f := range res.Findings {
			res.Counts.Add(f.Severity)
		}
	}
	if len(res.Findings) > MaxFindings {
		res.Findings = res.Findings[:MaxFindings]
	}
	for i := range res.Findings {
		if !res.Findings[i].Severity.Valid() {
			res.Findings[i].Severity = SevInfo
		}
	}
	if res.Findings == nil {
		res.Findings = []Finding{}
	}
	if res.Gaps == nil {
		res.Gaps = []Gap{}
	}
	if res.Journal == nil {
		res.Journal = []Action{}
	}
	for i := range res.Journal {
		if res.Journal[i].Tool == "" {
			res.Journal[i].Tool = m.Tool
		}
		if res.Journal[i].Time.IsZero() {
			res.Journal[i].Time = ended
		}
	}
	res.Artifacts = hashArtifacts(req.Out, res.Artifacts, em)
	res.Ticket = NormalizeTicket(res.Ticket, res, req.ReportLang)
	return res
}

// statusFromFindings déduit un statut des sévérités : critical/high → fail,
// medium/low → warn, sinon ok.
func statusFromFindings(fs []Finding) Status {
	st := StatusOK
	for _, f := range fs {
		switch f.Severity {
		case SevCritical, SevHigh:
			return StatusFail
		case SevMedium, SevLow:
			st = StatusWarn
		}
	}
	return st
}

// hashArtifacts calcule taille et SHA-256 des artefacts ; sans liste, tous
// les fichiers de out (hors result.json) sont déclarés.
func hashArtifacts(out string, arts []Artifact, em *Emitter) []Artifact {
	if arts == nil {
		_ = filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // fichier illisible : non déclaré
			}
			rel, err := filepath.Rel(out, p)
			if err != nil || rel == ResultFile {
				return nil //nolint:nilerr // hors de --out : non déclaré
			}
			arts = append(arts, Artifact{Path: filepath.ToSlash(rel), Kind: KindFor(rel)})
			return nil
		})
	}
	res := make([]Artifact, 0, len(arts))
	for _, a := range arts {
		a.Path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(a.Path)))
		if !SafeRelPath(a.Path) {
			em.Log(LevelWarn, "artifact outside --out ignored: "+a.Path)
			continue
		}
		sum, size, err := FileSHA256(filepath.Join(out, filepath.FromSlash(a.Path)))
		if err != nil {
			em.Log(LevelWarn, "artifact ignored: "+err.Error())
			continue
		}
		a.SHA256, a.Size = sum, size
		if a.Kind == "" {
			a.Kind = KindFor(a.Path)
		}
		res = append(res, a)
	}
	return res
}

// KindFor devine la nature d'un artefact d'après son extension.
func KindFor(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".htm", ".md", ".pdf":
		return KindReport
	case ".json", ".csv", ".jsonl", ".ndjson", ".xml", ".yaml", ".cad", ".etl", ".pcap", ".pcapng":
		return KindData
	case ".log", ".txt":
		return KindLog
	case ".zip", ".age", ".7z", ".gz", ".zst", ".scelle":
		return KindArchive
	}
	return KindAttachment
}

// SafeRelPath indique un chemin relatif « / » qui reste sous le dossier de base.
func SafeRelPath(p string) bool {
	if p == "" || p == "." || strings.HasPrefix(p, "/") || strings.Contains(p, ":") || strings.Contains(p, `\`) {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// FileSHA256 renvoie l'empreinte SHA-256 (hexadécimal) et la taille d'un fichier.
func FileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// WriteResult valide et écrit result.json dans out (écriture atomique).
func WriteResult(out string, res *Result) error {
	if err := ValidateResult(res); err != nil {
		return err
	}
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(out, ResultFile+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(out, ResultFile))
}

// ReadResult lit et valide un result.json.
func ReadResult(path string) (*Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Result
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if err := ValidateResult(&r); err != nil {
		return &r, err
	}
	return &r, nil
}

// NewRunID renvoie un identifiant d'exécution aléatoire (horodatage + 6 octets).
func NewRunID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b)
}

// setTempEnv redirige le dossier temporaire du processus (et de ses enfants).
func setTempEnv(dir string) func() {
	keys := []string{"TMPDIR", "TMP", "TEMP"}
	old := map[string]*string{}
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			v := v
			old[k] = &v
		} else {
			old[k] = nil
		}
		_ = os.Setenv(k, dir)
	}
	return func() {
		for k, v := range old {
			if v == nil {
				_ = os.Unsetenv(k)
			} else {
				_ = os.Setenv(k, *v)
			}
		}
	}
}

// ErrNotApplicable peut être renvoyée (enveloppée) par un outil dont le
// profil n'a pas de sens sur cette plateforme ; préférer un résultat avec une
// lacune GapNotWindows quand c'est possible.
var ErrNotApplicable = errors.New("not applicable on this platform")
