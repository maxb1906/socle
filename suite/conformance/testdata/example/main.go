// Outil d'exemple pour les tests du kit de conformité. EXAMPLE_MISBEHAVE
// le fait enfreindre le contrat : « home » écrit dans le dossier personnel,
// « garbage » écrit du texte non JSON sur la sortie standard.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

var tool = suite.ToolFunc{
	M: suite.Manifest{
		Tool: "exemple", Version: "1.0.0", Domain: "test", Scope: suite.ScopeMachine,
		Profiles: []suite.Profile{
			{ID: "rapide", Label: suite.T("Rapide", "Quick"), DurationS: 1, Remote: true, Params: map[string]any{"n": 3.0}},
			{ID: "lent", Label: suite.T("Lent", "Slow"), DurationS: 60},
		},
		Outputs: []string{"html"},
	},
	F: func(ctx context.Context, req *suite.Request, em *suite.Emitter) (*suite.Result, error) {
		switch os.Getenv("EXAMPLE_MISBEHAVE") {
		case "home":
			home, _ := os.UserHomeDir()
			_ = os.WriteFile(filepath.Join(home, "trace.txt"), []byte("x"), 0o644)
		case "garbage":
			fmt.Println("hello")
		}
		em.Phase("collect", suite.T("Collecte", "Collect"))
		if req.Profile == "lent" {
			select {
			case <-ctx.Done():
				return &suite.Result{Summary: suite.T("Interrompu", "Interrupted")}, nil
			case <-time.After(time.Minute):
			}
		}
		em.Progress(50)
		_ = os.WriteFile(filepath.Join(req.Out, "rapport.html"), []byte("<p>ok</p>"), 0o644)
		f := suite.Finding{ID: "EX-001", Severity: suite.SevMedium, Title: suite.T("Exemple", "Example")}
		em.Finding(f)
		em.Progress(100)
		return &suite.Result{Summary: suite.T3("Un point moyen.", "Eén middelmatig punt.", "One medium finding."), Findings: []suite.Finding{f}}, nil
	},
}

// withCatalog publie le catalogue des constats (« suite catalog »).
type withCatalog struct{ suite.ToolFunc }

func (withCatalog) Catalog() []suite.CatalogEntry {
	if os.Getenv("EXAMPLE_MISBEHAVE") == "catalog" {
		return []suite.CatalogEntry{{ID: "EX-001", Severity: "grave"}}
	}
	return []suite.CatalogEntry{{ID: "EX-001", Severity: suite.SevMedium, Title: suite.T("Exemple", "Example"),
		Fix: suite.T("Rien à faire.", "Nothing to do.")}}
}

func main() {
	if suite.IsSuiteCommand(os.Args[1:]) {
		os.Exit(suite.Main(os.Args[2:], withCatalog{tool}, os.Stdout, os.Stderr))
	}
	fmt.Println("interface native (jamais en mode suite)")
}
