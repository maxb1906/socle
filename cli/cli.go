// Package cli exécute le contrat commun des outils Établi : analyse des
// options, --contract, dossier de sortie, result.json, report.html,
// manifest.json (écrit en dernier, avec l'empreinte de chaque fichier) et
// code de sortie. Sans argument, l'outil lance son interface graphique.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	report "github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/crash"
	"github.com/maxb1906/socle/v2/datadir"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// Tool décrit un outil.
type Tool struct {
	Name     string
	Title    suite.Text
	Version  string
	Schema   string // schéma de result.json/data, ex. « loupe/1 »
	Writes   bool
	Commands []*Command
	Bundle   *i18n.Bundle
	// GUI lance l'interface graphique (appelé sans argument).
	GUI func(lang string) int
	// OnProgress reçoit la progression des commandes (renseigné par la GUI,
	// qui exécute les commandes en interne).
	OnProgress func(pct int, label string)
	// Suite décrit l'interface machine « suite info/run » (contrat v2).
	Suite *SuiteSpec
	// Catalog est le catalogue des constats possibles (« suite catalog »,
	// facultatif ; pages de référence par code de constat).
	Catalog []suite.CatalogEntry
}

// Command est une commande CLI.
type Command struct {
	Name   string
	Args   string // syntaxe des arguments positionnels, pour l'aide
	Desc   suite.Text
	Risk   filet.Risk
	Writes bool
	Admin  suite.Admin
	Output bool // produit un dossier --out
	Flags  []FlagSpec
	Run    func(c *Context) (*Outcome, error)
}

// Options sont les options analysées.
type Options struct {
	JSON    bool
	Quiet   bool
	DryRun  bool
	Apply   bool
	Out     string
	Profile string
	Lang    string
	// Data est le dossier de données (--data, option commune ; en mode
	// suite, le --data de la console). Vide : <outil>-data à côté de l'exe.
	Data  string
	Args  []string
	Extra map[string]string
}

// Bool lit une option booléenne propre à la commande.
func (o Options) Bool(name string) bool { return o.Extra[name] == "true" }

// String lit une option chaîne propre à la commande.
func (o Options) String(name string) string { return o.Extra[name] }

