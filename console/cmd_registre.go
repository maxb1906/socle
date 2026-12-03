package console

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/registre"
)

func init() {
	commands["registre"] = command{run: cmdRegistre}
}

// cmdRegistre : registre local des dossiers et tendances.
//
//	geometre registre [lister] [--client X] [--site Y] [--profil P] [--racine D]… [--json]
//	geometre registre tendances --client X [--site Y] [--profil P] [--html f] [--md f] [--json]
//	geometre registre remise <dossier> [--out dossier]
func cmdRegistre(e *env, args []string) int {
	sub := "lister"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	fs := e.newFlags("registre")
	client := fs.String("client", "", "")
	site := fs.String("site", "", "")
	prof := fs.String("profil", "", "")
	var roots multi
	fs.Var(&roots, "racine", "")
	asJSON := fs.Bool("json", false, "")
	htmlOut := fs.String("html", "", "")
	mdOut := fs.String("md", "", "")
	out := fs.String("out", "", "")
	pos, ok := parseInterleaved(fs, args)
	if !ok {
		e.commandHelp(fs, e.stderr)
		return 7
	}
	all := append([]string{e.layout.Dossiers()}, roots...)
	entries, _ := registre.Index(all...)
	entries = registre.Filter(entries, *client, *site, *prof)
	enc := json.NewEncoder(e.stdout)
	enc.SetIndent("", "  ")
	switch sub {
	case "lister", "liste", "list":
		if *asJSON {
			_ = enc.Encode(entries)
			return 0
		}
		if len(entries) == 0 {
			fmt.Fprintln(e.stdout, e.T("dossiers.none"))
			return 0
		}
		tw := tabwriter.NewWriter(e.stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, e.T("registre.header"))
		for _, x := range entries {
			cy := "–"
			if x.CyFun != nil {
				cy = fmt.Sprintf("%d%%/%d%%", x.CyFun.CoveragePct(), x.CyFun.CompliancePct())
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d/%d/%d\t%s\t%s\n", x.Started.Local().Format("2006-01-02 15:04"), x.Client, x.Site, x.Profile,
				registre.StatusText(x.Verdict, e.lang), x.Counts.Critical, x.Counts.High, x.Counts.Medium, cy, x.ID)
		}
		_ = tw.Flush()
		return 0
	case "tendances", "trends":
		series := registre.Build(entries)
		if *asJSON {
			_ = enc.Encode(series)
			return 0
		}
		if *htmlOut != "" {
			b, err := registre.HTML(series, e.lang, time.Now())
			if err != nil {
				return e.fail(err)
			}
			if err := os.WriteFile(*htmlOut, b, 0o644); err != nil { //nolint:gosec // G306/G703 : fichier demandé par le technicien
				return e.fail(err)
			}
			fmt.Fprintln(e.stdout, *htmlOut)
		}
		md := registre.Markdown(series, e.lang)
		if *mdOut != "" {
			if err := os.WriteFile(*mdOut, []byte(md), 0o644); err != nil { //nolint:gosec // G306/G703 : idem
				return e.fail(err)
			}
			fmt.Fprintln(e.stdout, *mdOut)
		}
		if *htmlOut == "" && *mdOut == "" {
			fmt.Fprint(e.stdout, md)
		}
		return 0
	case "remise", "handover":
		if len(pos) != 1 {
			e.commandHelp(fs, e.stderr)
			return 7
		}
		x := registre.Find(entries, pos[0])
		if x == nil {
			return e.usageErr("dossiers.not_found", "id", pos[0])
		}
		var serie *registre.Series
		for _, s := range registre.Build(registre.Filter(entries, x.Client, x.Site, x.Profile)) {
			if s.Profile == x.Profile {
				serie = &s
				break
			}
		}
		dst := *out
		if dst == "" {
			dst = filepath.Join(e.layout.Data, "remises")
		}
		p, err := registre.Remise(*x, serie, dst, e.lang, time.Now())
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprintln(e.stdout, e.T("registre.remise_ok", "path", p))
		return 0
	}
	return e.usageErr("cli.unknown_command", "command", "registre "+sub)
}
