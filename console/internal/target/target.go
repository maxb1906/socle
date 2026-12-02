// Package target décrit les cibles d'un bilan : cette machine, des machines
// du réseau (noms, IP, plages), un fichier, un import Arpent ou Trousseau,
// ou un groupe enregistré par client / site.
package target

import (
	"os"
	"strings"
)

// Sources d'une cible.
const (
	SourceLocal     = "local"
	SourceManual    = "manual"
	SourceFile      = "file"
	SourceArpent    = "arpent"
	SourceTrousseau = "trousseau"
	SourceGroup     = "group"
)

// Target est une machine ciblée.
type Target struct {
	// Name est le nom affiché et le nom du dossier de la machine.
	Name string `json:"name" yaml:"name"`
	// Host est l'adresse jointe par WinRM (nom DNS ou IP) ; vide pour la machine locale.
	Host   string `json:"host,omitempty" yaml:"host,omitempty"`
	Local  bool   `json:"local,omitempty" yaml:"local,omitempty"`
	Source string `json:"source,omitempty" yaml:"source,omitempty"`
	Note   string `json:"note,omitempty" yaml:"note,omitempty"` // OU, type d'appareil…
}

// LocalName est le mot-clé de la machine courante.
const LocalName = "local"

// Local renvoie la machine courante.
func Local() Target {
	h, err := os.Hostname()
	if err != nil || h == "" {
		h = "LOCALHOST"
	}
	return Target{Name: strings.ToUpper(h), Local: true, Source: SourceLocal}
}

// IsLocal indique si s désigne la machine courante.
func IsLocal(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == LocalName || s == "." {
		return true
	}
	h, _ := os.Hostname()
	return h != "" && strings.EqualFold(s, h)
}

// Remote renvoie le nombre de cibles distantes.
func Remote(ts []Target) int {
	n := 0
	for _, t := range ts {
		if !t.Local {
			n++
		}
	}
	return n
}
