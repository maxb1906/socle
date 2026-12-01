package winutil

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// HostInfo décrit le poste et l'utilisateur courant.
type HostInfo struct {
	Name    string `json:"name"`
	Domain  string `json:"domain,omitempty"`
	OS      string `json:"os"`
	Edition string `json:"edition,omitempty"`
	Build   int    `json:"build"`
	UBR     int    `json:"ubr"`
	Arch    string `json:"arch"`
	User    string `json:"user"`
	Admin   bool   `json:"admin"`
}

// OSName construit un libellé « Windows 11 Pro 24H2 (26100.2605) » à partir
// des valeurs du registre. ProductName vaut encore « Windows 10 » sur
// Windows 11 : la build fait foi (≥ 22000).
func OSName(product, displayVersion string, build, ubr int) string {
	name := product
	if build >= 22000 {
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	if displayVersion != "" {
		name += " " + displayVersion
	}
	if build > 0 {
		name += " (" + strconv.Itoa(build)
		if ubr > 0 {
			name += "." + strconv.Itoa(ubr)
		}
		name += ")"
	}
	return strings.TrimSpace(name)
}

// ExeDir renvoie le dossier de l'exécutable courant.
func ExeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Dir(exe)
}

// ToolsDirName est le dossier des outils sous la racine de la suite :
// etabli.exe à la racine, baluchon.exe, loupe.exe, equerre.exe et purge.exe
// dans outils\.
const ToolsDirName = "outils"

// SuiteDir renvoie la racine de la suite : le dossier parent quand l'exe est
// rangé dans outils\, sinon le dossier de l'exe.
func SuiteDir() string {
	dir := ExeDir()
	if strings.EqualFold(filepath.Base(dir), ToolsDirName) {
		return filepath.Dir(dir)
	}
	return dir
}

// FindBeside cherche un exécutable tiers posé à côté de l'outil, dans le
// dossier outils\ de la suite ou dans tools\ (jamais téléchargé). Renvoie ""
// si absent.
func FindBeside(names ...string) string {
	dir, suite := ExeDir(), SuiteDir()
	for _, n := range names {
		for _, p := range []string{filepath.Join(dir, n), filepath.Join(suite, ToolsDirName, n), filepath.Join(dir, "tools", n)} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// CmdOutput est le résultat d'une commande externe.
type CmdOutput struct {
	Stdout []byte
	Stderr []byte
	Code   int
}

// Runner exécute des commandes externes (uniquement quand aucune API
// n'existe : powercfg, dsregcmd, DISM, sfc…). Les tests le remplacent.
type Runner interface {
	Run(ctx context.Context, timeout time.Duration, name string, args ...string) (CmdOutput, error)
}

// ExecRunner exécute réellement les commandes, sans fenêtre.
type ExecRunner struct{}

// Run lance la commande et attend sa fin (ou le délai).
func (ExecRunner) Run(ctx context.Context, timeout time.Duration, name string, args ...string) (CmdOutput, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	HideWindow(cmd)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	res := CmdOutput{Stdout: []byte(out.String()), Stderr: []byte(errb.String())}
	if cmd.ProcessState != nil {
		res.Code = cmd.ProcessState.ExitCode()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		err = nil
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return res, err
}

// FakeRunner renvoie des sorties préparées, indexées par « nom arg1 arg2 ».
type FakeRunner struct {
	Outputs map[string]CmdOutput
	Calls   []string
}

// Run renvoie la sortie préparée ou une erreur « introuvable ».
func (f *FakeRunner) Run(_ context.Context, _ time.Duration, name string, args ...string) (CmdOutput, error) {
	key := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.Calls = append(f.Calls, key)
	if o, ok := f.Outputs[key]; ok {
		return o, nil
	}
	return CmdOutput{}, ErrNotFound
}

// JoinArgs assemble une ligne de commande Windows en respectant les règles
// de CommandLineToArgvW (guillemets et barres obliques inverses).
func JoinArgs(args []string) string {
	var b strings.Builder
	for i, a := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(QuoteArg(a))
	}
	return b.String()
}

// QuoteArg protège un argument pour CommandLineToArgvW.
func QuoteArg(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\n\v\"") {
		return a
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, c := range a {
		switch c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes*2+1))
			b.WriteByte('"')
			slashes = 0
			continue
		default:
			b.WriteString(strings.Repeat(`\`, slashes))
			slashes = 0
			b.WriteRune(c)
			continue
		}
	}
	b.WriteString(strings.Repeat(`\`, slashes*2))
	b.WriteByte('"')
	return b.String()
}
