package console

import (
	"errors"
	"fmt"
	"strings"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/bilan"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/console/internal/runner/remote"
	"github.com/maxb1906/socle/v2/console/internal/target"
)

// deps prépare les dépendances d'un bilan (catalogue sondé, runners, hooks).
func (e *env) deps(o runOptions, runID string, cred *remote.Credential) (bilan.Deps, *remote.Runner) {
	cat := e.catalog(true)
	orch := e.newOrchestrator(cat, o.parallel, nil)
	d := bilan.Deps{Layout: e.layout, Config: e.cfg, Catalog: cat, Version: version, Local: orch.Local}
	rr := e.remoteRunner(o, runID, cred)
	if rr != nil {
		d.Remote = rr
	}
	d.Finish = e.finishHooks(o)
	return d, rr
}

// credential demande le mot de passe d'un compte explicite (jamais écrit).
func (e *env) credential(o runOptions) (*remote.Credential, error) {
	if o.credential == "" {
		return nil, nil
	}
	pass, err := e.readSecret(e.T("run.password_prompt", "user", o.credential))
	if err != nil {
		return nil, err
	}
	return &remote.Credential{User: o.credential, Password: pass}, nil
}

// resolveTargets lit --target et -f.
func (e *env) resolveTargets(o runOptions) ([]target.Target, error) {
	var raw []string
	raw = append(raw, splitList(o.targets)...)
	if o.file != "" {
		lines, err := fileLines(o.file)
		if err != nil {
			return nil, err
		}
		raw = append(raw, lines...)
	}
	return target.ParseList(raw, target.SourceManual)
}

// runBilan prépare, fait confirmer et exécute un bilan en ligne de commande.
func (e *env) runBilan(o runOptions) int {
	if o.profile == "" {
		return e.usageErr("run.need_profile")
	}
	p := profile.Find(e.profiles(), o.profile)
	if p == nil {
		return e.usageErr("run.unknown_profile", "profile", o.profile)
	}
	if o.targets == "" && o.file == "" && o.group == "" {
		o.targets = target.LocalName
	}
	targets, err := e.resolveTargets(o)
	if err != nil {
		return e.usageErr("run.bad_targets", "error", err.Error())
	}
	if o.group != "" {
		gs, err := target.LoadGroups(e.layout.Targets())
		if err != nil {
			return e.fail(err)
		}
		g := target.FindGroup(gs, o.group, o.ref.Client, o.ref.Site)
		if g == nil {
			return e.usageErr("targets.not_found", "name", o.group)
		}
		targets = append(targets, g.Targets...)
		if o.ref.Client == "" {
			o.ref.Client = g.Client
		}
		if o.ref.Site == "" {
			o.ref.Site = g.Site
		}
	}
	rl := o.reportLang
	if rl == "" {
		rl = e.cfg.ReportLang
	}
	if rl == "" {
		rl = e.lang
	}
	runID := suite.NewRunID()
	var cred *remote.Credential
	if target.Remote(targets) > 0 {
		if cred, err = e.credential(o); err != nil {
			return e.fail(err)
		}
	}
	d, _ := e.deps(o, runID, cred)
	prep, err := bilan.Prepare(d, bilan.Request{Profile: p, Targets: targets, Reference: o.ref, Lang: e.lang, ReportLang: rl,
		Overrides: o.params, Parallel: o.parallel, NoPDF: o.noPDF})
	if err != nil {
		return e.keyFail(err)
	}
	e.printConfirmation(prep)
	if prep.Blocked() {
		fmt.Fprintln(e.stderr, e.T("confirm.blocked"))
		return suite.ExitError
	}
	if o.planned != "" {
		// Exécution planifiée : jamais d'interaction ; une confirmation
		// explicite (stress, forensic, écriture) n'est jamais donnée.
		if prep.Confirmation.NeedsExplicit {
			fmt.Fprintln(e.stderr, e.T("planifie.refused_explicit"))
			return suite.ExitRefused
		}
		o.yes = true
	}
	if !o.yes {
		if !e.confirm(e.T("confirm.question")) {
			fmt.Fprintln(e.stderr, e.T("confirm.aborted"))
			return suite.ExitRefused
		}
	}
	if prep.Confirmation.NeedsExplicit && !e.confirmExplicit(prep, o.yes) {
		fmt.Fprintln(e.stderr, e.T("confirm.aborted"))
		return suite.ExitRefused
	}
	pr := &printer{e: e, last: map[string]int{}}
	orch := e.newOrchestrator(d.Catalog, o.parallel, pr.handle)
	out, err := prep.Execute(e.ctx, d, orch, runID)
	if err != nil {
		return e.keyFail(err)
	}
	e.printSummary(out.Plan, out.Dir, out.Interrupted)
	if o.planned != "" {
		e.rotatePlanned(o.planned)
	}
	for _, f := range out.Files {
		fmt.Fprintln(e.stdout, "  "+f)
	}
	for _, m := range out.Errors {
		fmt.Fprintln(e.stderr, e.T("cli.error", "error", m))
	}
	return out.ExitCode
}

