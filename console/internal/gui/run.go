package gui

import (
	"errors"
	"io/fs"
	"time"
)

// Erreurs de lancement : l'appelant se replie alors sur la ligne de commande.
var (
	ErrUnsupported = errors.New("graphical interface only available on Windows")
	ErrNoWebView2  = errors.New("WebView2 runtime not installed")
	ErrNoFrontend  = errors.New("graphical interface not built")
)

// RunOptions règle la fenêtre.
type RunOptions struct {
	Assets fs.FS
	Title  string
	// WebView2Dir reçoit le cache de WebView2 (geometre-data/webview2).
	WebView2Dir string
	// Smoke ferme la fenêtre dès que l'interface est prête (test de lancement).
	Smoke        bool
	SmokeTimeout time.Duration
}

//nolint:unused // utilisé par run_windows.go
func hasIndex(assets fs.FS) bool {
	if assets == nil {
		return false
	}
	_, err := fs.Stat(assets, "index.html")
	return err == nil
}
