//go:build windows

// Package wailsgui fournit la GUI Wails v2 des outils (Presse, Trame, Mire,
// Console). L'importer suffit : il s'enregistre auprès de pkg/app.
//
// Ne pas importer depuis Feuillet : Wails embarque net/http.
package wailsgui

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/uikit"
	"github.com/maxb1906/socle/v2/winapi"
)

func init() { app.SetGUIRunner(run) }

// Bridge est l'objet lié au frontend : window.go.wailsgui.Bridge.Call.
type Bridge struct {
	b   *app.Bridge
	ctx context.Context
}

// Call relaie un appel JSON du frontend.
func (x *Bridge) Call(method, args string) (string, error) {
	return x.b.CallJSON(x.ctx, method, args)
}

type host struct{ ctx context.Context }

func filters(f []app.FileFilter) []runtime.FileFilter {
	out := make([]runtime.FileFilter, 0, len(f))
	for _, x := range f {
		out = append(out, runtime.FileFilter{DisplayName: x.Name + " (" + x.Pattern + ")", Pattern: x.Pattern})
	}
	return out
}

func (h *host) OpenFiles(title string, f []app.FileFilter, multiple bool) ([]string, error) {
	o := runtime.OpenDialogOptions{Title: title, Filters: filters(f)}
	if multiple {
		return runtime.OpenMultipleFilesDialog(h.ctx, o)
	}
	p, err := runtime.OpenFileDialog(h.ctx, o)
	if p == "" {
		return nil, err
	}
	return []string{p}, err
}

func (h *host) SaveFile(title, name string, f []app.FileFilter) (string, error) {
	return runtime.SaveFileDialog(h.ctx, runtime.SaveDialogOptions{Title: title, DefaultFilename: name, Filters: filters(f)})
}

func (h *host) PickFolder(title string) (string, error) {
	return runtime.OpenDirectoryDialog(h.ctx, runtime.OpenDialogOptions{Title: title})
}

func (h *host) OpenPath(p string) error { return winapi.OpenPath(p) }

func run(t *app.Tool) error {
	l := i18n.For(i18n.Detect())
	h := &host{}
	wb := &Bridge{}
	wb.b = app.NewBridge(t, h, func(ev string, data any) {
		if wb.ctx != nil {
			runtime.EventsEmit(wb.ctx, ev, data)
		}
	})
	w, hgt := t.Width, t.Height
	if w == 0 {
		w, hgt = 1180, 780
	}
	dataDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Casse", "WebView2", t.ID)
	missing := l.T("webview2.missing", strings.ToLower(t.ID)+".exe")
	defer func() { _ = wb.b.Close() }()
	return wails.Run(&options.App{
		Title:     l.T(t.TitleKey),
		Width:     w,
		Height:    hgt,
		MinWidth:  820,
		MinHeight: 560,
		AssetServer: &assetserver.Options{
			Assets: uikit.Merge(t.Assets),
		},
		OnStartup: func(ctx context.Context) {
			wb.ctx, h.ctx = ctx, ctx
			wb.b.SetBaseContext(ctx)
			if t.FileDrop != nil {
				runtime.OnFileDrop(ctx, func(_, _ int, paths []string) { t.FileDrop(wb.b.Context(ctx), paths) })
			}
			if t.OnGUIStart != nil {
				t.OnGUIStart(wb.b.Context(ctx))
			}
		},
		Bind:        []interface{}{wb},
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: t.FileDrop != nil, DisableWebViewDrop: t.FileDrop != nil},
		Windows: &windows.Options{
			WebviewUserDataPath: dataDir,
			DisablePinchZoom:    true,
			Messages: &windows.Messages{
				InstallationRequired: missing, UpdateRequired: missing, MissingRequirements: missing,
				Webview2NotInstalled: missing, Error: l.T("app.error"), FailedToInstall: missing,
				DownloadPage: missing, PressOKToInstall: missing, ContactAdmin: missing,
				InvalidFixedWebview2: missing, WebView2ProcessCrash: l.T("app.error"),
			},
		},
	})
}
