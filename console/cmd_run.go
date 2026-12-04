package console

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/bilan"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/runner/local"
)

func init() {
	commands["profiles"] = command{run: cmdProfiles}
	commands["run"] = command{run: cmdRun}
}

// multi est une option répétable.
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func (e *env) profiles() []*profile.Profile {
	_ = profile.Install(e.layout.Profiles())
	ps, errs := profile.Load(e.layout.Profiles())
	for _, err := range errs {
		fmt.Fprintln(e.stderr, e.T("profiles.invalid", "file", err.File, "error", err.Err.Error()))
	}
	return ps
}

func (e *env) text(t suite.Text) string { return t.In(e.lang) }

func cmdProfiles(e *env, args []string) int {
	fs := e.newFlags("profiles")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	cat := e.catalog(true)
	for _, p := range e.profiles() {
		fmt.Fprintf(e.stdout, "%-14s %s — %s\n", p.ID, e.text(p.Label), e.T("profiles.duration", "min", fmt.Sprint(p.Duration.Min/60), "max", fmt.Sprint((p.Duration.Max+59)/60)))
		fmt.Fprintf(e.stdout, "%-14s %s\n", "", e.text(p.Description))
		var steps []string
		for _, s := range p.Steps {
			steps = append(steps, s.Tool+":"+s.Profile)
		}
		fmt.Fprintf(e.stdout, "%-14s %s\n", "", strings.Join(steps, " → "))
		for _, is := range p.Validate(cat, false) {
			fmt.Fprintf(e.stdout, "%-14s ! %s\n", "", bilan.IssueText(e.tr, is))
		}
		fmt.Fprintln(e.stdout)
	}
	return 0
}

// runOptions sont les options communes de run et de la fenêtre.
type runOptions struct {
	profile, targets, file, group, reportLang string
	params                                    multi
	ref                                       orchestrator.Reference
	yes, noPDF, keepRemote, ntlm              bool
	parallel                                  int
	credential                                string
	planned                                   string // run --planifie <nom> : exécution par une tâche planifiée
}

func cmdRun(e *env, args []string) int {
	fs := e.newFlags("run")
	var o runOptions
	fs.StringVar(&o.profile, "profile", "", "")
	fs.StringVar(&o.targets, "target", "", "")
	fs.StringVar(&o.file, "f", "", "")
	fs.StringVar(&o.group, "group", "", "")
	fs.Var(&o.params, "param", "")
	fs.StringVar(&o.ref.Client, "client", "", "")
	fs.StringVar(&o.ref.Site, "site", "", "")
	fs.StringVar(&o.ref.Ticket, "ticket", "", "")
	fs.StringVar(&o.ref.Technician, "technician", e.cfg.Technician, "")
	fs.StringVar(&o.reportLang, "report-lang", "", "")
	fs.BoolVar(&o.yes, "yes", false, "")
	fs.BoolVar(&o.noPDF, "no-pdf", false, "")
	fs.BoolVar(&o.keepRemote, "keep-remote", false, "")
	fs.BoolVar(&o.ntlm, "ntlm", e.cfg.NTLM, "")
	fs.IntVar(&o.parallel, "parallel", e.cfg.Parallel, "")
	fs.StringVar(&o.credential, "credential", "", "")
	fs.StringVar(&o.planned, "planifie", "", "")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	return e.runBilan(o)
}

// printer affiche le déroulé en direct sur la sortie d'erreur.
type printer struct {
	e    *env
	mu   sync.Mutex
	last map[string]int
}

