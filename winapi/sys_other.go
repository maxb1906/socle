//go:build !windows

package winapi

import (
	"os"
	"runtime"
)

// System renvoie des informations minimales hors Windows (tests, CLI Linux).
func System() SystemInfo {
	h, _ := os.Hostname()
	return SystemInfo{Hostname: h, OS: runtime.GOOS, User: os.Getenv("USER"), Elevated: os.Geteuid() == 0}
}

// IsElevated indique si le processus tourne en root.
func IsElevated() bool { return os.Geteuid() == 0 }

// OpenPath n'est pas pris en charge hors Windows.
func OpenPath(string) error { return ErrNotWindows }
