//go:build !windows

package winutil

import (
	"os/exec"
	"time"
)

// DetachConsoleIfOwned ne fait rien hors Windows.
func DetachConsoleIfOwned() {}

// RunElevated n'est disponible que sous Windows.
func RunElevated(string, []string) (int, error) { return -1, ErrNotWindows }

// RelaunchElevated n'est disponible que sous Windows.
func RelaunchElevated([]string) error { return ErrNotWindows }

// ShellOpen ouvre un fichier avec xdg-open (confort de développement).
func ShellOpen(path string) error { return exec.Command("xdg-open", path).Start() }

// EnablePrivilege n'est disponible que sous Windows.
func EnablePrivilege(string) error { return ErrNotWindows }

// LoadHive n'est disponible que sous Windows.
func LoadHive(string, string) error { return ErrNotWindows }

// UnloadHive n'est disponible que sous Windows.
func UnloadHive(string) error { return ErrNotWindows }

// Uptime n'est disponible que sous Windows.
func Uptime() time.Duration { return 0 }

// FileVersion contient les informations de version d'un exécutable.
type FileVersion struct {
	Company     string
	Product     string
	FileVersion string
	Description string
}

// GetFileVersion n'est disponible que sous Windows.
func GetFileVersion(string) (FileVersion, error) { return FileVersion{}, ErrNotWindows }
