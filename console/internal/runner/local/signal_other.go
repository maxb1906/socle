//go:build !windows

package local

import "os"

// interrupt demande à l'outil de s'arrêter proprement (résultat partiel).
func interrupt(p *os.Process) { _ = p.Signal(os.Interrupt) }
