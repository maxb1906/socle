package console

import (
	"fmt"

	sconfig "github.com/maxb1906/socle/v2/config"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
)

func init() {
	commands["config"] = command{run: cmdConfig}
}

// cmdConfig affiche la configuration ; « config propagate » répercute la
// forme commune (technicien, langues, émetteur) dans chaque outil.
func cmdConfig(e *env, args []string) int {
	if len(args) > 0 && args[0] == "propagate" {
		n := 0
		for _, k := range catalog.Known() {
			if err := sconfig.Propagate(e.cfg.Common, e.layout.Data, e.layout.ToolData(k.ID)); err != nil {
				return e.fail(err)
			}
			n++
		}
		fmt.Fprintln(e.stdout, e.T("config.propagated", "n", fmt.Sprint(n), "dir", e.layout.Data))
		return 0
	}
	c := e.cfg
	fmt.Fprintln(e.stdout, e.T("config.file", "path", e.layout.Config()))
	fmt.Fprintln(e.stdout, e.T("config.data", "path", e.layout.Data))
	fmt.Fprintln(e.stdout, e.T("config.tools", "path", e.layout.Tools))
	rows := [][2]string{
		{"technician", c.Technician}, {"lang", c.Lang}, {"report_lang", c.ReportLang},
		{"issuer.company", c.Issuer.Company}, {"issuer.name", c.Issuer.Name},
		{"parallel", fmt.Sprint(c.Parallel)}, {"tool_timeout", fmt.Sprint(c.ToolTimeout.D())}, {"budget", fmt.Sprint(c.Budget.D())},
		{"ntlm", fmt.Sprint(c.NTLM)}, {"https_only", fmt.Sprint(c.HTTPSOnly)}, {"remote_dir", c.RemoteDir},
		{"scelle_recipients", fmt.Sprint(len(c.ScelleRecipients))}, {"browser", c.Browser},
	}
	for _, r := range rows {
		fmt.Fprintf(e.stdout, "  %-18s %s\n", r[0], r[1])
	}
	return 0
}
