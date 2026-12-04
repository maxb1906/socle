// Package console est le moteur de console commun des suites (réorganisation
// des suites, § 5) : Géomètre, Casse et Établi en sont trois éditions
// (console/edition). Sans argument, la fenêtre ; sinon la ligne de commande :
//
//	geometre run --profile bilan-poste --target local
//	geometre run --profile bilan-poste --target PC-01,PC-02 | -f cibles.txt
//	geometre preflight --target …      geometre tools [--verify]
//	geometre profiles                  geometre dossiers [ouvrir|exporter]
//	geometre version
//
// Codes de sortie (contrat suite v2) : 0 OK, 1 avertissements, 2 problèmes
// critiques, 3 erreur d'exécution, 4 interrompu, 6 refusé, 7 mauvaise utilisation.
package console

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/maxb1906/socle/v2/crash"
	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/config"
	"github.com/maxb1906/socle/v2/console/internal/i18n"
	"github.com/maxb1906/socle/v2/console/internal/maj"
	"github.com/maxb1906/socle/v2/console/internal/paths"
)

// version est celle de l'édition (fixée par Main).
var version = "dev"

// env regroupe ce dont une commande a besoin.
type env struct {
	ctx    context.Context
	lang   string
	tr     *i18n.Translator
	layout paths.Layout
	cfg    *config.Config
	cfgErr error
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func (e *env) T(key string, pairs ...string) string { return e.tr.T(key, pairs...) }

// fail affiche une erreur traduite ; code 3 (erreur d'exécution).
func (e *env) fail(err error) int {
	fmt.Fprintln(e.stderr, e.T("cli.error", "error", err.Error()))
	return suite.ExitError
}

// usageErr affiche une erreur d'utilisation ; code 7 (contrat v2).
func (e *env) usageErr(key string, pairs ...string) int {
	fmt.Fprintln(e.stderr, e.T(key, pairs...))
	return suite.ExitUsage
}

func (e *env) newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse analyse les options ; renvoie (code, false) si la commande doit s'arrêter.
func (e *env) parse(fs *flag.FlagSet, args []string) (int, bool) {
	err := fs.Parse(args)
	if err == nil {
		return 0, true
	}
	if errors.Is(err, flag.ErrHelp) {
		e.commandHelp(fs, e.stdout)
		return 0, false
	}
	fmt.Fprintln(e.stderr, e.T("cli.error", "error", err.Error()))
	e.commandHelp(fs, e.stderr)
	return suite.ExitUsage, false
}

func (e *env) commandHelp(fs *flag.FlagSet, w io.Writer) {
	fmt.Fprintln(w, e.T("cli.cmd_usage", "command", fs.Name()))
	fs.VisitAll(func(f *flag.Flag) {
		fmt.Fprintf(w, "  --%-16s %s\n", f.Name, e.T("flag."+fs.Name()+"."+f.Name))
	})
}

// catalog charge les outils ; probe exécute « suite info » sur chaque outil.
func (e *env) catalog(probe bool) *catalog.Catalog {
	c := catalog.Load(e.layout.Tools)
	if probe {
		c.Probe(e.ctx, e.cfg.AcceptsContract)
	}
	return c
}

type command struct {
	run  func(e *env, args []string) int
	help suite.Text // aide d'une commande d'édition (sinon clé « cmd.<nom> »)
}

var commands = map[string]command{}

// order fixe l'ordre d'affichage des commandes dans l'aide.
var order = []string{"gui", "run", "preflight", "tools", "profiles", "targets", "dossiers", "registre", "referentiel", "planifier", "ticket", "maj", "config", "version", "help"}

func init() {
	commands["version"] = command{run: func(e *env, _ []string) int {
		fmt.Fprintln(e.stdout, edition.Current().ID, version)
		return 0
	}}
	commands["help"] = command{run: func(e *env, _ []string) int { usage(e, e.stdout); return 0 }}
}

func usage(e *env, w io.Writer) {
	fmt.Fprintln(w, e.T("cli.usage", "version", version))
	fmt.Fprintln(w, e.T("cli.commands"))
	for _, c := range order {
		if cmd, ok := commands[c]; ok {
			h := e.T("cmd." + c)
			if cmd.help.FR != "" {
				h = cmd.help.In(e.lang)
			}
			fmt.Fprintf(w, "  %-11s %s\n", c, h)
		}
	}
	fmt.Fprintln(w, e.T("cli.global"))
	fmt.Fprintln(w, e.T("cli.exit_codes"))
}

// Main exécute la console de l'édition ed (point d'entrée des exe
// geometre, casse et etabli) et termine le processus avec le code de sortie.
func Main(ed *edition.Edition) {
	Setup(ed)
	maj.Cleanup(paths.Resolve("", "").Root) // exe écartés par une mise à jour
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := func() (code int) {
		defer func() {
			if r := recover(); r != nil {
				// Rapport local de plantage (socle/crash), jamais envoyé.
				dir := filepath.Join(paths.Resolve("", "").Data, crash.DirName)
				crash.Handle(ed.ID, version, os.Args[1:], dir, os.Stderr, r, debug.Stack())
				code = suite.ExitError
			}
		}()
		return run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	}()
	stop()
	os.Exit(code)
}

// Setup fixe l'édition courante et enregistre ses commandes propres.
func Setup(ed *edition.Edition) {
	edition.Set(ed)
	if ed.Version != "" {
		version = ed.Version
	}
	for _, c := range ed.Commands {
		c := c
		commands[c.Name] = command{run: func(e *env, args []string) int { return c.Run(args, e.stdin, e.stdout, e.stderr) }, help: c.Help}
		if !contains(order, c.Name) {
			// avant « version » et « help »
			n := len(order) - 2
			order = append(append(append([]string{}, order[:n]...), c.Name), order[n:]...)
		}
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// run analyse les options globales puis exécute la commande.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	e := &env{ctx: ctx, stdin: stdin, stdout: stdout, stderr: stderr}
	fs := flag.NewFlagSet(edition.Current().ID, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	lang := fs.String("lang", "", "")
	data := fs.String("data", "", "")
	tools := fs.String("tools", "", "")
	parseErr := fs.Parse(args)

	e.layout = paths.Resolve(*data, *tools)
	_ = config.WriteTemplate(e.layout.Config())
	e.cfg, e.cfgErr = config.Load(e.layout.Config())
	e.lang = i18n.Norm(*lang)
	if e.lang == "" && *lang != "" {
		e.tr = i18n.T(i18n.Detect())
		return e.usageErr("cli.unknown_lang", "lang", *lang)
	}
	if e.lang == "" {
		e.lang = i18n.Norm(e.cfg.Lang)
	}
	if e.lang == "" {
		e.lang = i18n.Detect()
	}
	e.tr = i18n.T(e.lang)
	if parseErr != nil {
		fmt.Fprintln(stderr, e.T("cli.error", "error", parseErr.Error()))
		usage(e, stderr)
		return suite.ExitUsage
	}
	if e.cfgErr != nil {
		fmt.Fprintln(stderr, e.T("cli.config_error", "error", e.cfgErr.Error()))
	}
	if e.layout.Fallback {
		fmt.Fprintln(stderr, e.T("cli.data_fallback", "dir", e.layout.Data))
	}
	name, rest := defaultCommand(), []string(nil)
	if fs.NArg() > 0 {
		name, rest = fs.Arg(0), fs.Args()[1:]
	}
	c, ok := commands[name]
	if !ok {
		fmt.Fprintln(stderr, e.T("cli.unknown_command", "command", name))
		usage(e, stderr)
		return suite.ExitUsage
	}
	return c.run(e, rest)
}

// defaultCommand : la fenêtre sous Windows (double-clic), l'aide ailleurs.
func defaultCommand() string {
	if _, ok := commands["gui"]; ok && guiDefault {
		return "gui"
	}
	return "help"
}

// splitList découpe une liste séparée par des virgules.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
