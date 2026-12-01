// Package buildinfo expose la version, le commit et la date de construction
// injectés à l'édition de liens (-ldflags -X), ainsi que l'empreinte SHA-256
// de l'exécutable courant (affichée dans « À propos » pour l'autorisation par
// hachage AppLocker/WDAC).
package buildinfo

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"runtime"
	"sync"
)

// Valeurs injectées par le Makefile :
//
//	-X github.com/maxb1906/socle/v2/buildinfo.Version=1.0.0
//	-X github.com/maxb1906/socle/v2/buildinfo.Commit=abcdef0
//	-X github.com/maxb1906/socle/v2/buildinfo.Date=2026-12-01T00:00:00Z
var (
	Version = "0.0.0-dev"
	Commit  = "inconnu"
	Date    = "inconnue"
)

// Info décrit le binaire en cours d'exécution.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
	GoVer   string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	SHA256  string `json:"sha256,omitempty"`
}

var (
	selfOnce sync.Once
	selfHash string
)

// Get renvoie les informations de construction, empreinte comprise.
func Get() Info {
	selfOnce.Do(func() {
		if exe, err := os.Executable(); err == nil {
			selfHash, _ = FileSHA256(exe)
		}
	})
	return Info{
		Version: Version, Commit: Commit, Date: Date,
		GoVer: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		SHA256: selfHash,
	}
}

// FileSHA256 calcule l'empreinte SHA-256 hexadécimale d'un fichier.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
