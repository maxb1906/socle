package target

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fixture(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "imports", name)
}

func TestImportArpent(t *testing.T) {
	ts, site, err := ImportArpent(fixture("arpent-site.json"))
	if err != nil {
		t.Fatal(err)
	}
	if site != "ACME Siège" || len(ts) != 3 {
		t.Fatalf("%q %+v", site, ts)
	}
	hosts := map[string]bool{}
	for _, x := range ts {
		hosts[x.Host] = true
		if x.Source != SourceArpent {
			t.Error(x.Source)
		}
	}
	for _, h := range []string{"pc-accueil.acme.local", "192.168.1.11", "srv-fichiers"} {
		if !hosts[h] {
			t.Errorf("%s absent : %v", h, hosts)
		}
	}
}

func TestImportTrousseau(t *testing.T) {
	all, err := ImportTrousseau(fixture("trousseau-export.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	// PC-02 désactivé et LINUX1 exclus.
	if len(all) != 3 {
		t.Fatalf("%+v", all)
	}
	postes, _ := ImportTrousseau(fixture("trousseau-export.json"), "OU=Postes,OU=Siege")
	if len(postes) != 1 || postes[0].Host != "pc-01.acme.local" || postes[0].Note == "" {
		t.Fatalf("%+v", postes)
	}
	if _, err := ImportTrousseau(fixture("arpent-site.json"), ""); err != nil {
		t.Logf("export Arpent lu comme Trousseau : %v", err)
	}
}

// TestImportTrousseauReal : extrait réel de « trousseau export » (lab de
// Trousseau 1.0.0) : AZUREADSSOACC$ (sans système) n'est pas une cible.
func TestImportTrousseauReal(t *testing.T) {
	all, err := ImportTrousseau(fixture("trousseau-lab.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	var hosts []string
	for _, x := range all {
		hosts = append(hosts, x.Host)
	}
	if len(all) != 6 || strings.Contains(strings.Join(hosts, " "), "azureadssoacc") {
		t.Fatalf("%v", hosts)
	}
	postes, _ := ImportTrousseau(fixture("trousseau-lab.json"), "OU=Postes")
	if len(postes) != 2 || postes[0].Source != SourceTrousseau {
		t.Fatalf("%+v", postes)
	}
}

func TestGroups(t *testing.T) {
	dir := t.TempDir()
	g := Group{Name: "Postes", Client: "ACME", Site: "Siège", Targets: []Target{{Name: "PC-01", Host: "pc-01"}}}
	if err := SaveGroup(dir, g); err != nil {
		t.Fatal(err)
	}
	g.Targets = append(g.Targets, Target{Name: "PC-02", Host: "pc-02"})
	_ = SaveGroup(dir, g)
	_ = SaveGroup(dir, Group{Name: "Postes", Client: "Autre", Targets: []Target{{Name: "X", Host: "x"}}})
	gs, _ := LoadGroups(dir)
	if len(gs) != 2 {
		t.Fatalf("%+v", gs)
	}
	if FindGroup(gs, "postes", "", "") != nil {
		t.Error("nom ambigu accepté")
	}
	if f := FindGroup(gs, "postes", "acme", ""); f == nil || len(f.Targets) != 2 {
		t.Errorf("%+v", f)
	}
	if err := DeleteGroup(dir, Group{Name: "Postes", Client: "Autre"}); err != nil {
		t.Fatal(err)
	}
	if gs, _ := LoadGroups(dir); len(gs) != 1 {
		t.Error("suppression")
	}
}
