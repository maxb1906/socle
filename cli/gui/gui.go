// Package gui amorce l'interface Wails commune aux outils : actifs fusionnés
// (charte commune sous /common/ + front de l'outil), méthodes communes
// exposées au JavaScript (window.go.gui.Common), langue, dossier WebView2
// portable, console masquée au lancement par double-clic.
package gui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/maxb1906/socle/v2/cli"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed assets
var assets embed.FS

// Common est l'API Go commune aux interfaces des outils (contexte Wails,
// événements, langue, exécution des commandes en interne).
type Common struct {
	tool *cli.Tool
	mu   sync.Mutex
	ctx  context.Context
	lang string
	host winutil.HostInfo
}

// Info décrit l'outil et le poste pour l'en-tête des interfaces.
type Info struct {
	Tool    string           `json:"tool"`
	Title   string           `json:"title"`
	Version string           `json:"version"`
	Lang    string           `json:"lang"`
	Host    winutil.HostInfo `json:"host"`
	Admin   bool             `json:"admin"`
	Writes  bool             `json:"writes"`
}

// Ctx renvoie le contexte Wails (disponible après le démarrage).
func (c *Common) Ctx() context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ctx
}

// Emit envoie un événement au front (progression…).
func (c *Common) Emit(event string, data ...any) {
	if ctx := c.Ctx(); ctx != nil {
		wruntime.EventsEmit(ctx, event, data...)
	}
}

// Lang renvoie la langue courante de l'interface.
func (c *Common) Lang() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lang
}

// Info renvoie la description de l'outil et du poste.
func (u *UI) Info() Info {
	c := u.c
	return Info{Tool: c.tool.Name, Title: c.tool.Title.In(c.Lang()), Version: c.tool.Version, Lang: c.Lang(), Host: c.host, Admin: c.host.Admin, Writes: c.tool.Writes}
}

// Messages renvoie le catalogue de la langue demandée et la mémorise.
func (u *UI) Messages(lang string) map[string]string {
	c := u.c
	lang = i18n.Normalize(lang)
	c.mu.Lock()
	c.lang = lang
	c.mu.Unlock()
	return c.tool.Bundle.Messages(lang)
}

// Contract renvoie la description --contract de l'outil.
func (u *UI) Contract() cli.Info { return u.c.tool.Contract() }

// DefaultOut propose un dossier de résultats.
func (u *UI) DefaultOut() string { return u.c.DefaultOut() }

// DefaultOut propose un dossier de résultats.
func (c *Common) DefaultOut() string { return cli.DefaultOut(c.tool.Name, c.host.Name) }

// OpenPath ouvre un fichier ou un dossier dans l'Explorateur.
func (u *UI) OpenPath(path string) error {
	if path == "" {
		return errors.New("chemin vide")
	}
	return winutil.ShellOpen(path)
}

// ChooseFile ouvre un sélecteur de fichier. pattern ex. « *.yaml;*.yml ».
func (u *UI) ChooseFile(title, name, pattern string) (string, error) {
	c := u.c
	opts := wruntime.OpenDialogOptions{Title: title}
	if pattern != "" {
		opts.Filters = []wruntime.FileFilter{{DisplayName: name, Pattern: pattern}}
	}
	return wruntime.OpenFileDialog(c.Ctx(), opts)
}

// ChooseDir ouvre un sélecteur de dossier.
func (u *UI) ChooseDir(title string) (string, error) {
	c := u.c
	return wruntime.OpenDirectoryDialog(c.Ctx(), wruntime.OpenDialogOptions{Title: title, CanCreateDirectories: true})
}

// ChooseSave ouvre une boîte « Enregistrer sous ».
func (u *UI) ChooseSave(title, def, pattern string) (string, error) {
	c := u.c
	opts := wruntime.SaveDialogOptions{Title: title, DefaultFilename: def}
	if pattern != "" {
		opts.Filters = []wruntime.FileFilter{{DisplayName: pattern, Pattern: pattern}}
	}
	return wruntime.SaveFileDialog(c.Ctx(), opts)
}

// CopyText copie un texte dans le presse-papiers.
func (u *UI) CopyText(text string) error {
	c := u.c
	return wruntime.ClipboardSetText(c.Ctx(), text)
}

// ReadText lit un fichier texte produit par l'outil (rapport Markdown…).
func (u *UI) ReadText(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}

// RelaunchAdmin relance l'outil élevé puis ferme l'instance courante.
func (u *UI) RelaunchAdmin() error {
	c := u.c
	if err := winutil.RelaunchElevated(nil); err != nil {
		return err
	}
	wruntime.Quit(c.Ctx())
	return nil
}

// UI regroupe les méthodes exposées au JavaScript (window.go.gui.UI) ;
// Common reste l'API Go des outils et n'est pas exposée.
type UI struct {
	c *Common
}

