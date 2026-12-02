package dossier

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/console/internal/procutil"
)

// ErrNoBrowser : aucun navigateur Edge / Chrome / Chromium trouvé.
var ErrNoBrowser = errors.New("no Edge/Chrome/Chromium browser found")

// Browsers renvoie les navigateurs Chromium installés, par ordre de préférence.
func Browsers(forced string) []string {
	var cands []string
	if forced != "" {
		cands = append(cands, forced)
	}
	if p := os.Getenv("GEOMETRE_BROWSER"); p != "" {
		cands = append(cands, p)
	}
	switch runtime.GOOS {
	case "windows":
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			cands = append(cands,
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Chromium", "Application", "chrome.exe"))
		}
	default:
		for _, n := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "microsoft-edge"} {
			if p, err := exec.LookPath(n); err == nil {
				cands = append(cands, p)
			}
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && !seen[p] { //nolint:gosec // G703 : chemin choisi par le technicien ou dossier de test
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// PDF imprime synthese.html en synthese.pdf avec un navigateur sans fenêtre
// et un profil jetable créé dans work (rien n'est laissé chez l'utilisateur),
// comme Arpent. Les navigateurs trouvés sont essayés l'un après l'autre.
func PDF(ctx context.Context, dir, work, forced string) (string, error) {
	browsers := Browsers(forced)
	if len(browsers) == 0 {
		return "", ErrNoBrowser
	}
	src := filepath.Join(dir, FileHTML)
	dst := filepath.Join(dir, FilePDF)
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(src)}
	if runtime.GOOS == "windows" {
		u.Path = "/" + filepath.ToSlash(src)
	}
	var errs []error
	for _, b := range browsers {
		if err := printPDF(ctx, b, u.String(), dst, work); err == nil {
			return dst, nil
		} else {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(b), err))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return "", errors.Join(errs...)
}

func printPDF(ctx context.Context, browser, src, dst, work string) error {
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	profile, err := os.MkdirTemp(work, "pdf-profil-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(profile) }()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	_ = os.Remove(dst)
	cmd := exec.CommandContext(ctx, browser, "--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--disable-extensions", "--disable-sync", "--disable-background-networking", "--user-data-dir="+profile,
		"--no-pdf-header-footer", "--print-to-pdf="+dst, src)
	procutil.Hide(cmd)
	out, err := cmd.CombinedOutput()
	if fi, serr := os.Stat(dst); serr == nil && fi.Size() > 0 {
		return nil
	}
	if err == nil {
		err = errors.New("no PDF produced")
	}
	return fmt.Errorf("%w: %s", err, strings.TrimSpace(lastLine(string(out))))
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}
