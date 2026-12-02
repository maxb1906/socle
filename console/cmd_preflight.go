package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/target"
)

func init() {
	commands["preflight"] = command{run: cmdPreflight}
}

// cmdPreflight vérifie les cibles distantes sans rien y exécuter ni copier :
// résolution, port WinRM, authentification, droits, système, architecture,
// espace libre, politiques bloquantes, outils déjà présents.
func cmdPreflight(e *env, args []string) int {
	fs := e.newFlags("preflight")
	var o runOptions
	fs.StringVar(&o.targets, "target", "", "")
	fs.StringVar(&o.file, "f", "", "")
	fs.BoolVar(&o.ntlm, "ntlm", e.cfg.NTLM, "")
	fs.StringVar(&o.credential, "credential", "", "")
	asJSON := fs.Bool("json", false, "")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	targets, err := e.resolveTargets(o)
	if err != nil {
		return e.usageErr("run.bad_targets", "error", err.Error())
	}
	var remotes []target.Target
	for _, t := range targets {
		if !t.Local {
			remotes = append(remotes, t)
		}
	}
	if len(remotes) == 0 {
		return e.usageErr("preflight.no_target")
	}
	cred, err := e.credential(o)
	if err != nil {
		return e.fail(err)
	}
	rr := e.remoteRunner(o, "preflight-"+suite.NewRunID(), cred)
	if rr == nil {
		return e.usageErr("confirm.block.no_remote")
	}
	type res struct {
		Machine   string                  `json:"machine"`
		Host      string                  `json:"host"`
		OK        bool                    `json:"ok"`
		Preflight *orchestrator.Preflight `json:"preflight,omitempty"`
		Err       string                  `json:"err,omitempty"`
		Detail    string                  `json:"detail,omitempty"`
	}
	out := make([]res, len(remotes))
	sem := make(chan struct{}, e.cfg.Parallel)
	var wg sync.WaitGroup
	for i, t := range remotes {
		wg.Add(1)
		go func(i int, t target.Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m := &orchestrator.Machine{Target: t, Dir: orchestrator.SafeName(t.Name)}
			pre, err := rr.Preflight(e.ctx, m)
			r := res{Machine: m.Dir, Host: t.Host, Preflight: pre, OK: err == nil}
			if ke := (*orchestrator.KeyError)(nil); errors.As(err, &ke) {
				r.Err, r.Detail = ke.Key, ke.Detail
			} else if err != nil {
				r.Err, r.Detail = "preflight.remote.fail", err.Error()
			}
			out[i] = r
		}(i, t)
	}
	wg.Wait()
	code := 0
	if *asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
	}
	for _, r := range out {
		if !r.OK {
			code = 2
		}
		if *asJSON {
			continue
		}
		state := e.T("preflight.ready")
		if !r.OK {
			state = e.T("preflight.not_ready")
		}
		fmt.Fprintf(e.stdout, "%s (%s) — %s\n", r.Machine, r.Host, state)
		if r.Preflight != nil {
			for _, c := range r.Preflight.Checks {
				mark := "✓"
				if !c.OK {
					mark = "✗"
				} else if c.Warn {
					mark = "!"
				}
				fmt.Fprintf(e.stdout, "  %s %s\n", mark, e.T(c.Key, "detail", c.Detail))
			}
		} else if r.Err != "" {
			fmt.Fprintf(e.stdout, "  ✗ %s\n", e.T(r.Err, "detail", r.Detail))
		}
	}
	return code
}