// keyFail affiche une erreur traduisible (KeyError) ou brute ; code 3.
func (e *env) keyFail(err error) int {
	var ke *orchestrator.KeyError
	if errors.As(err, &ke) {
		fmt.Fprintln(e.stderr, e.T(ke.Key, "detail", ke.Detail))
		return suite.ExitError
	}
	return e.fail(err)
}

// confirmExplicit : stress ou collecte forensic à distance, confirmation
// supplémentaire (le mot « oui » en toutes lettres, ou --yes).
func (e *env) confirmExplicit(prep *bilan.Prepared, yes bool) bool {
	if yes {
		return true
	}
	return e.confirm(e.T("confirm.explicit"))
}

// printConfirmation affiche l'écran de confirmation (§ 6).
func (e *env) printConfirmation(prep *bilan.Prepared) {
	c := prep.Confirmation
	w := e.stderr
	fmt.Fprintln(w, e.T("confirm.title", "profile", c.Label.In(e.lang)))
	fmt.Fprintln(w, "  "+strings.Join(c.Steps, " → "))
	for _, ln := range c.Matrix {
		cells := make([]string, len(ln.Cells))
		for i, x := range ln.Cells {
			cells[i] = e.T("confirm.cell." + x)
		}
		where := e.T("confirm.local")
		if !ln.Local {
			where = ln.Host
		}
		fmt.Fprintf(w, "  %-20s %-24s %s\n", ln.Machine, where, strings.Join(cells, " | "))
	}
	var rights []string
	for _, r := range c.Rights {
		rights = append(rights, r.Tool+" : "+e.T("admin."+string(r.Admin)))
	}
	fmt.Fprintln(w, e.T("confirm.rights", "list", strings.Join(rights, ", ")))
	fmt.Fprintln(w, e.T("confirm.duration", "min", fmt.Sprint(c.Duration.PerMachineMin/60), "max", fmt.Sprint((c.Duration.PerMachineMax+59)/60), "total", fmt.Sprint((c.Duration.TotalMax+59)/60)))
	if len(c.Footprint) > 0 {
		fmt.Fprintln(w, e.T("confirm.footprint"))
		for _, f := range c.Footprint {
			fmt.Fprintln(w, "  - "+f.Tool+" : "+f.Text.In(e.lang))
		}
	}
	for _, k := range c.Warnings {
		fmt.Fprintln(w, "  ! "+e.T(k))
	}
	for _, is := range c.Issues {
		fmt.Fprintln(w, "  ! "+bilan.IssueText(e.tr, is))
	}
	for _, b := range c.Blocking {
		fmt.Fprintln(w, "  ✗ "+bilan.BlockingText(e.tr, b))
	}
	if c.NeedsReference {
		r := prep.Request.Reference
		fmt.Fprintln(w, e.T("confirm.reference", "client", r.Client, "site", r.Site, "ticket", r.Ticket, "technician", r.Technician))
	}
}
