// Package crash écrit un rapport local quand un outil des suites plante
// (panique Go, ou erreur fatale du runtime captée par debug.SetCrashOutput).
// Rien n'est envoyé : le technicien joint le rapport au ticket, la console le
// range dans le dossier d'intervention. Aucune donnée personnelle : ni
// valeurs d'arguments (mots de passe, chemins de clients), ni variables
// d'environnement, ni nom de machine. Go pur, sans réseau.
package crash

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/buildinfo"
)

// DirName est le sous-dossier des rapports dans le dossier de données de l'outil.
const DirName = "plantages"

// Keep est le nombre de rapports conservés par dossier.
const Keep = 20

// Report est un rapport de plantage.
type Report struct {
	Tool      string    `json:"tool"`
	Version   string    `json:"version"`
	Commit    string    `json:"commit,omitempty"`
	BuildDate string    `json:"build_date,omitempty"`
	OS        string    `json:"os"`
	Arch      string    `json:"arch"`
	Go        string    `json:"go"`
	Time      time.Time `json:"time"`
	Command   []string  `json:"command"` // sous-commandes et noms d'options seulement
	Fatal     bool      `json:"fatal"`   // erreur fatale du runtime (non récupérable)
	Panic     string    `json:"panic"`
	Stack     string    `json:"stack"`
}

// New construit un rapport pour une panique récupérée.
func New(tool, version string, args []string, panicValue any, stack []byte) Report {
	bi := buildinfo.Get()
	if version == "" {
		version = bi.Version
	}
	return Report{Tool: tool, Version: version, Commit: bi.Commit, BuildDate: bi.Date,
		OS: runtime.GOOS, Arch: runtime.GOARCH, Go: runtime.Version(), Time: time.Now().UTC(),
		Command: SanitizeArgs(args), Panic: fmt.Sprint(panicValue), Stack: string(stack)}
}

// SanitizeArgs ne garde que ce qui ne peut pas contenir de donnée : les mots
// de commande (lettres minuscules, chiffres, tirets, avant toute option) et
// les noms d'options (« --out », sans valeur). Le reste devient « … ».
func SanitizeArgs(args []string) []string {
	out := []string{}
	words := true
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "-"):
			words = false
			name, _, _ := strings.Cut(a, "=")
			if isWord(strings.TrimLeft(name, "-")) {
				out = append(out, name)
			} else {
				out = append(out, "-…")
			}
		case words && isWord(a):
			out = append(out, a)
		default:
			words = false
			if len(out) == 0 || out[len(out)-1] != "…" {
				out = append(out, "…")
			}
		}
	}
	return out
}

func isWord(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// Text rend le rapport lisible (français et anglais).
func (r Report) Text() string {
	var b strings.Builder
	kind := "panique / panic"
	if r.Fatal {
		kind = "erreur fatale / fatal error"
	}
	fmt.Fprintf(&b, "Rapport de plantage / Crash report — %s %s\n", r.Tool, r.Version)
	fmt.Fprintf(&b, "Date        : %s\n", r.Time.Format(time.RFC3339))
	fmt.Fprintf(&b, "Type        : %s\n", kind)
	fmt.Fprintf(&b, "Build       : commit %s, %s, %s\n", orDash(r.Commit), orDash(r.BuildDate), r.Go)
	fmt.Fprintf(&b, "Système     : %s/%s\n", r.OS, r.Arch)
	fmt.Fprintf(&b, "Commande    : %s\n", strings.Join(r.Command, " "))
	fmt.Fprintf(&b, "Message     : %s\n\n", r.Panic)
	b.WriteString("Aucune donnée n'a été envoyée. Joindre ce fichier au ticket. / Nothing was sent. Attach this file to the ticket.\n\n")
	b.WriteString(r.Stack)
	if !strings.HasSuffix(r.Stack, "\n") {
		b.WriteString("\n")
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// Write écrit plantage-<horodatage>.txt et .json dans dir (créé), puis ne
// garde que les Keep rapports les plus récents ; renvoie le chemin du .txt.
func (r Report) Write(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := "plantage-" + r.Time.Format("20060102-150405")
	for i := 2; exists(filepath.Join(dir, base+".txt")); i++ {
		base = fmt.Sprintf("plantage-%s-%d", r.Time.Format("20060102-150405"), i)
	}
	txt := filepath.Join(dir, base+".txt")
	if err := os.WriteFile(txt, []byte(r.Text()), 0o644); err != nil {
		return "", err
	}
	js, _ := json.MarshalIndent(r, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, base+".json"), append(js, '\n'), 0o644); err != nil {
		return txt, err
	}
	prune(dir)
	return txt, nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// List renvoie les rapports .txt de dir, du plus récent au plus ancien.
func List(dir string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, "plantage-*.txt"))
	sort.Sort(sort.Reverse(sort.StringSlice(m)))
	return m
}

func prune(dir string) {
	l := List(dir)
	for _, p := range l[min(len(l), Keep):] {
		_ = os.Remove(p)
		_ = os.Remove(strings.TrimSuffix(p, ".txt") + ".json")
	}
}

// Collect copie les rapports de src (.txt et .json) écrits depuis since
// (zéro : tous) dans dst ; renvoie les fichiers copiés. Un dossier src absent
// n'est pas une erreur.
func Collect(src, dst string, since time.Time) ([]string, error) {
	var out []string
	for _, p := range List(src) {
		if fi, err := os.Stat(p); err != nil || fi.ModTime().Before(since) {
			continue
		}
		for _, f := range []string{p, strings.TrimSuffix(p, ".txt") + ".json"} {
			if !exists(f) {
				continue
			}
			d := filepath.Join(dst, filepath.Base(f))
			if err := copyFile(f, d); err != nil {
				return out, err
			}
			out = append(out, d)
		}
	}
	return out, nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src) //nolint:gosec // G304 : rapport du dossier de données de l'outil
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	o, err := os.Create(dst) //nolint:gosec // G304 : dossier d'intervention
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		_ = o.Close()
		return err
	}
	return o.Close()
}

