package uikit

import (
	"io/fs"
	"os/exec"
	"testing"
	"testing/fstest"
)

func TestMerge(t *testing.T) {
	m := Merge(fstest.MapFS{"index.html": {Data: []byte("<html>")}})
	for _, p := range []string{"index.html", "uikit/casse.js", "uikit/casse.css"} {
		if _, err := fs.ReadFile(m, p); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if _, err := fs.ReadFile(m, "uikit/absent.js"); err == nil {
		t.Fatal("fichier inexistant")
	}
}

func TestJS(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node absent")
	}
	out, err := exec.Command("node", "--test", "assets/casse.test.cjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%s", out)
	}
}
