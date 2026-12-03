package edition

import "testing"

// Chaque outil du registre est unique, rattaché à une suite connue et à un domaine.
func TestRegistryUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, tl := range Registry {
		if seen[tl.ID] {
			t.Errorf("outil en double : %s", tl.ID)
		}
		seen[tl.ID] = true
		if tl.Name == "" || tl.Base == "" || tl.Domain == "" {
			t.Errorf("outil incomplet : %+v", tl)
		}
		switch tl.Suite {
		case Geometre, Casse, Etabli, Feuillet:
		default:
			t.Errorf("%s : suite inconnue %q", tl.ID, tl.Suite)
		}
	}
	for _, id := range []string{"faitage", "huisserie", "diapason", "poincon", "rabot", "furet"} {
		if Lookup(id) == nil {
			t.Errorf("%s absent du registre", id)
		}
	}
}
