// Package datadir résout le dossier de données d'un outil selon le contrat
// v2 : tout dans <outil>-data/ à côté de l'exe (ou dans --data fourni par
// la console) ; repli sur %LOCALAPPDATA% seulement si le support de l'exe
// est en lecture seule, puis sur le dossier temporaire.
//
// Le paquet n'importe aucune pile réseau (utilisé par Feuillet).
package datadir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EnvVar renvoie la variable d'environnement qui force le dossier de données
// d'un outil : <OUTIL>_DATA (ex. PRESSE_DATA).
func EnvVar(tool string) string {
	return strings.ToUpper(strings.ReplaceAll(tool, "-", "_")) + "_DATA"
}

// Resolve renvoie le dossier de données de tool (absolu, non créé) :
// explicit (option --data) s'il est donné, sinon la variable <OUTIL>_DATA,
// sinon <dossier de l'exe>/<outil>-data s'il est inscriptible, sinon
// %LOCALAPPDATA%/<outil>-data (ou l'équivalent XDG), sinon le dossier
// temporaire.
func Resolve(tool, explicit string) string {
	for _, d := range []string{explicit, os.Getenv(EnvVar(tool))} {
		if d != "" {
			if abs, err := filepath.Abs(d); err == nil {
				return abs
			}
			return d
		}
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		d := filepath.Join(filepath.Dir(exe), tool+"-data")
		if Writable(d) {
			return d
		}
	}
	if base := userBase(); base != "" {
		return filepath.Join(base, tool+"-data")
	}
	return filepath.Join(os.TempDir(), tool+"-data")
}

// Sub renvoie un sous-dossier du dossier de données, créé s'il manque
// (« journal », « webview2 »…). En cas d'échec, le dossier temporaire.
func Sub(tool, explicit, name string) string {
	d := filepath.Join(Resolve(tool, explicit), name)
	if err := os.MkdirAll(d, 0o700); err != nil {
		d = filepath.Join(os.TempDir(), tool+"-data", name)
		_ = os.MkdirAll(d, 0o700)
	}
	return d
}

func userBase() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("LOCALAPPDATA")
	}
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return d
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".local", "state")
	}
	return ""
}

// Writable indique si dir existe ou peut être créé et accepte un fichier.
// Un dossier créé pour le test et resté vide est retiré.
func Writable(dir string) bool {
	_, statErr := os.Stat(dir)
	created := os.IsNotExist(statErr)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		if created {
			_ = os.Remove(dir)
		}
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	if created {
		_ = os.Remove(dir) // créé à la première écriture réelle
	}
	return true
}
