//go:build !windows

package procutil

import "os/exec"

func hide(*exec.Cmd) {}

func open(path string) error {
	for _, c := range []string{"xdg-open", "open"} {
		if p, err := exec.LookPath(c); err == nil {
			return exec.Command(p, path).Start()
		}
	}
	return nil
}
