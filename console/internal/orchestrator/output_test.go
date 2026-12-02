package orchestrator

import "testing"

func TestStepOutput(t *testing.T) {
	a := &Job{Machine: "PC", Key: "cadastre", OutDir: "/d/PC/cadastre"}
	b := &Job{Machine: "PC", Key: "purge"}
	pl := &Plan{Machines: []*Machine{{Dir: "PC", Jobs: []*Job{a, b}}}}
	if got := stepOutput(pl, b, "{{sortie:cadastre}}/cadastre-selection.json"); got != "/d/PC/cadastre/cadastre-selection.json" {
		t.Fatal(got)
	}
	if got := stepOutput(pl, b, "texte"); got != "texte" {
		t.Fatal(got)
	}
}