func (p *printer) handle(ev orchestrator.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.e
	prefix := "[" + ev.Machine + "]"
	if ev.Machine == "" {
		prefix = "[" + e.T("run.console") + "]"
	}
	switch ev.Kind {
	case orchestrator.EvMachineStart:
		fmt.Fprintln(e.stderr, prefix, e.T("run.machine_start"))
	case orchestrator.EvStepStart:
		fmt.Fprintln(e.stderr, prefix, e.T("run.step_start", "tool", ev.Tool, "profile", ev.Job.Step.Profile))
	case orchestrator.EvTool:
		x := ev.Event
		switch x.Type {
		case suite.EvPhase:
			if x.Label != nil {
				fmt.Fprintln(e.stderr, prefix, ev.Tool+":", x.Label.In(e.lang))
			}
		case suite.EvProgress:
			k := ev.Machine + "/" + ev.Step
			if x.Pct != nil && *x.Pct >= p.last[k]+25 {
				p.last[k] = *x.Pct - *x.Pct%25
				fmt.Fprintln(e.stderr, prefix, ev.Tool+":", fmt.Sprintf("%d %%", *x.Pct))
			}
		case suite.EvFinding:
			if f := x.Finding; f != nil && f.Severity.Rank() <= suite.SevHigh.Rank() {
				fmt.Fprintln(e.stderr, prefix, ev.Tool+":", "["+e.T("sev."+string(f.Severity))+"]", f.Title.In(e.lang))
			}
		case suite.EvLog:
			if x.Level == suite.LevelError || x.Level == suite.LevelWarn {
				fmt.Fprintln(e.stderr, prefix, ev.Tool+":", x.Msg)
			}
		}
	case orchestrator.EvStepEnd:
		j := ev.Job
		msg := e.T("status."+string(j.Status)) + fmt.Sprintf(" (%s)", j.Ended.Sub(j.Started).Round(time.Second))
		if j.Err != "" {
			msg += " — " + e.T(j.Err, "detail", j.ErrDetail)
		}
		fmt.Fprintln(e.stderr, prefix, ev.Tool+":", msg)
	case orchestrator.EvMachineEnd:
		fmt.Fprintln(e.stderr, prefix, e.T("run.machine_end", "status", e.T("status."+string(ev.Status))))
	}
}

// confirm pose une question oui/non sur l'entrée standard.
func (e *env) confirm(question string) bool {
	fmt.Fprint(e.stderr, question+" ")
	line, err := bufio.NewReader(e.stdin).ReadString('\n')
	if err != nil && err != io.EOF {
		return false
	}
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "o" || a == "oui" || a == "y" || a == "yes"
}

// printSummary affiche le résumé final du bilan.
func (e *env) printSummary(pl *orchestrator.Plan, dir string, interrupted bool) {
	tw := tabwriter.NewWriter(e.stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(e.stdout)
	fmt.Fprintln(tw, e.T("run.summary_header"))
	row := func(machine string, j *orchestrator.Job) {
		sum := ""
		if j.Result != nil {
			sum = firstLine(j.Result.Summary.In(e.lang))
		}
		if j.Err != "" {
			sum = e.T(j.Err, "detail", j.ErrDetail)
		}
		if len([]rune(sum)) > 90 {
			sum = string([]rune(sum)[:89]) + "…"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", machine, j.Key, e.T("status."+string(j.Status)), sum)
	}
	for _, j := range pl.Console {
		row(e.T("run.console"), j)
	}
	for _, m := range pl.Machines {
		if len(m.Jobs) == 0 || m.Err != "" && m.Jobs[0].State != orchestrator.StateDone {
			fmt.Fprintf(tw, "%s\t-\t%s\t%s\n", m.Dir, e.T("status."+string(m.Status)), e.T(m.Err, "detail", m.ErrDetail))
			continue
		}
		for _, j := range m.Jobs {
			row(m.Dir, j)
		}
	}
	if pl.Post != nil {
		row(e.T("run.console"), pl.Post)
	}
	_ = tw.Flush()
	fmt.Fprintln(e.stdout)
	if interrupted {
		fmt.Fprintln(e.stdout, e.T("run.interrupted"))
	}
	fmt.Fprintln(e.stdout, e.T("run.verdict", "status", e.T("status."+string(pl.Worst()))))
	fmt.Fprintln(e.stdout, e.T("run.dossier", "dir", dir))
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// newOrchestrator prépare l'orchestrateur avec les réglages de la console.
func (e *env) newOrchestrator(cat *catalog.Catalog, parallel int, emit func(orchestrator.Event)) *orchestrator.Orchestrator {
	work := filepath.Join(e.layout.Work())
	return &orchestrator.Orchestrator{
		Catalog:     cat,
		Local:       &local.Runner{DataDir: e.layout.ToolData, WorkDir: work},
		Parallel:    parallel,
		ToolTimeout: e.cfg.ToolTimeout.D(),
		Budget:      e.cfg.Budget.D(),
		DataDir:     e.layout.ToolData,
		WorkDir:     work,
		Emit:        emit,
	}
}

// fileLines lit une liste de cibles (une par ligne, # = commentaire).
func fileLines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if i := strings.IndexByte(l, '#'); i >= 0 {
			l = l[:i]
		}
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}
