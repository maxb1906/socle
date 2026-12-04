package maj

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// bundle écrit une suite (dossier) : console, README, outils et manifeste.
func bundle(t *testing.T, dir, version string, tamper bool) {
	t.Helper()
	exe := []byte("aplomb " + version)
	files := map[string][]byte{
		"casse.exe":               []byte("console " + version),
		"README.md":               []byte("lisez-moi " + version),
		"outils/amd64/aplomb.exe": exe,
	}
	m := catalog.Manifest{Suite: version, Tools: []catalog.Entry{{Tool: "aplomb", Version: version, Arch: "amd64", OS: "windows",
		File: "amd64/aplomb.exe", SHA256: sum(exe), Size: int64(len(exe)), Contract: "2"}}}
	if tamper {
		files["outils/amd64/aplomb.exe"] = []byte("modifié")
	}
	for n, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := catalog.WriteManifest(filepath.Join(dir, "outils", catalog.ManifestFile), &m); err != nil {
		t.Fatal(err)
	}
}

func zipDir(t *testing.T, dir, dst, top string, extra map[string]string) {
	t.Helper()
	f, _ := os.Create(dst)
	zw := zip.NewWriter(f)
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		w, _ := zw.Create(top + "/" + filepath.ToSlash(rel))
		b, _ := os.ReadFile(p)
		_, _ = w.Write(b)
		return nil
	})
	for n, c := range extra {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	_ = zw.Close()
	_ = f.Close()
}

func install(t *testing.T) (root, data string) {
	root, data = t.TempDir(), t.TempDir()
	bundle(t, root, "2.0.0", false)
	return root, data
}

