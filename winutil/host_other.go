//go:build !windows

package winutil

import (
	"os"
	"os/exec"
	"os/user"
	"runtime"
)

// Host renvoie les informations du poste (version réduite hors Windows).
func Host() HostInfo {
	h := HostInfo{OS: runtime.GOOS, Arch: runtime.GOARCH}
	h.Name, _ = os.Hostname()
	if u, err := user.Current(); err == nil {
		h.User = u.Username
	}
	h.Admin = os.Geteuid() == 0
	return h
}

// IsAdmin indique si le processus a les droits administrateur.
func IsAdmin() bool { return os.Geteuid() == 0 }

// HideWindow ne fait rien hors Windows.
func HideWindow(*exec.Cmd) {}
