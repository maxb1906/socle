package console

import (
	"context"
	"fmt"
	"os"
	osuser "os/user"

	"github.com/maxb1906/socle/v2/console/internal/runner/remote"

	"github.com/maxb1906/socle/v2/console/internal/bilan"
)

// remoteRunner prépare l'exécution distante (PowerShell Remoting) ; nil hors
// Windows. GEOMETRE_PS_SHELL remplace powershell.exe (tests).
func (e *env) remoteRunner(o runOptions, runID string, cred *remote.Credential) *remote.Runner {
	var shell []string
	if s := os.Getenv("GEOMETRE_PS_SHELL"); s != "" {
		shell = []string{s}
	} else if !remote.Supported() {
		return nil
	}
	host, _ := os.Hostname()
	user := ""
	if u, err := osuser.Current(); err == nil {
		user = u.Username
	}
	return &remote.Runner{Opt: remote.Options{Shell: shell, WorkDir: e.layout.Work(), RemoteRoot: e.cfg.RemoteDir, RunID: runID,
		NTLM: o.ntlm, HTTPSOnly: e.cfg.HTTPSOnly, Keep: o.keepRemote, Credential: cred, ConsoleHost: host, ConsoleUser: user}}
}

// finishHooks : synthèse (HTML, Markdown, ticket, intervention.json),
// PDF, puis empreintes de tout le dossier (en dernier).
func (e *env) finishHooks(o runOptions) []func(ctx context.Context, out *bilan.Outcome) error {
	return finishHooks(e.layout.Data, e.layout.Work(), e.cfg, !o.noPDF, func(err error) {
		fmt.Fprintln(e.stderr, e.T("run.pdf_skipped", "error", err.Error()))
	}, o.planned)
}
