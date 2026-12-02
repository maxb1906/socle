// Package procutil règle le lancement des processus enfants (outils,
// PowerShell, navigateur) : jamais de fenêtre console, arrêt propre.
package procutil

import "os/exec"

// Hide empêche l'ouverture d'une fenêtre console pour le processus (Windows).
func Hide(cmd *exec.Cmd) { hide(cmd) }

// Open ouvre un fichier ou un dossier avec l'application par défaut.
func Open(path string) error { return open(path) }
