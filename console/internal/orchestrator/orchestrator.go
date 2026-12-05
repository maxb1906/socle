package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/target"
)

// Types d'événements unifiés.
const (
	EvRunStart     = "run_start"
	EvMachineStart = "machine_start"
	EvPreflight    = "preflight"
	EvStepStart    = "step_start"
	EvTool         = "tool" // événement NDJSON relayé d'un outil
	EvStepEnd      = "step_end"
	EvMachineEnd   = "machine_end"
	EvRunEnd       = "run_end"
	EvLog          = "log"
)

// Event est un événement du bilan, préfixé par la machine.
type Event struct {
	Time    time.Time    `json:"ts"`
	Kind    string       `json:"kind"`
	Machine string       `json:"machine,omitempty"`
	Step    string       `json:"step,omitempty"`
	Tool    string       `json:"tool,omitempty"`
	Event   *suite.Event `json:"event,omitempty"`
	Job     *Job         `json:"job,omitempty"`
	Status  suite.Status `json:"status,omitempty"`
	// Key est une clé de traduction (event.*) et Detail un complément.
	Key    string `json:"key,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Session est l'accès à une machine (locale, ou distante par WinRM).
type Session interface {
	// Arch renvoie l'architecture de la machine (amd64, arm64).
	Arch() string
	// Run exécute l'étape : préparation (poussée et vérification de
	// l'exe à distance), exécution, rapatriement de --out dans j.OutDir.
	Run(ctx context.Context, j *Job, tool *catalog.Status, args []string, onEvent func(suite.Event)) (exit int, err error)
	// Close nettoie (dossier de travail distant) et ferme la session.
	Close(ctx context.Context) error
}

// Runner ouvre des sessions ; à distance, Open fait le préflight.
type Runner interface {
	Open(ctx context.Context, m *Machine) (Session, error)
}

// Audit consigne les actions dans le journal chaîné.
type Audit func(action string, m *Machine, j *Job, result string, detail map[string]string)

// Orchestrator exécute des plans.
type Orchestrator struct {
	Catalog  *catalog.Catalog
	Local    Runner
	Remote   Runner // nil : bilan distant impossible
	Parallel int
	// ToolTimeout borne le délai d'une étape ; Budget la durée du bilan.
	ToolTimeout time.Duration
	Budget      time.Duration
	// DataDir renvoie le dossier --data d'un outil exécuté localement.
	DataDir func(tool string) string
	// WorkDir reçoit les fichiers de paramètres (hors du dossier d'intervention).
	WorkDir string
	Emit    func(Event)
	Audit   Audit

	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	all     context.CancelFunc
}

func (o *Orchestrator) emit(e Event) {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	if o.Emit != nil {
		o.Emit(e)
	}
}

func (o *Orchestrator) audit(action string, m *Machine, j *Job, result string, detail map[string]string) {
	if o.Audit != nil {
		o.Audit(action, m, j, result, detail)
	}
}

// Cancel annule une machine (par son dossier) ou tout le bilan (machine "").
func (o *Orchestrator) Cancel(machine string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if machine == "" {
		if o.all != nil {
			o.all()
		}
		return
	}
	if c := o.cancels[machine]; c != nil {
		c()
	}
}

// Run exécute le plan et renvoie true si le bilan a été interrompu.
func (o *Orchestrator) Run(ctx context.Context, pl *Plan) (interrupted bool) {
	if o.Parallel <= 0 {
		o.Parallel = 8
	}
	ctx, cancel := context.WithCancel(ctx)
	if o.Budget > 0 {
		var c2 context.CancelFunc
		ctx, c2 = context.WithTimeout(ctx, o.Budget)
		defer c2()
	}
	o.mu.Lock()
	o.all, o.cancels = cancel, map[string]context.CancelFunc{}
	o.mu.Unlock()
	defer cancel()
	o.emit(Event{Kind: EvRunStart, Detail: pl.RunID})

	// 1. Outils de portée console (domaine) : une seule fois, depuis la console.
	if len(pl.Console) > 0 {
		cm := &Machine{Target: target.Local(), Dir: "domaine", State: StateRunning}
		if s, err := o.Local.Open(ctx, cm); err == nil {
			for _, j := range pl.Console {
				o.runJob(ctx, pl, cm, s, j)
			}
			_ = s.Close(context.Background())
		}
	}

	// 2. Machines en parallèle ; étapes d'une machine en série.
	sem := make(chan struct{}, o.Parallel)
	var wg sync.WaitGroup
	for _, m := range pl.Machines {
		mctx, mcancel := context.WithCancel(ctx)
		o.mu.Lock()
		o.cancels[m.Dir] = mcancel
		o.mu.Unlock()
		wg.Add(1)
		go func(m *Machine) {
			defer wg.Done()
			defer mcancel()
			select {
			case sem <- struct{}{}:
			case <-mctx.Done():
				o.skipMachine(m, StateCancelled, "job.err.cancelled", "")
				return
			}
			defer func() { <-sem }()
			o.runMachine(mctx, pl, m)
		}(m)
	}
	wg.Wait()

	// 3. Étape finale (Comparaison : différences entre les deux relevés).
	if pl.Post != nil && ctx.Err() == nil {
		o.runPost(ctx, pl)
	}
	interrupted = ctx.Err() != nil
	for _, j := range pl.Jobs() {
		if j.State == StateCancelled {
			interrupted = true
		}
	}
	o.emit(Event{Kind: EvRunEnd, Status: pl.Worst(), Detail: pl.RunID})
	return interrupted
}

func (o *Orchestrator) skipMachine(m *Machine, state, key, detail string) {
	for _, j := range m.Jobs {
		if j.State == StatePending {
			j.State, j.Err, j.ErrDetail = state, key, detail
			if state == StateCancelled {
				j.Status = suite.StatusPartial
			} else {
				j.Status = suite.StatusError
			}
		}
	}
	if m.State != StateDone {
		m.State, m.Err, m.ErrDetail = state, key, detail
		if state == StateCancelled {
			m.Status = suite.StatusPartial
		} else {
			m.Status = suite.StatusError
		}
	}
}

func (o *Orchestrator) runMachine(ctx context.Context, pl *Plan, m *Machine) {
	m.State, m.Started = StateRunning, time.Now().UTC()
	o.emit(Event{Kind: EvMachineStart, Machine: m.Dir})
	defer func() {
		m.Ended = time.Now().UTC()
		if m.State == StateRunning {
			m.State = StateDone
		}
		o.emit(Event{Kind: EvMachineEnd, Machine: m.Dir, Status: m.Status})
	}()
	runner := o.Local
	if !m.Target.Local {
		runner = o.Remote
		if runner == nil {
			o.skipMachine(m, StateSkipped, "job.err.no_remote", "")
			return
		}
	}
	o.audit("session_open", m, nil, "", map[string]string{"host": m.Target.Host})
	s, err := runner.Open(ctx, m)
	if m.Preflight != nil {
		o.emit(Event{Kind: EvPreflight, Machine: m.Dir})
	}
	if err != nil {
		key, detail := "job.err.preflight", err.Error()
		var ke *KeyError
		if errors.As(err, &ke) {
			key, detail = ke.Key, ke.Detail
		}
		if ctx.Err() != nil {
			o.skipMachine(m, StateCancelled, "job.err.cancelled", "")
		} else {
			o.skipMachine(m, StateSkipped, key, detail)
		}
		o.audit("session_open", m, nil, "error", map[string]string{"error": detail})
		return
	}
	m.Arch = s.Arch()
	defer func() {
		cerr := s.Close(context.Background())
		res := "ok"
		if cerr != nil {
			res = "error"
		}
		o.audit("session_close", m, nil, res, nil)
	}()
	for _, j := range m.Jobs {
		if ctx.Err() != nil {
			j.State, j.Status, j.Err = StateCancelled, suite.StatusPartial, "job.err.cancelled"
			continue
		}
		o.runJob(ctx, pl, m, s, j)
	}
	worst := suite.StatusOK
	for _, j := range m.Jobs {
		if j.Status.Rank() > worst.Rank() {
			worst = j.Status
		}
	}
	m.Status = worst
	if ctx.Err() != nil {
		m.State = StateCancelled
	}
}

// KeyError est une erreur traduisible (clé + complément).
type KeyError struct {
	Key    string
	Detail string
}

func (e *KeyError) Error() string { return e.Key + ": " + e.Detail }

func (o *Orchestrator) runJob(ctx context.Context, pl *Plan, m *Machine, s Session, j *Job) {
	arch := s.Arch()
	tool, err := o.Catalog.Usable(j.Step.Tool, arch)
	if err != nil {
		j.State, j.Status, j.Err, j.ErrDetail = StateSkipped, suite.StatusError, "job.err.tool_unavailable", err.Error()
		o.emit(Event{Kind: EvStepEnd, Machine: m.Dir, Step: j.Key, Tool: j.Step.Tool, Job: j, Status: j.Status})
		o.audit("step_skip", m, j, "error", map[string]string{"error": err.Error()})
		return
	}
	j.Arch = tool.Arch
	if tool.Entry != nil {
		j.Version, j.SHA256, j.Contract = tool.Entry.Version, tool.Entry.SHA256, tool.Entry.Contract
	}
	if tool.Manifest != nil && tool.Manifest.Contract != "" {
		j.Contract = tool.Manifest.Contract
	}
	if tool.Manifest != nil {
		j.Langs = tool.Manifest.Langs
	}
	var tp *suite.Profile
	if tool.Manifest != nil {
		tp = tool.Manifest.Profile(j.Step.Profile)
	}
	j.Params = o.params(pl, j, tp)
	j.Deadline = Deadline(tp, j.Params, o.ToolTimeout)
	if err := os.MkdirAll(j.OutDir, 0o755); err != nil {
		j.State, j.Status, j.Err, j.ErrDetail = StateDone, suite.StatusError, "job.err.io", err.Error()
		return
	}
	args, err := o.args(pl, j)
	if err != nil {
		j.State, j.Status, j.Err, j.ErrDetail = StateDone, suite.StatusError, "job.err.io", err.Error()
		return
	}
	j.State, j.Started = StateRunning, time.Now().UTC()
	o.emit(Event{Kind: EvStepStart, Machine: m.Dir, Step: j.Key, Tool: j.Step.Tool, Job: j})
	detail := map[string]string{"tool_version": j.Version, "tool_sha256": j.SHA256, "profile": j.Step.Profile}
	if len(j.Params) > 0 {
		// Paramètres effectifs de l'étape (traçabilité, enchaînements {{sortie:…}}).
		if pb, err := json.Marshal(j.Params); err == nil {
			detail["params"] = string(pb)
		}
	}
	o.audit("step_start", m, j, "", detail)
	// Délai dur : celui de l'outil plus une marge (rapatriement, nettoyage).
	jctx, cancel := context.WithTimeout(ctx, j.Deadline+2*time.Minute)
	exit, runErr := s.Run(jctx, j, tool, args, func(ev suite.Event) {
		switch ev.Type {
		case suite.EvProgress:
			if ev.Pct != nil {
				j.Progress = *ev.Pct
			}
		case suite.EvPhase:
			j.Phase = ev.Label
		case suite.EvFinding:
			j.Findings++
		}
		e := ev
		o.emit(Event{Kind: EvTool, Machine: m.Dir, Step: j.Key, Tool: j.Step.Tool, Event: &e})
	})
	cancel()
	j.Exit, j.Ended = exit, time.Now().UTC()
	o.collect(ctx, j, exit, runErr)
	j.State = StateDone
	if ctx.Err() != nil && j.Status != suite.StatusOK && j.Status != suite.StatusWarn && j.Status != suite.StatusFail {
		j.State = StateCancelled
	}
	j.Progress = 100
	o.emit(Event{Kind: EvStepEnd, Machine: m.Dir, Step: j.Key, Tool: j.Step.Tool, Job: j, Status: j.Status})
	o.audit("step_end", m, j, string(j.Status), map[string]string{"exit": fmt.Sprint(j.Exit)})
}

// collect lit et vérifie result.json après une étape.
func (o *Orchestrator) collect(ctx context.Context, j *Job, exit int, runErr error) {
	res, err := suite.ReadResult(filepath.Join(j.OutDir, suite.ResultFile))
	switch {
	case res != nil && err == nil:
		j.Result, j.Status = res, res.Status
		// Empreintes des artefacts rapatriés.
		var bad []string
		for _, a := range res.Artifacts {
			sum, size, err := suite.FileSHA256(filepath.Join(j.OutDir, filepath.FromSlash(a.Path)))
			if err != nil || sum != a.SHA256 || size != a.Size {
				bad = append(bad, a.Path)
			}
		}
		if len(bad) > 0 {
			j.Err, j.ErrDetail = "job.err.artifacts", strings.Join(bad, ", ")
			if j.Status.Rank() < suite.StatusPartial.Rank() {
				j.Status = suite.StatusPartial
			}
		}
	case res != nil:
		j.Result, j.Status, j.Err, j.ErrDetail = res, suite.StatusError, "job.err.bad_result", err.Error()
	default:
		j.Status, j.Err = suite.StatusError, "job.err.no_result"
		if ctx.Err() != nil || exit == suite.ExitInterrupted {
			j.Status, j.Err = suite.StatusPartial, "job.err.cancelled"
		}
		if runErr != nil {
			j.ErrDetail = runErr.Error()
		} else if err != nil {
			j.ErrDetail = err.Error()
		}
	}
	if runErr != nil && j.Err == "" {
		var ke *KeyError
		if errors.As(runErr, &ke) {
			j.Err, j.ErrDetail = ke.Key, ke.Detail
		} else {
			j.Err, j.ErrDetail = "job.err.run", runErr.Error()
		}
		if j.Status == suite.StatusOK || j.Status == "" {
			j.Status = suite.StatusError
		}
	}
}

// args construit la ligne de commande « suite run » d'une étape.
func (o *Orchestrator) args(pl *Plan, j *Job) ([]string, error) {
	args := []string{"suite", "run", "--profile", j.Step.Profile, "--lang", ToolLang(j.Contract, pl.Lang, j.Langs...), "--report-lang", ToolLang(j.Contract, pl.ReportLang, j.Langs...),
		"--deadline", j.Deadline.String(), "--events", "ndjson", "--run-id", pl.RunID}
	if len(j.Params) > 0 {
		args = append(args, "--params", "{{params}}")
	}
	return args, nil
}

// params complète les paramètres d'une étape (référence d'intervention,
// destinataires Scellé, site Arpent).
func (o *Orchestrator) params(pl *Plan, j *Job, tp *suite.Profile) map[string]any {
	out := map[string]any{}
	for k, v := range j.Step.Params {
		if str, ok := v.(string); ok {
			v = stepOutput(pl, j, str)
		}
		out[k] = v
	}
	accepts := func(k string) bool {
		if tp == nil {
			return false
		}
		_, ok := tp.Params[k]
		return ok
	}
	set := func(k string, v any) {
		if _, given := out[k]; !given && accepts(k) {
			out[k] = v
		}
	}
	r := pl.Reference
	switch j.Step.Tool {
	case "scelle":
		if len(pl.ScelleRecipients) > 0 {
			list := make([]any, len(pl.ScelleRecipients))
			for i, x := range pl.ScelleRecipients {
				list[i] = x
			}
			out["recipients"] = list
		}
		set("case", r.Ticket)
		set("operator", r.Technician)
		set("reason", strings.TrimSpace(r.Client+" "+r.Site))
	case "arpent":
		if r.Client != "" {
			set("site", strings.TrimSpace(r.Client+" "+r.Site))
		}
		set("technician", r.Technician)
	}
	return out
}

// ToolLang adapte la langue transmise à un outil : un outil au contrat 1 ne
// connaît que fr et en (néerlandais → anglais, comme le repli des textes).
// L'allemand (facultatif, contrat 2.1) n'est transmis qu'à un outil qui
// l'annonce (langs) ; sinon l'outil répond en anglais.
func ToolLang(contract, lang string, langs ...string) string {
	if contract == "1" && lang == "nl" {
		return "en"
	}
	return suite.RunLang(lang, langs)
}

// OutputToken désigne, dans un paramètre d'étape, le dossier de sortie d'une
// étape précédente de la même machine : « {{sortie:cadastre}}/fichier.json »
// (enchaînement Cadastre → Purge du profil Nettoyage). Réservé aux profils
// locaux : le chemin est celui de la console.
const OutputToken = "{{sortie:"

func stepOutput(pl *Plan, j *Job, v string) string {
	for {
		i := strings.Index(v, OutputToken)
		if i < 0 {
			return v
		}
		end := strings.Index(v[i:], "}}")
		if end < 0 {
			return v
		}
		key := v[i+len(OutputToken) : i+end]
		dir := ""
		for _, m := range pl.Machines {
			if m.Dir != j.Machine {
				continue
			}
			for _, o := range m.Jobs {
				if o.Key == key && o != j {
					dir = o.OutDir
				}
			}
		}
		v = v[:i] + filepath.ToSlash(dir) + v[i+end+2:]
		if dir == "" {
			return v
		}
	}
}
