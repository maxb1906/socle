//go:build windows

package local

import "os"

// interrupt : sans console partagée, Windows ne permet pas d'envoyer Ctrl+C à
// un processus enfant isolé ; l'outil respecte déjà --deadline, on l'arrête.
func interrupt(p *os.Process) { _ = p.Kill() }
