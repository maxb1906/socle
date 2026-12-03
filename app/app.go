// Package app est le squelette commun d'un outil des suites : un seul exe
// qui ouvre la GUI sans argument et passe en mode CLI headless sinon.
//
// Ce paquet n'importe aucune pile réseau. La GUI est fournie par un paquet
// « runner » qui s'enregistre via SetGUIRunner : wailsgui (Presse, Trame,
// Mire, Console) ou edgegui (Feuillet, sans réseau).
package app

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"

	"github.com/maxb1906/socle/v2/buildinfo"
	"github.com/maxb1906/socle/v2/crash"
	"github.com/maxb1906/socle/v2/datadir"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winapi"
	"path/filepath"
	"runtime/debug"
)

// Context est passé à chaque commande CLI et méthode GUI.
type Context struct {
	context.Context
	L       i18n.Localizer
	Tool    *Tool
	Journal *safety.Journal
	Confirm safety.Confirmer
	// Emit envoie un événement à la GUI (no-op en CLI).
	Emit func(event string, data any)
	// Host donne accès aux dialogues natifs (nil en CLI).
	Host Host
	Out  io.Writer // sortie humaine (CLI) ; io.Discard en GUI
	// Flags communs (CLI).
	Yes, DryRun, Quiet bool
}

// T raccourci de traduction.
func (c *Context) T(key string, args ...any) string { return c.L.T(key, args...) }

// NewReport crée un rapport pré-rempli (poste, langue, version).
func (c *Context) NewReport(titleKey string) *report.Report {
	r := report.New(c.Tool.Suite, c.Tool.ID, buildinfo.Version, c.L.Lang, c.T(titleKey))
	si := winapi.System()
	r.Host = report.Host{Name: si.Hostname, OS: si.OS, User: si.User, Elevated: si.Elevated}
	return r
}

// FinishReport ajoute le journal de session et clôt le rapport.
func (c *Context) FinishReport(r *report.Report) {
	if c.Journal != nil {
		r.Actions = append(r.Actions, c.Journal.Entries()...)
	}
	r.Finish()
}

// Command est une sous-commande CLI.
type Command struct {
	Name     string
	Summary  string // clé i18n
	Usage    string // syntaxe (non traduite)
	NeedsNet bool   // documentaire
	Run      func(c *Context, args []string) (*report.Report, error)
}

// Method est une méthode exposée au frontend.
type Method func(c *Context, args json.RawMessage) (any, error)

// Host fournit les services natifs de la fenêtre GUI.
type Host interface {
	OpenFiles(title string, filters []FileFilter, multiple bool) ([]string, error)
	SaveFile(title, defaultName string, filters []FileFilter) (string, error)
	PickFolder(title string) (string, error)
	OpenPath(path string) error // ouvre un fichier/dossier avec l'application par défaut
}

// FileFilter est un filtre de dialogue de fichiers.
type FileFilter struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"` // "*.pdf;*.PDF"
}

// Tool décrit un outil.
type Tool struct {
	ID       string // "presse"
	Suite    string // "casse"
	TitleKey string // clé i18n du titre de fenêtre
	Width    int
	Height   int
	Commands []Command
	Methods  map[string]Method
	Assets   fs.FS // frontend (index.html à la racine)
	// Offline affiche le badge « hors ligne » (Feuillet).
	Offline bool
	// OnGUIStart est appelé au démarrage de la GUI (facultatif).
	OnGUIStart func(c *Context)
	// FileDrop reçoit les fichiers déposés sur la fenêtre (facultatif).
	FileDrop func(c *Context, paths []string)
	// Contract décrit l'interface machine (suite info/run, contrat v2).
	Contract *Contract
}

// GUIRunner ouvre la fenêtre de l'outil.
type GUIRunner func(t *Tool) error

var guiRunner GUIRunner

// SetGUIRunner enregistre le runner GUI (appelé par wailsgui/edgegui).
func SetGUIRunner(r GUIRunner) { guiRunner = r }

// Main est le point d'entrée des exe.
func Main(t *Tool) { os.Exit(Run(t, os.Args[1:])) }

// Run exécute l'outil avec les arguments donnés et renvoie le code de sortie.
func Run(t *Tool, args []string) int {
	if t.Suite == "" {
		t.Suite = "casse"
	}
	// Interface machine : avant toute interface et sans rattacher de console
	// (un exe graphique écrit dans les poignées héritées).
	if suite.IsSuiteCommand(args) {
		return runSuite(t, args[1:])
	}
	if len(args) == 0 && guiRunner != nil {
		if err := guiRunner(t); err != nil {
			attachConsole()
			l := i18n.For(i18n.Detect())
			_, _ = io.WriteString(os.Stderr, l.T("app.error")+": "+err.Error()+"\n")
			return report.ExitError
		}
		return report.ExitOK
	}
	attachConsole()
	// Plantage : rapport local dans <outil>-data/plantages (socle/crash).
	defer func() {
		if p := recover(); p != nil {
			dir := filepath.Join(datadir.Resolve(t.ID, DataDir), crash.DirName)
			crash.Handle(t.ID, buildinfo.Version, args, dir, os.Stderr, p, debug.Stack())
			os.Exit(report.ExitError)
		}
	}()
	return runCLI(t, args, os.Stdin, os.Stdout, os.Stderr)
}

// DataDir est le dossier de données imposé par l'option commune --data
// (vide : <outil>-data à côté de l'exe, voir socle/datadir).
var DataDir string
