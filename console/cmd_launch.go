package console

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
)

func init() {
	commands["launch"] = command{run: cmdLaunch}
	order = append(order[:len(order)-2:len(order)-2], "launch", "version", "help")
}

// cmdLaunch ouvre une entrée hors bilan de l'édition (Feuillet, interventions
// guidées…) ; sans argument, la liste et la disponibilité.
func cmdLaunch(e *env, args []string) int {
	ed := edition.Current()
	if len(args) == 0 {
		fmt.Fprintln(e.stdout, e.T("launch.list"))
		for _, l := range ed.Launchers {
			state := ""
			if l.Tool != "" {
				if _, err := e.catalog(false).Usable(l.Tool, catalog.LocalArch()); err != nil {
					state = " (" + e.T("launch.absent") + ")"
				}
			}
			fmt.Fprintf(e.stdout, "  %-14s %s%s\n", l.ID, l.Label.In(e.lang), state)
		}
		return 0
	}
	for _, l := range ed.Launchers {
		if l.ID != args[0] {
			continue
		}
		extra := append(append([]string{}, l.Args...), args[1:]...)
		if l.Tool == "" {
			exe, err := os.Executable()
			if err != nil {
				return e.fail(err)
			}
			return runChild(e, exec.Command(exe, extra...))
		}
		st, err := e.catalog(false).Usable(l.Tool, catalog.LocalArch())
		if err != nil {
			return e.fail(err)
		}
		if st.Entry != nil {
			if err := catalog.VerifyFile(st.Path, st.Entry); err != nil {
				return e.fail(err)
			}
		}
		cmd := exec.Command(st.Path, extra...)
		cmd.Dir = filepath.Dir(st.Path)
		return runChild(e, cmd)
	}
	return e.usageErr("launch.unknown", "id", args[0])
}

// runChild exécute l'entrée en relayant ses flux et son code de sortie.
func runChild(e *env, cmd *exec.Cmd) int {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = e.stdin, e.stdout, e.stderr
	if err := cmd.Run(); err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			return x.ExitCode()
		}
		return e.fail(err)
	}
	return 0
}