// Recover, différé dans main, transforme une panique en rapport écrit dans
// dir puis appelle exit(3) (erreur d'exécution du contrat). Sans panique,
// ne fait rien.
//
//	defer crash.Recover("feuillet", version, os.Args[1:], dir, os.Stderr, os.Exit)
func Recover(tool, version string, args []string, dir string, stderr io.Writer, exit func(int)) {
	p := recover()
	if p == nil {
		return
	}
	Handle(tool, version, args, dir, stderr, p, debug.Stack())
	exit(3)
}

// Handle écrit le rapport d'une panique déjà récupérée et l'annonce sur stderr.
func Handle(tool, version string, args []string, dir string, stderr io.Writer, p any, stack []byte) string {
	r := New(tool, version, args, p, stack)
	path, err := r.Write(dir)
	if stderr != nil {
		if err != nil {
			fmt.Fprintf(stderr, "%s : plantage (%v) ; rapport non écrit : %v\n", tool, p, err)
		} else {
			fmt.Fprintf(stderr, "%s : plantage (%v) — rapport : %s\n", tool, p, path)
		}
	}
	return path
}

// Install capte les erreurs fatales du runtime (non récupérables :
// accès concurrent à une map, débordement de pile…) dans
// dir/en-cours-<pid>.txt via debug.SetCrashOutput. Les fichiers laissés par
// une exécution précédente qui a planté sont d'abord convertis en rapports.
// Appeler la fonction renvoyée à la sortie normale (supprime le fichier).
func Install(tool, version string, args []string, dir string) (done func()) {
	Salvage(tool, version, dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return func() {}
	}
	p := filepath.Join(dir, fmt.Sprintf("en-cours-%d.txt", os.Getpid()))
	f, err := os.Create(p) //nolint:gosec // G304 : dossier de données de l'outil
	if err != nil {
		return func() {}
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		_ = f.Close()
		_ = os.Remove(p)
		return func() {}
	}
	_ = f.Close() // SetCrashOutput a dupliqué le descripteur
	return func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = os.Remove(p)
	}
}

// Salvage convertit en rapports les sorties d'erreur fatale laissées dans dir
// (en-cours-*.txt) par des exécutions terminées ; les fichiers vides ou sans
// trace (processus tué) sont supprimés.
func Salvage(tool, version, dir string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, "en-cours-*.txt"))
	var out []string
	for _, p := range m {
		if p == filepath.Join(dir, fmt.Sprintf("en-cours-%d.txt", os.Getpid())) {
			continue
		}
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(p) //nolint:gosec // G304 : dossier de données de l'outil
		if err != nil {
			continue
		}
		s := string(b)
		if strings.Contains(s, "goroutine ") || strings.Contains(s, "fatal error") || strings.HasPrefix(s, "panic") {
			msg, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
			r := New(tool, version, nil, msg, b)
			r.Fatal, r.Command, r.Time = true, []string{"?"}, fi.ModTime().UTC()
			if path, err := r.Write(dir); err == nil {
				out = append(out, path)
			}
			_ = os.Remove(p)
		} else if len(b) == 0 && !alive(p) {
			_ = os.Remove(p)
		}
	}
	return out
}

// alive : le fichier vide appartient-il peut-être à un processus en cours ?
// Sans moyen portable de le savoir, on garde les fichiers vides récents (24 h).
func alive(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && time.Since(fi.ModTime()) < 24*time.Hour
}
