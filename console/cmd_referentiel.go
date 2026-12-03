package console

import (
	"encoding/json"
	"fmt"

	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/referentiel"
)

func init() {
	commands["referentiel"] = command{run: cmdReferentiel}
}

// cmdReferentiel : couverture CyberFundamentals / NIS2 d'un dossier.
//
//	geometre referentiel [--dossier <id>] [--niveau basic|important|essential] [--json]
func cmdReferentiel(e *env, args []string) int {
	fs := e.newFlags("referentiel")
	id := fs.String("dossier", "", "")
	level := fs.String("niveau", "", "")
	asJSON := fs.Bool("json", false, "")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	if *level == "" && e.cfg != nil {
		*level = e.cfg.CyFunLevel
	}
	l := referentiel.Important
	if *level != "" {
		var ok bool
		if l, ok = referentiel.ParseLevel(*level); !ok {
			return e.usageErr("referentiel.bad_level", "level", *level)
		}
	}
	root := e.layout.Dossiers()
	var d *dossier.Entry
	if *id == "" {
		if list := dossier.List(root); len(list) > 0 {
			d = &list[0]
		}
	} else {
		d = dossier.Find(root, *id)
	}
	if d == nil {
		return e.usageErr("referentiel.no_dossier")
	}
	c, err := dossier.EvaluateDossier(d.Dir, l)
	if err != nil {
		return e.fail(err)
	}
	if *asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(c)
		return 0
	}
	if len(c.Tools) == 0 {
		fmt.Fprintln(e.stdout, e.T("referentiel.no_tool"))
		return 0
	}
	fmt.Fprintf(e.stdout, "%s\n%s\n\n%s", d.ID, c.SummaryLine(e.lang), c.Markdown(e.lang))
	return 0
}
