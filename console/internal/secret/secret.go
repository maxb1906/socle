// Package secret garde les secrets de la console (jetons d'API des outils de
// ticketing) hors du config.yaml : fichier chiffré par DPAPI (portée de
// l'utilisateur Windows). Une variable d'environnement
// <PRÉFIXE>_<INSTANCE>_<CLÉ> prime sur le fichier (tests, automatisation).
package secret

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnavailable : chiffrement DPAPI indisponible (hors Windows).
var ErrUnavailable = errors.New("coffre de secrets indisponible hors Windows (utiliser les variables d'environnement)")

// Store est un fichier de secrets chiffré.
type Store struct {
	Path      string // <console>-data/psa-secrets.dat
	EnvPrefix string // CASSE_PSA…
}

func (s *Store) env(instance, key string) string {
	n := strings.ToUpper(s.EnvPrefix + "_" + instance + "_" + key)
	n = strings.NewReplacer("-", "_", ".", "_", " ", "_").Replace(n)
	return os.Getenv(n)
}

func (s *Store) load() (map[string]map[string]string, error) {
	m := map[string]map[string]string{}
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	plain, err := unprotect(b)
	if err != nil {
		return nil, err
	}
	return m, json.Unmarshal(plain, &m)
}

// Get renvoie le secret key de l'instance (variable d'environnement d'abord).
func (s *Store) Get(instance, key string) (string, error) {
	if v := s.env(instance, key); v != "" {
		return v, nil
	}
	m, err := s.load()
	if err != nil {
		return "", err
	}
	return m[instance][key], nil
}

// Set enregistre un secret (fichier rechiffré en entier).
func (s *Store) Set(instance, key, value string) error {
	m, err := s.load()
	if err != nil {
		return err
	}
	if m[instance] == nil {
		m[instance] = map[string]string{}
	}
	if value == "" {
		delete(m[instance], key)
	} else {
		m[instance][key] = value
	}
	plain, _ := json.Marshal(m)
	enc, err := protect(plain)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.Path, enc, 0o600)
}
