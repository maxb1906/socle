package console

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/maxb1906/socle/v2/console/internal/target"
)

func init() {
	commands["targets"] = command{run: cmdTargets}
}

// cmdTargets gère les sources de cibles :
//
//	geometre targets                                  groupes enregistrés
//	geometre targets import arpent site.json [--save NOM --client C --site S]
//	geometre targets import trousseau export.json [--ou "OU=Postes"] [--save …]
//	geometre targets save --name NOM --client C --site S --target …|-f fichier
//	geometre targets delete --name NOM --client C --site S
func cmdTargets(e *env, args []string) int {
	sub := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	dir := e.layout.Targets()
	fs := e.newFlags("targets")
	name := fs.String("name", "", "")
	save := fs.String("save", "", "")
	client := fs.String("client", "", "")
	site := fs.String("site", "", "")
	ou := fs.String("ou", "", "")
	asJSON := fs.Bool("json", false, "")
	var o runOptions
	fs.StringVar(&o.targets, "target", "", "")
	fs.StringVar(&o.file, "f", "", "")
	pos, ok := parseInterleaved(fs, args)
	if !ok {
		e.commandHelp(fs, e.stderr)
		return 3
	}
	switch sub {
	case "list", "liste":
		gs, err := target.LoadGroups(dir)
		if err != nil {
			return e.fail(err)
		}
		if *asJSON {
			return e.printJSON(gs)
		}
		if len(gs) == 0 {
			fmt.Fprintln(e.stdout, e.T("targets.none"))
			return 0
		}
		tw := tabwriter.NewWriter(e.stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, e.T("targets.header"))
		for _, g := range gs {
			var names []string
			for _, t := range g.Targets {
				names = append(names, t.Name)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\n", g.Client, g.Site, g.Name, len(g.Targets), short(strings.Join(names, ", "), 60))
		}
		_ = tw.Flush()
		return 0
	case "import":
		if len(pos) != 2 {
			return e.usageErr("targets.import_usage")
		}
		var ts []target.Target
		var err error
		switch pos[0] {
		case "arpent":
			var s string
			ts, s, err = target.ImportArpent(pos[1])
			if *site == "" {
				*site = s
			}
		case "trousseau":
			ts, err = target.ImportTrousseau(pos[1], *ou)
		default:
			return e.usageErr("targets.import_usage")
		}
		if err != nil {
			return e.fail(err)
		}
		return e.showAndSave(ts, *save, *client, *site, *asJSON)
	case "save", "enregistrer":
		ts, err := e.resolveTargets(o)
		if err != nil {
			return e.usageErr("run.bad_targets", "error", err.Error())
		}
		return e.showAndSave(ts, *name, *client, *site, *asJSON)
	case "delete", "supprimer":
		if err := target.DeleteGroup(dir, target.Group{Name: *name, Client: *client, Site: *site}); err != nil {
			return e.usageErr("targets.not_found", "name", *name)
		}
		fmt.Fprintln(e.stdout, e.T("targets.deleted", "name", *name))
		return 0
	}
	return e.usageErr("cli.unknown_command", "command", "targets "+sub)
}

func (e *env) showAndSave(ts []target.Target, name, client, site string, asJSON bool) int {
	if asJSON {
		e.printJSON(ts)
	} else {
		for _, t := range ts {
			fmt.Fprintf(e.stdout, "%-20s %-32s %s\n", t.Name, t.Host, t.Note)
		}
		fmt.Fprintln(e.stdout, e.T("targets.count", "n", fmt.Sprint(len(ts))))
	}
	if name == "" {
		return 0
	}
	if len(ts) == 0 {
		return e.usageErr("targets.empty")
	}
	if err := target.SaveGroup(e.layout.Targets(), target.Group{Name: name, Client: client, Site: site, Targets: ts}); err != nil {
		return e.fail(err)
	}
	fmt.Fprintln(e.stdout, e.T("targets.saved", "name", name, "n", fmt.Sprint(len(ts))))
	return 0
}

func (e *env) printJSON(v any) int {
	enc := json.NewEncoder(e.stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return 0
}

func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
