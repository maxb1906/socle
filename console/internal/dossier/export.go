package dossier

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
)

// Export écrit le dossier dans une archive zip (dst), chiffrée avec age si
// des destinataires (age1…) ou une phrase de passe sont donnés (dst se
// termine alors par .zip.age). Brique reprise de Scellé.
func Export(dir, dst string, recipients []string, passphrase string) error {
	var rs []age.Recipient
	for _, r := range recipients {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		x, err := age.ParseX25519Recipient(r)
		if err != nil {
			return fmt.Errorf("%s: %w", r, err)
		}
		rs = append(rs, x)
	}
	if passphrase != "" {
		if len(passphrase) < 12 {
			return errors.New("passphrase: 12 characters at least")
		}
		x, err := age.NewScryptRecipient(passphrase)
		if err != nil {
			return err
		}
		rs = append(rs, x)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	var w io.WriteCloser = nopCloser{f}
	if len(rs) > 0 {
		if w, err = age.Encrypt(f, rs...); err != nil {
			f.Close()
			return err
		}
	}
	if err := zipDir(dir, w); err != nil {
		f.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := w.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func zipDir(dir string, w io.Writer) error {
	zw := zip.NewWriter(w)
	base := filepath.Base(dir)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		info, err := d.Info()
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name, h.Method = base+"/"+filepath.ToSlash(rel), zip.Deflate
		hw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		f, err := os.Open(p) //nolint:gosec // G122 : dossier d'intervention de la console, parcouru par elle seule
		if err != nil {
			return err
		}
		_, err = io.Copy(hw, f)
		f.Close()
		return err
	})
	if err != nil {
		return err
	}
	return zw.Close()
}
