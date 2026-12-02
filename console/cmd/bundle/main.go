// Commande bundle : construit le bundle portable d'une suite (console(s) +
// outils + outils/manifest.json) à partir d'un fichier de description :
//
//	<Stage>/
//	  geometre.exe | casse.exe | etabli.exe   (une ou plusieurs consoles)
//	  outils/manifest.json
//	  outils/amd64/*.exe   outils/arm64/*.exe
//	  LICENSE  README.md …
//
// Chaque outil est construit par sa propre commande (convention commune),
// soit dans un dossier local (« dir », relatif au fichier de description :
// dépôts voisins de l'espace de travail), soit dans un clone à la révision
// épinglée (« repo » + « ref »). Une archive par architecture :
// <suite>_<version>_windows_<arch>.zip (les outils des deux architectures y
// sont, pour les cibles distantes), plus SHA256SUMS.
//
//	go run github.com/maxb1906/socle/v2/console/cmd/bundle -lock bundles/casse.json -version 2.0.0 -out bundle
//
// Ancienne forme (Géomètre, épinglage outils.lock.json) : -console <dist>
// fournit geometre-windows-<arch>.exe.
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

// built est un élément construit (outil ou console).
type built struct {
	Dir   string                       `json:"dir,omitempty"` // dossier local (relatif au fichier de description)
	Repo  string                       `json:"repo,omitempty"`
	Ref   string                       `json:"ref,omitempty"`
	Build string                       `json:"build"`
	Files map[string]map[string]string `json:"files"` // arch → source (relative au dossier) → destination
}

type lockEntry struct {
	built
	Tool     string `json:"tool"`
	Version  string `json:"version"`
	Contract string `json:"contract"`
	Source   string `json:"source,omitempty"`
}

type consoleEntry struct {
	built
	Name string `json:"name"` // geometre, casse, etabli
}

// Lock est le fichier de description d'un bundle.
type Lock struct {
	Suite    string            `json:"suite"` // préfixe des archives (geometre-suite, casse-suite…)
	Stage    string            `json:"stage"` // dossier racine dans l'archive (Geometre, Casse…)
	Consoles []consoleEntry    `json:"consoles"`
	Docs     map[string]string `json:"docs"` // destination → source (relative au fichier)
	Tools    []lockEntry       `json:"tools"`
}

func main() {
	ver := flag.String("version", "dev", "version de la suite")
	lockPath := flag.String("lock", "outils.lock.json", "description du bundle")
	console := flag.String("console", "", "ancienne forme : dossier des exe geometre-windows-<arch>.exe")
	out := flag.String("out", "bundle", "dossier de sortie")
	work := flag.String("work", "", "dossier de travail des clones (défaut : out/src)")
	only := flag.String("only", "", "outils à construire (liste ; défaut : tous)")
	skip := flag.Bool("skip-build", false, "ne pas reconstruire (fichiers déjà produits)")
	flag.Parse()
	if err := run(*ver, *lockPath, *console, *out, *work, *only, *skip); err != nil {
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

// prepare construit un élément et renvoie son dossier.
func prepare(b built, name, version, base, work string, skip bool) (string, error) {
	var dir string
	if b.Dir != "" {
		dir = b.Dir
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(base, dir)
		}
	} else {
		d, err := filepath.Abs(filepath.Join(work, name))
		if err != nil {
			return "", err
		}
		dir = d
		if !skip {
			if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
				if err := sh(".", fmt.Sprintf("git clone --quiet %s %s", b.Repo, dir)); err != nil {
					return "", err
				}
			}
			if err := sh(dir, "git fetch --quiet origin && git checkout --quiet --force "+b.Ref); err != nil {
				return "", err
			}
		}
	}
	if !skip && b.Build != "" {
		if err := sh(dir, strings.ReplaceAll(b.Build, "{version}", version)); err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
	}
	return dir, nil
}

func run(ver, lockPath, console, out, work string, only string, skip bool) error {
	b, err := os.ReadFile(lockPath)
	if err != nil {
		return err
	}
	var lock Lock
	if err := json.Unmarshal(b, &lock); err != nil {
		return err
	}
	base, err := filepath.Abs(filepath.Dir(lockPath))
	if err != nil {
		return err
	}
	if lock.Suite == "" {
		lock.Suite = "geometre-suite"
	}
	if lock.Stage == "" {
		lock.Stage = "Geometre"
	}
	if len(lock.Docs) == 0 {
		lock.Docs = map[string]string{"LICENSE": "LICENSE", "README.md": "README.md", "README.en.md": "README.en.md"}
	}
	if work == "" {
		work = filepath.Join(out, "src")
	}
	stage := filepath.Join(out, lock.Stage)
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
		v := t.Version
		if v == "" {
			v = ver
		}
		dir, err := prepare(t.built, t.Tool, v, base, work, skip)
		if err != nil {
			return err
		}
		for arch, files := range t.Files {
			for src, dst := range files {
				if err := copyFile(filepath.Join(dir, src), filepath.Join(tools, arch, dst)); err != nil {
					return fmt.Errorf("%s: %w", t.Tool, err)
				}
			}
		}
		src := t.Source
		if src == "" && t.Repo != "" {
			src = t.Repo + "@" + t.Ref
		}
		meta[t.Tool] = catalog.Meta{Version: v, Contract: t.Contract, Source: src}
	}
	m, err := catalog.Generate(tools, ver, "windows", meta)
	if err != nil {
		return err
	}
	if err := catalog.WriteManifest(filepath.Join(tools, catalog.ManifestFile), m); err != nil {
		return err
	}
	for dst, src := range lock.Docs {
		if !filepath.IsAbs(src) {
			src = filepath.Join(base, src)
		}
		if err := copyFile(src, filepath.Join(stage, dst)); err != nil {
			return err
		}
	}
	// Consoles : par architecture, l'exe de la console de cette architecture.
	consoles := map[string]map[string]string{} // arch → chemin source → nom
	if len(lock.Consoles) == 0 && console != "" {
		for _, arch := range catalog.Arches {
			consoles[arch] = map[string]string{filepath.Join(console, "geometre-windows-"+arch+".exe"): "geometre.exe"}
		}
	}
	for _, c := range lock.Consoles {
		dir, err := prepare(c.built, c.Name, ver, base, work, skip)
		if err != nil {
			return err
		}
		for arch, files := range c.Files {
			if consoles[arch] == nil {
				consoles[arch] = map[string]string{}
			}
			for src, dst := range files {
				consoles[arch][filepath.Join(dir, src)] = dst
			}
		}
	}
	var sums []string
	for _, arch := range catalog.Arches {
		if len(consoles[arch]) == 0 {
			return fmt.Errorf("aucune console pour %s", arch)
		}
		for src, dst := range consoles[arch] {
			if err := copyFile(src, filepath.Join(stage, dst)); err != nil {
				return fmt.Errorf("console %s : %w", arch, err)
			}
		}
		name := fmt.Sprintf("%s_%s_windows_%s.zip", lock.Suite, ver, arch)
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
	fmt.Fprintf(os.Stderr, "bundle %s : %d exécutables d'outils, archives dans %s (%s)\n", lock.Suite, len(m.Tools), out, runtime.GOOS)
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