// Int lit une option entière (def si absente).
func (o Options) Int(name string, def int) int {
	if v, ok := o.Extra[name]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// DataPath renvoie le dossier de données effectif de l'outil : --data (ou
// celui de la console en mode suite), sinon <outil>-data à côté de l'exe
// (socle/datadir).
func (c *Context) DataPath() string { return datadir.Resolve(c.Tool.Name, c.DataDir) }

// Context est passé à la commande.
type Context struct {
	context.Context
	Tool *Tool
	Cmd  *Command
	Opts Options
	Lang string
	Out  *OutDir // nil si la commande ne produit pas de dossier
	// DataDir est le dossier de données imposé (--data ou mode suite) ;
	// utiliser DataPath pour le dossier effectif.
	DataDir string
	Host    winutil.HostInfo
	Started time.Time
	Stdout  io.Writer
	Stderr  io.Writer
	// RunID : identifiant d'exécution (fourni par la console en mode suite).
	RunID string
}

// Apply indique une exécution réelle (commande qui écrit + --apply).
func (c *Context) Apply() bool { return c.Cmd.Writes && c.Opts.Apply }

// Mode renvoie dry-run, apply ou read-only.
func (c *Context) Mode() string {
	switch {
	case !c.Cmd.Writes:
		return "read-only"
	case c.Opts.Apply:
		return "apply"
	}
	return "dry-run"
}

// Logf écrit un message de progression sur la sortie d'erreur (sauf --quiet
// et --json).
func (c *Context) Logf(format string, a ...any) {
	if c.Opts.Quiet || c.Opts.JSON {
		return
	}
	fmt.Fprintf(c.Stderr, format+"\n", a...)
}

// Progress signale l'avancement (0 à 100) à l'interface, s'il y en a une.
func (c *Context) Progress(pct int, label string) {
	if c.Tool.OnProgress != nil {
		c.Tool.OnProgress(pct, label)
	}
}

// T traduit une clé dans la langue de l'exécution.
func (c *Context) T(key string, kv ...any) string { return c.Tool.Bundle.Tf(c.Lang, key, kv...) }

// Outcome est le résultat d'une commande.
type Outcome struct {
	Status   suite.Status
	Reboot   bool
	Profile  string
	Summary  []suite.Text
	Findings []suite.Finding
	Gaps     []suite.Gap
	Data     any
	// Report est rendu en report.html ; Markdown (facultatif) en ticket.md.
	Report   *report.Document
	Markdown string
	// Text est affiché sur la sortie standard (commandes sans --out).
	Text string
	// Journal : actions effectuées (result.json v2) ; Ticket : résumé de 5 à
	// 10 lignes (construit depuis le résultat s'il est vide).
	Journal []suite.Action
	Ticket  []string
	// Checks : tous les contrôles exécutés et leur verdict (result.json
	// « checks », facultatif ; correspondance CyFun au-delà de 20 constats).
	Checks []suite.Check
}

// Main analyse les arguments et exécute l'outil. Renvoie le code de sortie.
func (t *Tool) Main(args []string) int {
	return t.MainIO(args, os.Stdout, os.Stderr)
}

// MainIO est Main avec des flux explicites (tests).
func (t *Tool) MainIO(args []string, stdout, stderr io.Writer) int {
	if t.Bundle == nil {
		t.Bundle = NewBundle()
	}
	if suite.IsSuiteCommand(args) {
		return suite.Main(args[1:], SuiteTool(t), stdout, stderr)
	}
	lang := langFromArgs(args)
	if len(args) == 0 {
		if t.GUI == nil {
			fmt.Fprintln(stderr, t.usage(lang))
			return suite.ExitUsage
		}
		return t.GUI(lang)
	}
	switch args[0] {
	case "--contract", "-contract":
		return writeJSON(stdout, t.Contract())
	case "--version", "version":
		fmt.Fprintf(stdout, "%s %s\n", t.Name, t.Version)
		return suite.ExitOK
	case "--help", "-h", "help", "/?":
		fmt.Fprintln(stdout, t.usage(lang))
		return suite.ExitOK
	}
	cmd := t.find(args[0])
	if cmd == nil {
		fmt.Fprintln(stderr, t.Bundle.Tf(lang, "cli.error", "msg", t.Bundle.Tf(lang, "cli.unknown_command", "cmd", args[0])))
		fmt.Fprintln(stderr, t.usage(lang))
		return suite.ExitUsage
	}
	opts, err := t.parse(cmd, args[1:], lang)
	if err != nil {
		fmt.Fprintln(stderr, t.Bundle.Tf(lang, "cli.error", "msg", err.Error()))
		return suite.ExitUsage
	}
	return t.run(cmd, opts, stdout, stderr)
}

func langFromArgs(args []string) string {
	for i, a := range args {
		if a == "--lang" && i+1 < len(args) {
			return i18n.Normalize(args[i+1])
		}
		if strings.HasPrefix(a, "--lang=") {
			return i18n.Normalize(strings.TrimPrefix(a, "--lang="))
		}
	}
	return i18n.FR
}

func (t *Tool) find(name string) *Command {
	for _, c := range t.Commands {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (t *Tool) parse(cmd *Command, args []string, lang string) (Options, error) {
	o := Options{Lang: lang, Extra: map[string]string{}}
	specs := map[string]FlagSpec{}
	for _, f := range cmd.Flags {
		specs[f.Name] = f
	}
	tr := func(key string, kv ...any) error { return errors.New(t.Bundle.Tf(lang, key, kv...)) }
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			o.Args = append(o.Args, a)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		next := func() (string, error) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", tr("cli.missing_value", "flag", a)
			}
			i++
			return args[i], nil
		}
		var err error
		switch name {
		case "json":
			o.JSON = true
		case "quiet":
			o.Quiet = true
		case "dry-run":
			o.DryRun = true
		case "apply":
			o.Apply = true
		case "out":
			o.Out, err = next()
		case "profile":
			o.Profile, err = next()
		case "data":
			o.Data, err = next()
			if _, ok := specs["data"]; ok && err == nil {
				o.Extra["data"] = o.Data // option propre déclarée par l'outil (compatibilité)
			}
		case "lang":
			var l string
			l, err = next()
			o.Lang = i18n.Normalize(l)
		default:
			spec, ok := specs[name]
			if !ok {
				return o, tr("cli.unknown_flag", "flag", a)
			}
			switch spec.Kind {
			case "bool":
				o.Extra[name] = "true"
				if hasVal {
					o.Extra[name] = val
				}
			case "int":
				var v string
				v, err = next()
				if err == nil {
					if _, perr := strconv.Atoi(v); perr != nil {
						return o, tr("cli.bad_int", "flag", a, "value", v)
					}
					o.Extra[name] = v
				}
			default:
				o.Extra[name], err = next()
			}
		}
		if err != nil {
			return o, err
		}
	}
	if o.DryRun && o.Apply {
		return o, tr("cli.dry_apply")
	}
	return o, nil
}

