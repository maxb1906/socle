//go:build windows

package planifie

import (
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/maxb1906/socle/v2/console/internal/procutil"
)

// Schtasks exécute schtasks.exe (System32), sans fenêtre.
func Schtasks(args ...string) (string, error) {
	sys, _ := windows.GetSystemDirectory()
	cmd := exec.Command(filepath.Join(sys, "schtasks.exe"), args...) //nolint:gosec // G204 : outil système, arguments construits par la console
	procutil.Hide(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Removable indique si le chemin est sur un support amovible (clé USB).
func Removable(p string) bool {
	vol := filepath.VolumeName(p)
	if vol == "" || strings.HasPrefix(vol, `\\`) {
		return false
	}
	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false
	}
	return windows.GetDriveType(root) == windows.DRIVE_REMOVABLE
}
