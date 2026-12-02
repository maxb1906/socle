package console

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/frontend"
	"github.com/maxb1906/socle/v2/console/internal/bilan"
	"github.com/maxb1906/socle/v2/console/internal/config"
	"github.com/maxb1906/socle/v2/console/internal/gui"
	"github.com/maxb1906/socle/v2/console/internal/orchestrator"
	"github.com/maxb1906/socle/v2/console/internal/runner/remote"
)

func init() {
	commands["gui"] = command{run: cmdGui}
}

// guiEnv prépare les dépendances de la fenêtre (mêmes réglages que la CLI).
func (e *env) guiEnv() gui.Env {
	ge := gui.Env{Layout: e.layout, Version: version, RemoteSupported: e.remoteRunner(runOptions{}, "x", nil) != nil}
	ge.NewRemote = func(runID string, ntlm, keep bool, user, pass string) orchestrator.Runner {
		var cred *remote.Credential
		if user != "" {
			cred = &remote.Credential{User: user, Password: pass}
		}
		rr := e.remoteRunner(runOptions{ntlm: ntlm, keepRemote: keep}, runID, cred)
		if rr == nil {
			return nil
		}
		return rr
	}
	if !ge.RemoteSupported {
		ge.NewRemote = nil
	}
	ge.Finish = func(cfg *config.Config, pdf bool) []func(context.Context, *bilan.Outcome) error {
		return FinishHooks(e.layout.Data, e.layout.Work(), cfg, pdf, nil)
	}
	return ge
}

// cmdGui ouvre la fenêtre ; sans WebView2 (Windows Server 2016 à 2022) ou
// hors Windows, la ligne de commande reste disponible et l'aide s'affiche.
func cmdGui(e *env, args []string) int {
	fs := e.newFlags("gui")
	smoke := fs.Bool("smoke", false, "")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	assets := frontend.Dist()
	if err := gui.Available(assets); err != nil {
		if *smoke {
			return e.fail(err)
		}
		switch {
		case errors.Is(err, gui.ErrNoWebView2):
			fmt.Fprintln(e.stderr, e.T("gui.fallback.webview2"))
		case errors.Is(err, gui.ErrNoFrontend):
			fmt.Fprintln(e.stderr, e.T("gui.fallback.frontend"))
		default:
			fmt.Fprintln(e.stderr, e.T("gui.fallback.os"))
		}
		usage(e, e.stdout)
		return 0
	}
	a := gui.New(e.guiEnv(), e.lang)
	if launchedAlone() && !*smoke {
		hideConsole()
	}
	err := gui.Run(a, gui.RunOptions{Assets: assets, Title: edition.Current().Name, WebView2Dir: e.layout.WebView2(), Smoke: *smoke, SmokeTimeout: 90 * time.Second})
	if err != nil {
		return e.fail(err)
	}
	return 0
}
