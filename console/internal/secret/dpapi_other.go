//go:build !windows

package secret

// protect est remplaçable par les tests (aucun chiffrement réel hors Windows).
var protect = func([]byte) ([]byte, error) { return nil, ErrUnavailable }

var unprotect = func([]byte) ([]byte, error) { return nil, ErrUnavailable }
