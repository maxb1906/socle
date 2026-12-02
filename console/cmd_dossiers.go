package console

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/maxb1906/socle/v2/journal"

	"github.com/maxb1906/socle/v2/console/internal/dossier"
)

func init() {
	commands["dossiers"] = command{run: cmdDossiers}
}

// cmdDossiers : historique (liste), ouvrir, verifier, exporter.
//
//	geometre dossiers [liste] [--json]
//	geometre dossiers ouvrir <id>
//	geometre dossiers verifier <id>
//	geometre dossiers exporter <id> [--out f.zip] [--age age1…] [--passphrase]
func cmdDossiers(e *env, args []string) int {
	sub := "liste"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	root := e.layout.Dossiers()
	switch sub {
	case "liste", "list":
		fs := e.newFlags("dossiers")
		asJSON := fs.Bool("json", false, "")
		if code, ok := e.parse(fs, args); !ok {
			return code
		}
		list := dossier.List(root)
		if *asJSON {
			enc := json.NewEncoder(e.stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(list)
			return 0
		}
		if len(list) == 0 {
			fmt.Fprintln(e.stdout, e.T("dossiers.none"))
			return 0
		}
		tw := tabwriter.NewWriter(e.stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, e.T("dossiers.header"))
		for _, d := range list {
			iv := d.Intervention
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", iv.Started.Local().Format("2006-01-02 15:04"), iv.Reference.Client, iv.Reference.Site,
				iv.Profile, e.T("status."+string(iv.Verdict)), d.ID)
		}
		_ = tw.Flush()
		return 0
	case "ouvrir", "open", "verifier", "verify", "exporter", "export":
	default:
		return e.usageErr("cli.unknown_command", "command", "dossiers "+sub)
	}
	fs := e.newFlags("dossiers")
	out := fs.String("out", "", "")
	var recips multi
	fs.Var(&recips, "age", "")
	pass := fs.Bool("passphrase", false, "")
	pos, ok := parseInterleaved(fs, args)
	if !ok || len(pos) != 1 {
		e.commandHelp(fs, e.stderr)
		return 3
	}
	d := dossier.Find(root, pos[0])
	if d == nil {
		return e.usageErr("dossiers.not_found", "id", pos[0])
	}
	switch sub {
	case "ouvrir", "open":
		p := filepath.Join(d.Dir, dossier.FileHTML)
		fmt.Fprintln(e.stdout, p)
		if err := openPath(p); err != nil {
			return e.fail(err)
		}
		return 0
	case "verifier", "verify":
		code := 0
		bad, err := dossier.VerifyHashes(d.Dir)
		if err != nil {
			return e.fail(err)
		}
		if len(bad) > 0 {
			fmt.Fprintln(e.stdout, e.T("dossiers.altered", "list", strings.Join(bad, ", ")))
			code = 2
		} else {
			fmt.Fprintln(e.stdout, e.T("dossiers.verified"))
		}
		if entries, _, err := journal.VerifyFile(filepath.Join(d.Dir, filepath.FromSlash(dossier.FileJournal))); err != nil {
			fmt.Fprintln(e.stdout, e.T("dossiers.chain_bad", "error", err.Error()))
			code = 2
		} else {
			fmt.Fprintln(e.stdout, e.T("dossiers.chain_ok", "n", fmt.Sprint(len(entries))))
		}
		return code
	}
	passphrase := ""
	if *pass {
		var err error
		if passphrase, err = e.readSecret(e.T("dossiers.passphrase_prompt")); err != nil {
			return e.fail(err)
		}
	}
	dst := *out
	if dst == "" {
		dst = d.Dir + ".zip"
		if len(recips) > 0 || passphrase != "" {
			dst += ".age"
		}
	}
	if err := dossier.Export(d.Dir, dst, recips, passphrase); err != nil {
		return e.fail(err)
	}
	fmt.Fprintln(e.stdout, e.T("dossiers.exported", "path", dst))
	return 0
}
