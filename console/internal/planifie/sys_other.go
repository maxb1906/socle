//go:build !windows

package planifie

import "errors"

// Schtasks n'existe que sous Windows.
func Schtasks(...string) (string, error) {
	return "", errors.New("planificateur de tâches Windows uniquement")
}

// Removable : jamais hors Windows.
func Removable(string) bool { return false }
