// Commande bundle : construit le bundle portable de la suite (§ 8.1) à partir
// de outils.lock.json :
//
//	Geometre/
//	  geometre.exe
//	  outils/manifest.json
//	  outils/amd64/*.exe   outils/arm64/*.exe
//	  LICENSE  README.md  README.en.md
//
// Chaque outil est cloné à la révision épinglée et construit par sa propre
// commande (convention commune : make build-all). Une archive par
// architecture de la console : geometre-suite_<version>_windows_<arch>.zip
// (les outils des deux architectures y sont, pour les cibles distantes),
// plus SHA256SUMS.
//
//	go run ./tools/bundle -version 1.0.0 -lock outils.lock.json -console dist -out bundle
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
)

type lockEntry struct {
	Tool     string                       `json:"tool"`
	Repo     string                       `json:"repo"`
	Ref      string                       `json:"ref"`
	Version  string                       `json:"version"`
	Contract string                       `json:"contract"`
	Build    string                       `json:"build"`
	Files    map[string]map[string]string `json:"files"`
}

func main() {
	ver := flag.String("version", "dev", "version de la suite")
	lockPath := flag.String("lock", "outils.lock.json", "épinglage des outils")
	console := flag.String("console", "dist", "dossier des exe de la console (geometre-windows-<arch>.exe)")
	out := flag.String("out", "bundle", "dossier de sortie")
	work := flag.String("work", "", "dossier de travail (clones ; défaut : out/src)")
	only := flag.String("only", "", "outils à construire (liste ; défaut : tous)")
	flag.Parse()
	if err := run(*ver, *lockPath, *console, *out, *work, *only); err != nil {
		fmt.Fprintln(os.Stderr, "bundle :", err)
		os.Exit(1)
	}
}

func sh(dir, cmd string) error {
	fmt.Fprintf(os.Stderr, "→ (%s) %s\n", filepath.Base(dir), cmd)
	c := exec.Command("bash", "-c", cmd)
	c.Dir = dir
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	c.Env = append(os.Environ(), "CGO_ENABLED=0")
	return c.Run()
}

func run(ver, lockPath, console, out, work, only string) error {
	b, err := os.ReadFile(lockPath)
	if err != nil {
		return err
	}
	var lock struct {
		Tools []lockEntry `json:"tools"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return err
	}
	if work == "" {
		work = filepath.Join(out, "src")
	}
	stage := filepath.Join(out, "Geometre")
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	tools := filepath.Join(stage, "outils")
	keep := map[string]bool{}
	for _, t := range strings.Split(only, ",") {
		if t = strings.TrimSpace(t); t != "" {
			keep[t] = true
		}
	}
	meta := map[string]catalog.Meta{}
	for _, t := range lock.Tools {
		if len(keep) > 0 && !keep[t.Tool] {
			continue
		}
		dir, err := filepath.Abs(filepath.Join(work, t.Tool))
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			if err := sh(".", fmt.Sprintf("git clone --quiet %s %s", t.Repo, dir)); err != nil {
				return err
			}
		}
		if err := sh(dir, "git fetch --quiet origin && git checkout --quiet --force "+t.Ref); err != nil {
			return err
		}
		if err := sh(dir, strings.ReplaceAll(t.Build, "{version}", t.Version)); err != nil {
			return fmt.Errorf("%s: %w", t.Tool, err)
		}
		for arch, files := range t.Files {
			for src, dst := range files {
				if err := copyFile(filepath.Join(dir, src), filepath.Join(tools, arch, dst)); err != nil {
					return fmt.Errorf("%s: %w", t.Tool, err)
				}
			}
		}
		meta[t.Tool] = catalog.Meta{Version: t.Version, Contract: t.Contract, Source: t.Repo + "@" + t.Ref}
	}
	m, err := catalog.Generate(tools, ver, "windows", meta)
	if err != nil {
		return err
	}
	if err := catalog.WriteManifest(filepath.Join(tools, catalog.ManifestFile), m); err != nil {
		return err
	}
	for _, f := range []string{"LICENSE", "README.md", "README.en.md"} {
		if err := copyFile(f, filepath.Join(stage, f)); err != nil {
			return err
		}
	}
	var sums []string
	for _, arch := range catalog.Arches {
		exe := filepath.Join(console, "geometre-windows-"+arch+".exe")
		if _, err := os.Stat(exe); err != nil {
			return fmt.Errorf("console %s absente : %w", arch, err)
		}
		if err := copyFile(exe, filepath.Join(stage, "geometre.exe")); err != nil {
			return err
		}
		name := fmt.Sprintf("geometre-suite_%s_windows_%s.zip", ver, arch)
		zp := filepath.Join(out, name)
		if err := zipDir(stage, zp); err != nil {
			return err
		}
		sum, err := fileSum(zp)
		if err != nil {
			return err
		}
		sums = append(sums, sum+"  "+name)
	}
	sort.Strings(sums)
	if err := os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(strings.Join(sums, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "bundle : %d exécutables d'outils, archives dans %s (%s)\n", len(m.Tools), out, runtime.GOOS)
	return nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	o, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

func fileSum(p string) (string, error) {
	f, err := os.Open(p)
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

func zipDir(dir, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	base := filepath.Base(dir)
	err = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name, h.Method = base+"/"+filepath.ToSlash(rel), zip.Deflate
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		in, err := os.Open(p) //nolint:gosec // G122 : dossier de construction local
		if err != nil {
			return err
		}
		_, err = io.Copy(w, in)
		in.Close()
		return err
	})
	if err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