// mergedFS sert /common/* depuis les actifs communs et le reste depuis le
// front de l'outil.
type mergedFS struct {
	common fs.FS
	tool   fs.FS
}

func (m mergedFS) Open(name string) (fs.File, error) {
	if strings.HasPrefix(name, "common/") {
		return m.common.Open(strings.TrimPrefix(name, "common/"))
	}
	return m.tool.Open(name)
}

// Assets construit le système de fichiers servi au WebView.
func Assets(front fs.FS) fs.FS {
	common, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return mergedFS{common: common, tool: front}
}

func webviewDir(tool string) string {
	dir := filepath.Join(winutil.ExeDir(), tool+"-data", "webview2")
	if err := os.MkdirAll(dir, 0o700); err == nil {
		return dir
	}
	return filepath.Join(os.TempDir(), "etabli-"+tool+"-webview2")
}

// Run lance l'interface : front contient index.html (et ses scripts) ; app
// est la structure de l'outil exposée au JavaScript (window.go.main.App).
// startup reçoit Common une fois la fenêtre prête.
func Run(tool *cli.Tool, lang string, front fs.FS, app any, startup func(*Common)) int {
	winutil.DetachConsoleIfOwned()
	c := &Common{tool: tool, lang: i18n.Normalize(lang), host: winutil.Host()}
	err := wails.Run(&options.App{
		Title:     tool.Title.In(lang) + " — Établi",
		Width:     1240,
		Height:    820,
		MinWidth:  980,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: Assets(front),
		},
		OnStartup: func(ctx context.Context) {
			c.mu.Lock()
			c.ctx = ctx
			c.mu.Unlock()
			if startup != nil {
				startup(c)
			}
		},
		Bind: []any{&UI{c: c}, app},
		Windows: &windows.Options{
			WebviewUserDataPath: webviewDir(tool.Name),
		},
	})
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		return suite.ExitError
	}
	return suite.ExitOK
}

// RunResult est le résultat d'une commande exécutée depuis l'interface.
type RunResult struct {
	Code   int         `json:"code"`
	Out    string      `json:"out"`
	Result *ResultView `json:"result"`
	Error  string      `json:"error,omitempty"`
}

// ResultView est result.json v2 tel que le voient les interfaces : les
// données propres à l'outil (« extra.data ») en « data » et le résumé en
// lignes, comme dans le contrat Établi v1 que les écrans attendent.
type ResultView struct {
	*cli.Result
	Summary []suite.Text    `json:"summary"`
	Data    json.RawMessage `json:"data,omitempty"`
	Command string          `json:"command,omitempty"`
	Mode    string          `json:"mode,omitempty"`
}

// View construit la vue d'un résultat.
func View(res *cli.Result) *ResultView {
	v := &ResultView{Result: res}
	var ex cli.Extra
	if len(res.Extra) > 0 && json.Unmarshal(res.Extra, &ex) == nil {
		v.Data, v.Command, v.Mode = ex.Data, ex.Command, ex.Mode
	}
	fr, nl, en := strings.Split(res.Summary.FR, "\n"), strings.Split(res.Summary.NL, "\n"), strings.Split(res.Summary.EN, "\n")
	at := func(l []string, i int) string {
		if i < len(l) {
			return l[i]
		}
		return ""
	}
	for i := range fr {
		v.Summary = append(v.Summary, suite.Text{FR: fr[i], NL: at(nl, i), EN: at(en, i)})
	}
	return v
}

var runMu sync.Mutex

// RunCommand exécute une commande de l'outil en interne (mêmes sorties que
// la CLI) et relit result.json. args ne contient ni --out ni --lang.
func (c *Common) RunCommand(out string, args ...string) RunResult {
	runMu.Lock()
	defer runMu.Unlock()
	if out == "" {
		out = c.DefaultOut()
	}
	c.tool.OnProgress = func(pct int, label string) { c.Emit("progress", pct, label) }
	defer func() { c.tool.OnProgress = nil }()
	var errb strings.Builder
	full := append(append([]string{}, args...), "--out", out, "--lang", c.Lang(), "--quiet")
	code := c.tool.MainIO(full, io.Discard, &errb)
	rr := RunResult{Code: code, Out: out, Error: strings.TrimSpace(errb.String())}
	if res, err := ReadResult(out); err == nil {
		rr.Result = res
	} else if rr.Error == "" {
		rr.Error = err.Error()
	}
	return rr
}

// ReadResult relit result.json d'un dossier de sortie (vue des interfaces).
func ReadResult(out string) (*ResultView, error) {
	b, err := os.ReadFile(filepath.Join(out, cli.ResultFile))
	if err != nil {
		return nil, err
	}
	var res cli.Result
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, err
	}
	return View(&res), nil
}
