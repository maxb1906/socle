package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"

	"github.com/maxb1906/socle/v2/buildinfo"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

// CommonFlags sont acceptés par toutes les commandes, à n'importe quelle position.
type CommonFlags struct {
	JSON, HTML, Ticket string
	Lang               string
	Data               string // --data : dossier de données (défaut <outil>-data à côté de l'exe)
	Yes, DryRun, Quiet bool
	Help, Version      bool
	// LegacyExitCodes rétablit les codes de sortie de Casse v1.x (7 → 4)
	// pendant une version, pour les scripts RMM existants.
	LegacyExitCodes bool
}

// ExtractCommon retire les drapeaux communs de args.
func ExtractCommon(args []string) (CommonFlags, []string, error) {
	var cf CommonFlags
	var rest []string
	takesValue := map[string]*string{"--json": &cf.JSON, "--html": &cf.HTML, "--ticket": &cf.Ticket, "--lang": &cf.Lang, "--data": &cf.Data}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasEq := strings.Cut(a, "=")
		if p, ok := takesValue[name]; ok {
			if hasEq {
				*p = val
			} else {
				if i+1 >= len(args) {
					return cf, nil, fmt.Errorf("%s : valeur manquante", name)
				}
				i++
				*p = args[i]
			}
			continue
		}
		switch a {
		case "--yes", "-y":
			cf.Yes = true
		case "--dry-run":
			cf.DryRun = true
		case "--quiet", "-q":
			cf.Quiet = true
		case "--help", "-h", "/?":
			cf.Help = true
		case "--version":
			cf.Version = true
		case "--legacy-exit-codes":
			cf.LegacyExitCodes = true
		default:
			rest = append(rest, a)
		}
	}
	return cf, rest, nil
}

func runCLI(t *Tool, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	code, legacy := runCLICode(t, args, stdin, stdout, stderr)
	if legacy {
		return report.Legacy(code)
	}
	return code
}

func runCLICode(t *Tool, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, bool) {
	cf, rest, err := ExtractCommon(args)
	DataDir = cf.Data
	lang := i18n.Normalize(cf.Lang)
	if lang == "" {
		lang = i18n.Detect()
	}
	lang = i18n.Available(lang)
	l := i18n.For(lang)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return report.ExitUsage, cf.LegacyExitCodes
	}
	if cf.Version {
		bi := buildinfo.Get()
		fmt.Fprintf(stdout, "%s %s (%s, %s) %s/%s\nSHA-256 %s\n", t.ID, bi.Version, bi.Commit, bi.Date, bi.OS, bi.Arch, bi.SHA256)
		return report.ExitOK, cf.LegacyExitCodes
	}
	if cf.Help || len(rest) == 0 {
		usage(t, l, stdout)
		if cf.Help {
			return report.ExitOK, cf.LegacyExitCodes
		}
		return report.ExitUsage, cf.LegacyExitCodes
	}
	var cmd *Command
	for i := range t.Commands {
		if t.Commands[i].Name == rest[0] {
			cmd = &t.Commands[i]
		}
	}
	if cmd == nil {
		fmt.Fprintln(stderr, l.T("cli.unknown", rest[0]))
		usage(t, l, stderr)
		return report.ExitUsage, cf.LegacyExitCodes
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	j := safety.OpenJournal("", t.Suite, t.ID)
	defer func() { _ = j.Close() }()
	out := stdout
	if cf.Quiet {
		out = io.Discard
	}
	c := &Context{Context: ctx, L: l, Tool: t, Journal: j, Out: out,
		Emit: func(string, any) {}, Yes: cf.Yes, DryRun: cf.DryRun, Quiet: cf.Quiet}
	c.Confirm = cliConfirmer(c, stdin, stdout)
	r, err := cmd.Run(c, rest[1:])
	if r != nil {
		c.FinishReport(r)
		if serr := r.SaveFiles(cf.JSON, cf.HTML, cf.Ticket); serr != nil {
			fmt.Fprintln(stderr, l.T("app.error")+": "+serr.Error())
			return report.ExitError, cf.LegacyExitCodes
		}
		if cf.JSON != "-" && cf.HTML != "-" && cf.Ticket != "-" && !cf.Quiet {
			fmt.Fprintln(stdout, r.Ticket(10))
		}
	}
	if err != nil {
		var ue UsageError
		switch {
		case errors.Is(err, safety.ErrRefused):
			fmt.Fprintln(stderr, l.T("safety.refused"))
			return report.ExitRefused, cf.LegacyExitCodes
		case errors.As(err, &ue):
			fmt.Fprintln(stderr, err)
			fmt.Fprintf(stderr, "%s : %s %s\n", l.T("cli.usage"), t.ID, cmd.Usage)
			return report.ExitUsage, cf.LegacyExitCodes
		case errors.Is(err, ErrNeedAdmin):
			fmt.Fprintln(stderr, l.T("app.admin.needed")+": "+err.Error())
			return report.ExitNoRights, cf.LegacyExitCodes
		}
		fmt.Fprintln(stderr, l.T("app.error")+": "+err.Error())
		return report.ExitError, cf.LegacyExitCodes
	}
	if r != nil {
		return r.ExitCode(), cf.LegacyExitCodes
	}
	return report.ExitOK, cf.LegacyExitCodes
}