func current(t *testing.T, root string) *catalog.Manifest {
	m, err := catalog.ReadManifest(filepath.Join(root, "outils", catalog.ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestVerifyApplyRollbackZip(t *testing.T) {
	root, data := install(t)
	stage, rel := t.TempDir(), t.TempDir()
	bundle(t, stage, "2.1.0", false)
	zp := filepath.Join(rel, "casse_2.1.0_windows_amd64.zip")
	zipDir(t, stage, zp, "casse", nil)
	zb, _ := os.ReadFile(zp)
	_ = os.WriteFile(filepath.Join(rel, "SHA256SUMS"), []byte(sum(zb)+"  casse_2.1.0_windows_amd64.zip\n"), 0o644)

	src, err := Open(zp)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	pl := Verify(src, current(t, root), Options{Console: "casse.exe"})
	if !pl.OK || pl.From != "2.0.0" || pl.To != "2.1.0" || len(pl.Changes) != 1 || pl.Changes[0].From != "2.0.0" {
		t.Fatalf("plan : %+v", pl)
	}
	if pl.Checks[0].Key != "archive_sum" || pl.Checks[0].Detail != "SHA256SUMS" {
		t.Errorf("empreinte de l'archive : %+v", pl.Checks[0])
	}
	_ = os.WriteFile(filepath.Join(data, "config.yaml"), []byte("x"), 0o644)
	backup, err := Apply(pl, root, data, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if m := current(t, root); m.Suite != "2.1.0" {
		t.Fatalf("après mise à jour : %s", m.Suite)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "casse.exe")); string(b) != "console 2.1.0" {
		t.Fatalf("console : %q", b)
	}
	if _, err := os.Stat(filepath.Join(root, "casse.exe.old")); err != nil {
		t.Error("ancienne console non écartée")
	}
	if _, err := os.Stat(filepath.Join(backup, "outils", catalog.ManifestFile)); err != nil {
		t.Error("sauvegarde de outils absente")
	}
	if b, _ := os.ReadFile(filepath.Join(data, "config.yaml")); string(b) != "x" {
		t.Error("données modifiées")
	}
	if l := Backups(data); len(l) != 1 || l[0].To != "2.1.0" {
		t.Fatalf("sauvegardes : %+v", l)
	}
	Cleanup(root)
	if _, err := os.Stat(filepath.Join(root, "casse.exe.old")); err == nil {
		t.Error(".old non nettoyé")
	}
	// Retour arrière.
	rec, err := Rollback(root, data)
	if err != nil || rec.From != "2.0.0" {
		t.Fatalf("rollback : %v %+v", err, rec)
	}
	if m := current(t, root); m.Suite != "2.0.0" {
		t.Fatalf("après retour arrière : %s", m.Suite)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "README.md")); string(b) != "lisez-moi 2.0.0" {
		t.Fatalf("README : %q", b)
	}
	if _, err := Rollback(root, data); err == nil {
		t.Error("second retour arrière sans sauvegarde accepté")
	}
}

func TestVerifyRejects(t *testing.T) {
	root, _ := install(t)
	// Empreinte d'outil fausse.
	bad := t.TempDir()
	bundle(t, bad, "2.1.0", true)
	src, _ := Open(bad)
	if pl := Verify(src, current(t, root), Options{Console: "casse.exe"}); pl.OK {
		t.Error("outil modifié accepté")
	}
	// Version plus ancienne : refusée sans --forcer.
	old := t.TempDir()
	bundle(t, old, "1.9.0", false)
	src, _ = Open(old)
	if pl := Verify(src, current(t, root), Options{Console: "casse.exe"}); pl.OK || !pl.Downgrade {
		t.Error("retour à une version plus ancienne accepté")
	}
	if pl := Verify(src, current(t, root), Options{Console: "casse.exe", Force: true}); !pl.OK {
		t.Error("--forcer ignoré")
	}
	// Autre suite.
	if pl := Verify(src, current(t, root), Options{Console: "geometre.exe", Force: true}); pl.OK {
		t.Error("bundle d'une autre suite accepté")
	}
	// Empreinte d'archive donnée et fausse.
	zp := filepath.Join(t.TempDir(), "b.zip")
	zipDir(t, old, zp, "casse", nil)
	src, _ = Open(zp)
	if pl := Verify(src, nil, Options{SHA256: strings.Repeat("0", 64)}); pl.OK {
		t.Error("empreinte d'archive fausse acceptée")
	}
	_ = src.Close()
	// Chemin malveillant.
	zp2 := filepath.Join(t.TempDir(), "evil.zip")
	zipDir(t, old, zp2, "casse", map[string]string{"../../evil.exe": "x"})
	if _, err := Open(zp2); err == nil {
		t.Error("archive avec « .. » acceptée")
	}
	// Pas un bundle.
	if _, err := Open(t.TempDir()); err == nil {
		t.Error("dossier vide accepté")
	}
}

func TestApplyFailureRestores(t *testing.T) {
	root, data := install(t)
	stage := t.TempDir()
	bundle(t, stage, "2.1.0", false)
	src, _ := Open(stage)
	pl := Verify(src, current(t, root), Options{Console: "casse.exe"})
	defer func() { rename = os.Rename }()
	rename = func(a, b string) error {
		if filepath.Base(a) == "README.md" && strings.Contains(a, ".maj-") {
			return errors.New("verrouillé par l'antivirus")
		}
		return os.Rename(a, b)
	}
	if _, err := Apply(pl, root, data, time.Now()); err == nil {
		t.Fatal("échec attendu")
	}
	rename = os.Rename
	if m := current(t, root); m.Suite != "2.0.0" {
		t.Fatalf("installation non restaurée : %s", m.Suite)
	}
	for n, want := range map[string]string{"casse.exe": "console 2.0.0", "README.md": "lisez-moi 2.0.0"} {
		if b, _ := os.ReadFile(filepath.Join(root, n)); string(b) != want {
			t.Errorf("%s : %q", n, b)
		}
	}
	if l := Backups(data); len(l) != 0 {
		t.Errorf("sauvegarde laissée : %+v", l)
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"2.1.0", "2.0.9", 1}, {"v2.0.0", "2.0.0", 0}, {"1.9", "2.0.0", -1}, {"dev", "2.0.0", 0}, {"2.0.0-rc1", "2.0.0", 0}} {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%s,%s) = %d", c.a, c.b, got)
		}
	}
}
