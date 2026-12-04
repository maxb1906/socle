//go:build !windows

package secret

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "s.dat"), EnvPrefix: "TEST_PSA"}
	if err := s.Set("glpi", "user_token", "x"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("hors Windows : %v", err)
	}
	t.Setenv("TEST_PSA_GLPI_COMMUNE_USER_TOKEN", "abc")
	if v, err := s.Get("glpi-commune", "user_token"); err != nil || v != "abc" {
		t.Fatalf("variable d'environnement : %q %v", v, err)
	}
	// Faux chiffrement réversible : aller-retour du fichier.
	protect = func(b []byte) ([]byte, error) { return append([]byte("X"), b...), nil }
	unprotect = func(b []byte) ([]byte, error) { return b[1:], nil }
	if err := s.Set("zammad", "token", "t1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Get("zammad", "token"); v != "t1" {
		t.Fatalf("aller-retour : %q", v)
	}
}