// ErrNeedAdmin signale qu'une opération exige l'élévation.
var ErrNeedAdmin = errors.New("droits administrateur requis")

// UsageError signale une erreur d'arguments (code de sortie 4).
type UsageError struct{ Msg string }

func (e UsageError) Error() string { return e.Msg }

// Usagef crée une UsageError.
func Usagef(format string, a ...any) error { return UsageError{fmt.Sprintf(format, a...)} }

func usage(t *Tool, l i18n.Localizer, w io.Writer) {
	fmt.Fprintf(w, "%s — %s %s\n\n%s : %s <%s> [options]\n\n%s :\n", l.T(t.TitleKey), t.ID, buildinfo.Version,
		l.T("cli.usage"), t.ID, strings.ToLower(l.T("cli.commands")), l.T("cli.commands"))
	cmds := append([]Command(nil), t.Commands...)
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].Name < cmds[j].Name })
	for _, c := range cmds {
		fmt.Fprintf(w, "  %-12s %s\n", c.Name, l.T(c.Summary))
		if c.Usage != "" {
			fmt.Fprintf(w, "  %-12s   %s %s\n", "", t.ID, c.Usage)
		}
	}
	fmt.Fprintf(w, "\n%s :\n  --json FICHIER|-  --html FICHIER|-  --ticket FICHIER|-  --lang fr|nl|en  --data DOSSIER\n  --yes  --dry-run  --quiet  --version  --help  --legacy-exit-codes\n", l.T("cli.flags.common"))
}

// cliConfirmer affiche le récapitulatif et demande « oui » explicitement.
// --yes accepte, --dry-run refuse ; sans terminal interactif, refuse.
func cliConfirmer(c *Context, stdin io.Reader, stdout io.Writer) safety.Confirmer {
	return safety.ConfirmFunc(func(_ context.Context, s safety.Summary) (bool, error) {
		fmt.Fprint(stdout, s.Text())
		if c.DryRun {
			return false, nil
		}
		if c.Yes {
			return true, nil
		}
		fmt.Fprint(stdout, c.T("safety.cli.prompt"))
		line, _ := bufio.NewReader(stdin).ReadString('\n')
		ans := strings.ToLower(strings.TrimSpace(line))
		return ans == strings.ToLower(c.T("safety.cli.word")) || ans == "yes" || ans == "oui" || ans == "ja", nil
	})
}

// RunCLI exécute l'outil en mode CLI avec des flux donnés (tests de bout en bout).
func RunCLI(t *Tool, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if t.Suite == "" {
		t.Suite = "casse"
	}
	return runCLI(t, args, stdin, stdout, stderr)
}