// DefaultOut renvoie le dossier de sortie par défaut :
// <racine de la suite>\rapports\<outil>_<poste>_<horodatage> si
// inscriptible (racine = dossier d'etabli.exe, parent de outils\), sinon
// %LOCALAPPDATA%\Etabli\rapports\… (ou le dossier temporaire).
func DefaultOut(tool, host string) string {
	name := fmt.Sprintf("%s_%s_%s", tool, sanitize(host), time.Now().Format("20060102-150405"))
	base := filepath.Join(winutil.SuiteDir(), "rapports")
	if writable(base) {
		return filepath.Join(base, name)
	}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		return filepath.Join(la, "Etabli", "rapports", name)
	}
	return filepath.Join(os.TempDir(), "Etabli", "rapports", name)
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?* `, r) {
			return '-'
		}
		return r
	}, s)
}

func writable(dir string) bool {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".w")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	_ = os.Remove(name)
	return true
}

func (t *Tool) run(cmd *Command, opts Options, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := &Context{Context: ctx, Tool: t, Cmd: cmd, Opts: opts, Lang: opts.Lang, Host: winutil.Host(), Started: time.Now(), Stdout: stdout, Stderr: stderr, DataDir: opts.Data}
	if opts.Apply && !cmd.Writes {
		c.Logf("%s", c.T("cli.apply_readonly", "cmd", cmd.Name))
	}
	if cmd.Output {
		out := opts.Out
		if out == "" {
			out = DefaultOut(t.Name, c.Host.Name)
		}
		od, err := CreateOutDir(out)
		if err != nil {
			fmt.Fprintln(stderr, c.T("cli.error", "msg", err.Error()))
			return suite.ExitError
		}
		c.Out = od
	}
	oc, err := safeRun(cmd, c)
	if err != nil {
		if oc == nil {
			oc = &Outcome{}
		}
		if ctx.Err() != nil {
			oc.Status = suite.StatusPartial
		} else {
			oc.Status = suite.StatusError
		}
		oc.Gaps = append(oc.Gaps, suite.Gap{Reason: "error", Impact: suite.T(err.Error(), err.Error())})
		fmt.Fprintln(stderr, c.T("cli.error", "msg", err.Error()))
	}
	if oc.Status == "" {
		oc.Status = suite.StatusOK
	}
	code := ExitCode(oc.Status, oc.Reboot)
	if c.Out == nil {
		if opts.JSON {
			writeJSON(stdout, oc.Data)
		} else if oc.Text != "" && !opts.Quiet {
			fmt.Fprint(stdout, oc.Text)
		}
		return code
	}
	res, werr := t.writeOutputs(c, oc, code)
	if werr != nil {
		fmt.Fprintln(stderr, c.T("cli.error", "msg", werr.Error()))
		return suite.ExitError
	}
	switch {
	case opts.JSON:
		writeJSON(stdout, res)
	case !opts.Quiet:
		for _, s := range oc.Summary {
			fmt.Fprintf(stdout, "- %s\n", s.In(c.Lang))
		}
		if oc.Text != "" {
			fmt.Fprint(stdout, oc.Text)
		}
		if cmd.Writes && !opts.Apply {
			fmt.Fprintln(stdout, c.T("cli.dry_run_note"))
		}
		fmt.Fprintln(stdout, c.T("cli.status", "status", t.Bundle.T(c.Lang, "status."+string(oc.Status)), "code", code))
		fmt.Fprintln(stdout, c.T("cli.out", "path", c.Out.Root))
	}
	return code
}

func safeRun(cmd *Command, c *Context) (oc *Outcome, err error) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			err = fmt.Errorf("erreur interne : %v\n%s", r, buf[:n])
			// Rapport local dans <outil>-data/plantages (socle/crash).
			crash.Handle(c.Tool.Name, c.Tool.Version, []string{cmd.Name}, filepath.Join(c.DataPath(), crash.DirName), c.Stderr, r, buf[:n])
		}
	}()
	return cmd.Run(c)
}

// SortFindings trie les constats par gravité (stable).
func SortFindings(f []suite.Finding) {
	sort.SliceStable(f, func(i, j int) bool { return f[i].Severity.Rank() < f[j].Severity.Rank() })
}

func (t *Tool) writeOutputs(c *Context, oc *Outcome, code int) (*Result, error) {
	ended := time.Now()
	SortFindings(oc.Findings)
	ex := Extra{Schema: t.Schema, Command: c.Cmd.Name, Mode: c.Mode(), User: c.Host.User, Admin: c.Host.Admin}
	res := &suite.Result{
		Contract: Version, Tool: t.Name, Version: t.Version, Profile: oc.Profile, RunID: c.RunID,
		Host:    suite.Host{Name: c.Host.Name, OS: c.Host.OS, Arch: c.Host.Arch, Domain: c.Host.Domain},
		Started: c.Started.UTC(), Ended: ended.UTC(), Status: oc.Status, RebootRequired: oc.Reboot,
		Summary: joinTexts(oc.Summary), Findings: nonNilF(oc.Findings), Gaps: nonNilG(oc.Gaps),
		Journal: oc.Journal, Ticket: oc.Ticket, Checks: oc.Checks,
	}
	if res.Profile == "" {
		res.Profile = c.Cmd.Name
	}
	if res.RunID == "" {
		res.RunID = suite.NewRunID()
	}
	if res.Host.Name == "" {
		res.Host.Name = "localhost"
	}
	if res.Journal == nil {
		res.Journal = []suite.Action{}
	}
	if res.Summary.IsZero() {
		res.Summary = suite.Text{FR: t.Bundle.T("fr", "status."+string(oc.Status)), NL: t.Bundle.T("nl", "status."+string(oc.Status)), EN: t.Bundle.T("en", "status."+string(oc.Status))}
	}
	for i, f := range res.Findings {
		res.Counts.Add(f.Severity)
		res.Findings[i].ID = suite.SanitizeID(f.ID)
	}
	if len(res.Findings) > suite.MaxFindings {
		res.Findings = res.Findings[:suite.MaxFindings]
	}
	if oc.Data != nil {
		b, err := json.Marshal(oc.Data)
		if err != nil {
			return nil, err
		}
		ex.Data = b
	}
	exb, err := json.Marshal(ex)
	if err != nil {
		return nil, err
	}
	res.Extra = exb
	if oc.Report != nil {
		d := oc.Report
		d.Lang, d.Tool, d.ToolName, d.Version = c.Lang, t.Name, t.Title.In(c.Lang), t.Version
		d.Host, d.User, d.Admin, d.Mode = res.Host, ex.User, ex.Admin, ex.Mode
		d.Started, d.Ended, d.Status, d.Reboot = c.Started, ended, oc.Status, oc.Reboot
		if d.Findings == nil {
			d.Findings = oc.Findings
		}
		if d.Gaps == nil {
			d.Gaps = oc.Gaps
		}
		if d.Summary == nil {
			for _, s := range oc.Summary {
				d.Summary = append(d.Summary, s.In(c.Lang))
			}
		}
		html, err := d.HTML()
		if err != nil {
			return nil, err
		}
		if err := c.Out.WriteFile(ReportFile, html); err != nil {
			return nil, err
		}
		if oc.Markdown == "" {
			oc.Markdown = d.Markdown()
		}
	}
	if oc.Markdown != "" {
		if err := c.Out.WriteFile(MarkdownFile, []byte(oc.Markdown)); err != nil {
			return nil, err
		}
	}
	arts, err := c.Out.Hashes(ResultFile)
	if err != nil {
		return nil, err
	}
	res.Artifacts = []suite.Artifact{}
	for _, a := range arts {
		res.Artifacts = append(res.Artifacts, suite.Artifact{Path: a.Path, Kind: suite.KindFor(a.Path), SHA256: a.SHA256, Size: a.Size})
	}
	res.Ticket = suite.NormalizeTicket(res.Ticket, res, c.Lang)
	if err := suite.WriteResult(c.Out.Root, res); err != nil {
		return nil, err
	}
	return res, nil
}

// joinTexts réunit les lignes de résumé en un texte de plusieurs lignes.
func joinTexts(lines []suite.Text) suite.Text {
	var out suite.Text
	add := func(dst *string, s string) {
		if s == "" {
			return
		}
		if *dst != "" {
			*dst += "\n"
		}
		*dst += s
	}
	for _, l := range lines {
		add(&out.FR, l.FR)
		add(&out.NL, l.NL)
		add(&out.EN, l.EN)
	}
	if out.FR == "" {
		out.FR = out.EN
	}
	if out.EN == "" {
		out.EN = out.FR
	}
	return out
}

func nonNilF(s []suite.Finding) []suite.Finding {
	if s == nil {
		return []suite.Finding{}
	}
	return s
}

func nonNilG(s []suite.Gap) []suite.Gap {
	if s == nil {
		return []suite.Gap{}
	}
	return s
}

func writeJSON(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return suite.ExitError
	}
	return suite.ExitOK
}

// Contract renvoie la description JSON des capacités de l'outil.
func (t *Tool) Contract() Info {
	info := Info{
		Contract: Version, Tool: t.Name, Title: t.Title, Version: t.Version,
		OS: "windows", Arch: runtime.GOARCH, Writes: t.Writes,
		Flags:     []string{"--json", "--out", "--profile", "--dry-run", "--apply", "--lang", "--quiet", "--data"},
		ExitCodes: ExitCodeDescriptions,
		Outputs:   []string{ResultFile, ReportFile, MarkdownFile, ArtefactsDir + "/"},
		Langs:     append(append([]string{}, i18n.Langs...), optionalLangs(t.Bundle)...),
	}
	for _, c := range t.Commands {
		info.Commands = append(info.Commands, CommandInfo{Name: c.Name, Desc: c.Desc, Risk: c.Risk, Writes: c.Writes, Admin: c.Admin, Args: c.Args, Flags: c.Flags, Output: c.Output})
	}
	return info
}

func (t *Tool) usage(lang string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s — %s\n\n", t.Title.In(lang), t.Version, t.Bundle.T(lang, "tool.tagline"))
	b.WriteString(t.Bundle.Tf(lang, "cli.usage", "tool", t.Name))
	b.WriteString("\n\n" + t.Bundle.T(lang, "cli.commands") + "\n")
	for _, c := range t.Commands {
		name := c.Name
		if c.Args != "" {
			name += " " + c.Args
		}
		fmt.Fprintf(&b, "  %-28s %s\n", name, c.Desc.In(lang))
		for _, f := range c.Flags {
			fl := "--" + f.Name
			if f.Kind != "bool" {
				fl += " <" + f.Kind + ">"
			}
			fmt.Fprintf(&b, "      %-24s %s\n", fl, f.Desc.In(lang))
		}
	}
	return b.String()
}
