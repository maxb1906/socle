package console

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/maj"
)

func init() {
	commands["maj"] = command{run: cmdMaj}
}

// cmdMaj : mise à jour hors ligne par bundle.
//
//	casse maj verifier <zip|dossier> [--sha256 …] [--forcer] [--json]
//	casse maj appliquer <zip|dossier> [--sha256 …] [--forcer] [--oui]
//	casse maj annuler [--oui]
//	casse maj etat [--json]
func cmdMaj(e *env, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return e.usageErr("maj.usage")
	}
	sub, args := args[0], args[1:]
	fs := e.newFlags("maj")
	sha := fs.String("sha256", "", "")
	force := fs.Bool("forcer", false, "")
	yes := fs.Bool("oui", false, "")
	asJSON := fs.Bool("json", false, "")
	pos, ok := parseInterleaved(fs, args)
	if !ok {
		e.commandHelp(fs, e.stderr)
		return 7
	}
	root := e.layout.Root
	consoleExe := edition.Current().ID + ".exe"
	switch sub {
	case "etat", "status":
		m, _ := catalog.ReadManifest(filepath.Join(root, "outils", catalog.ManifestFile))
		backups := maj.Backups(e.layout.Data)
		if *asJSON {
			return e.printJSON(map[string]any{"installed": m, "backups": backups})
		}
		v := "–"
		if m != nil {
			v = m.Suite
		}
		fmt.Fprintln(e.stdout, e.T("maj.installed", "version", v, "dir", root))
		for _, b := range backups {
			fmt.Fprintln(e.stdout, e.T("maj.backup", "date", b.Time.Local().Format("2006-01-02 15:04"), "from", b.From, "to", b.To))
		}
		return 0
	case "annuler", "rollback":
		if !*yes && !e.confirm(e.T("maj.confirm_rollback")) {
			return 6
		}
		rec, err := maj.Rollback(root, e.layout.Data)
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprintln(e.stdout, e.T("maj.rolled_back", "version", rec.From))
		return 0
	case "verifier", "verify", "appliquer", "apply":
	default:
		return e.usageErr("cli.unknown_command", "command", "maj "+sub)
	}
	if len(pos) != 1 {
		return e.usageErr("maj.usage")
	}
	src, err := maj.Open(pos[0])
	if err != nil {
		return e.fail(err)
	}
	defer func() { _ = src.Close() }()
	cur, _ := catalog.ReadManifest(filepath.Join(root, "outils", catalog.ManifestFile))
	pl := maj.Verify(src, cur, maj.Options{SHA256: *sha, Console: consoleExe, Force: *force, Accept: e.cfg.AcceptsContract})
	if *asJSON && (sub == "verifier" || sub == "verify") {
		_ = e.printJSON(pl)
		return map[bool]int{true: 0, false: 2}[pl.OK]
	}
	for _, c := range pl.Checks {
		mark := "✓"
		if !c.OK {
			mark = "✗"
		}
		fmt.Fprintf(e.stdout, "%s %s %s\n", mark, e.T("maj.check."+c.Key), c.Detail)
	}
	for _, c := range pl.Changes {
		fmt.Fprintf(e.stdout, "  %-10s %-6s %s → %s\n", c.Tool, c.Arch, dash(c.From), dash(c.To))
	}
	if !pl.OK {
		fmt.Fprintln(e.stdout, e.T("maj.invalid"))
		return 2
	}
	if sub == "verifier" || sub == "verify" {
		fmt.Fprintln(e.stdout, e.T("maj.valid", "from", dash(pl.From), "to", dash(pl.To)))
		return 0
	}
	// Simulation affichée ci-dessus → confirmation → bascule → journal.
	if !*yes && !e.confirm(e.T("maj.confirm", "from", dash(pl.From), "to", dash(pl.To), "dir", root)) {
		fmt.Fprintln(e.stdout, e.T("maj.refused"))
		return 6
	}
	backup, err := maj.Apply(pl, root, e.layout.Data, time.Now())
	if err != nil {
		return e.fail(err)
	}
	logMaj(e, pl, backup)
	fmt.Fprintln(e.stdout, e.T("maj.applied", "to", dash(pl.To), "backup", backup))
	return 0
}

func dash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

// logMaj consigne la mise à jour dans <console>-data/maj/journal.jsonl.
func logMaj(e *env, pl *maj.Plan, backup string) {
	b, _ := json.Marshal(map[string]any{"time": time.Now().UTC(), "action": "maj", "from": pl.From, "to": pl.To, "source": pl.Source, "backup": backup, "changes": pl.Changes})
	appendLine(filepath.Join(maj.BackupRoot(e.layout.Data), "journal.jsonl"), b)
}
