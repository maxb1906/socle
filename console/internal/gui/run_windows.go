//go:build windows

package gui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/go-webview2/webviewloader"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/maxb1906/socle/v2/console/internal/procutil"
)

const minWebView2 = "94.0.992.31"

func webView2Version() string {
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || v == "" {
		return ""
	}
	if c, err := webviewloader.CompareBrowserVersions(v, minWebView2); err != nil || c < 0 {
		return ""
	}
	return v
}

// Available indique si la fenêtre peut s'ouvrir (interface compilée et WebView2).
func Available(assets fs.FS) error {
	if !hasIndex(assets) {
		return ErrNoFrontend
	}
	if webView2Version() == "" {
		return ErrNoWebView2
	}
	return nil
}

// Run ouvre la fenêtre et rend la main à sa fermeture.
func Run(a *App, o RunOptions) error {
	if err := Available(o.Assets); err != nil {
		return err
	}
	sh := &shell{}
	a.SetShell(sh)
	var smokeErr error
	err := wails.Run(&options.App{
		Title:            o.Title,
		Width:            1320,
		Height:           880,
		MinWidth:         1000,
		MinHeight:        660,
		AssetServer:      &assetserver.Options{Assets: o.Assets},
		BackgroundColour: &options.RGBA{R: 246, G: 247, B: 249, A: 255},
		OnStartup: func(ctx context.Context) {
			sh.ctx = ctx
			if o.Smoke {
				timeout := o.SmokeTimeout
				if timeout == 0 {
					timeout = time.Minute
				}
				ready := make(chan struct{}, 1)
				wruntime.EventsOnce(ctx, EventReady, func(...any) { ready <- struct{}{} })
				go func() {
					select {
					case <-ready:
					case <-time.After(timeout):
						smokeErr = errors.New("smoke test: interface not ready")
					}
					wruntime.Quit(ctx)
				}()
			}
		},
		OnShutdown: func(context.Context) { a.Cancel("") },
		Bind:       []any{a},
		Windows: &windows.Options{
			Theme:               windows.SystemDefault,
			WebviewUserDataPath: webviewDir(o.WebView2Dir),
		},
	})
	if err != nil {
		return err
	}
	return smokeErr
}

// webviewDir place le cache WebView2 dans geometre-data (rien ailleurs) ; à
// défaut (support en lecture seule), dans le dossier temporaire.
func webviewDir(d string) string {
	if d != "" && os.MkdirAll(d, 0o755) == nil {
		return d
	}
	return filepath.Join(os.TempDir(), "geometre-webview2")
}

type shell struct{ ctx context.Context }

func (s *shell) Emit(event string, data any) {
	if s.ctx != nil {
		wruntime.EventsEmit(s.ctx, event, data)
	}
}

func (s *shell) Open(path string) error { return procutil.Open(path) }

func (s *shell) ChooseFile(title, pattern string) (string, error) {
	return wruntime.OpenFileDialog(s.ctx, wruntime.OpenDialogOptions{Title: title,
		Filters: []wruntime.FileFilter{{DisplayName: pattern, Pattern: pattern}}})
}

func (s *shell) SaveFile(title, name string) (string, error) {
	return wruntime.SaveFileDialog(s.ctx, wruntime.SaveDialogOptions{Title: title, DefaultFilename: name})
}
