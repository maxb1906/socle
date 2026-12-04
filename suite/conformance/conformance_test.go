package conformance

import (
	"testing"
	"time"
)

func TestExampleIsConformant(t *testing.T) {
	exe := Build(t, "./testdata/example", "")
	r := Test(t, Options{Command: []string{exe}, Tool: "exemple", Profiles: []string{"rapide"},
		InterruptProfile: "lent", InterruptAfter: 2 * time.Second})
	if !r.OK() {
		t.Fatal("not conformant")
	}
	if len(r.Results) != 1 || r.Results[0].Status != "warn" || len(r.Results[0].Artifacts) != 1 {
		t.Fatalf("result: %+v", r.Results)
	}
}

func TestDetectsViolations(t *testing.T) {
	exe := Build(t, "./testdata/example", "")
	for mode, check := range map[string]string{"home": "run:rapide:no-write-outside", "garbage": "run:rapide:ndjson", "catalog": "catalog:exit"} {
		r, err := Run(Options{Command: []string{exe}, Tool: "exemple", Env: []string{"EXAMPLE_MISBEHAVE=" + mode}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range r.Failures() {
			if c.Name == check {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: check %s did not fail: %+v", mode, check, r.Failures())
		}
	}
	r, _ := Run(Options{Command: []string{exe}, Tool: "autre"})
	if r.OK() {
		t.Error("wrong tool name accepted")
	}
}

func TestOSOwned(t *testing.T) {
	if !osOwned("env/programdata/Microsoft/Windows/UUS/State/_active.uusver") || osOwned("env/programdata/equerre/x.json") || osOwned("env/home/x") {
		t.Fatal("osOwned")
	}
}
