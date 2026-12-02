package catalog_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
	"github.com/maxb1906/socle/v2/suite"
)

func accept(v string) bool { return suite.ContractAccepted(v) }

func TestLoadProbeAndIntegrity(t *testing.T) {
	dir := testkit.Suite(t, "aplomb", "releve", "rodage")
	arch := catalog.LocalArch()
	// Un exe modifié est refusé.
	p := filepath.Join(dir, arch, catalog.ExeName("releve", runtime.GOOS))
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	f.Write([]byte("x"))
	f.Close()
	// Un exe non listé est grisé.
	_ = os.WriteFile(filepath.Join(dir, arch, catalog.ExeName("tamis", runtime.GOOS)), []byte("x"), 0o755)

	c := catalog.Load(dir)
	c.GOOS = runtime.GOOS
	c.Probe(context.Background(), accept)
	if st, err := c.Usable("aplomb", arch); err != nil || st.State != catalog.StateOK || st.Manifest == nil || st.Manifest.Profiles[0].ID != "rapide" {
		t.Fatalf("aplomb: %v %+v", err, st)
	}
	if st := c.Get("rodage", arch); st == nil || st.State != catalog.StateOK || st.Manifest.Tool != "rodage" {
		t.Fatalf("rodage (rodage-cli): %+v", st)
	}
	if st := c.Get("releve", arch); st.State != catalog.StateModified {
		t.Errorf("releve modifié : %s", st.State)
	}
	if st := c.Get("tamis", arch); st == nil || st.State != catalog.StateUnlisted {
		t.Errorf("tamis non listé : %+v", st)
	}
	if _, err := c.Usable("releve", arch); err == nil {
		t.Error("exe modifié accepté")
	}
	if c.ToolManifest("aplomb") == nil {
		t.Error("ToolManifest")
	}
	// Contrat hors plage.
	c2 := catalog.Load(dir)
	c2.GOOS = runtime.GOOS
	c2.Probe(context.Background(), func(string) bool { return false })
	if st := c2.Get("aplomb", arch); st.State != catalog.StateIncompatible {
		t.Errorf("contrat : %s", st.State)
	}
}

func TestMissingManifest(t *testing.T) {
	c := catalog.Load(t.TempDir())
	if c.ManifestErr == "" || len(c.Status) != 0 {
		t.Fatalf("%+v", c)
	}
}
