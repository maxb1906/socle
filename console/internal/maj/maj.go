// Package maj applique hors ligne un nouveau bundle de suite (archive de
// release ou dossier décompressé) : vérification complète (SHA256SUMS,
// outils/manifest.json, empreintes, contrat, architecture, suite, version,
// chemins sûrs), puis bascule avec sauvegarde dans <console>-data/maj/ et
// retour arrière. Aucun accès réseau ; <console>-data n'est jamais modifié
// (hors sauvegardes).
package maj

import (
	"archive/zip"
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/suite"
)

// MaxTotal borne la taille décompressée d'un bundle (2 Gio).
const MaxTotal = 2 << 30

// Keep est le nombre de sauvegardes conservées.
const Keep = 3

// Source est un bundle ouvert (zip ou dossier).
type Source struct {
	Path   string
	FS     fs.FS  // racine du bundle (dossier qui contient outils/manifest.json)
	Prefix string // préfixe de la racine dans l'archive (zip : dossier de tête)
	closer io.Closer
	Files  []string // fichiers du bundle, relatifs à la racine, « / »
}

// Close ferme l'archive.
func (s *Source) Close() error {
	if s.closer != nil {
		return s.closer.Close()
	}
	return nil
}

// Open ouvre un bundle : archive .zip ou dossier. Les noms dangereux d'une
// archive (absolus, « .. », liens) sont refusés.
func Open(p string) (*Source, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	s := &Source{Path: p}
	var root fs.FS
	if fi.IsDir() {
		root = os.DirFS(p)
	} else {
		zr, err := zip.OpenReader(p)
		if err != nil {
			return nil, fmt.Errorf("archive illisible : %w", err)
		}
		s.closer = zr
		var total uint64
		for _, f := range zr.File {
			if !safeName(f.Name) {
				_ = zr.Close()
				return nil, fmt.Errorf("chemin dangereux dans l'archive : %q", f.Name)
			}
			if f.Mode()&fs.ModeSymlink != 0 {
				_ = zr.Close()
				return nil, fmt.Errorf("lien symbolique refusé : %q", f.Name)
			}
			total += f.UncompressedSize64
		}
		if total > MaxTotal {
			_ = zr.Close()
			return nil, fmt.Errorf("archive trop grande (%d octets)", total)
		}
		root = zr
	}
	// Racine : « . » ou l'unique dossier de tête qui contient outils/manifest.json.
	prefix := ""
	if _, err := fs.Stat(root, "outils/"+catalog.ManifestFile); err != nil {
		ents, _ := fs.ReadDir(root, ".")
		for _, e := range ents {
			if e.IsDir() {
				if _, err := fs.Stat(root, e.Name()+"/outils/"+catalog.ManifestFile); err == nil {
					if prefix != "" {
						_ = s.Close()
						return nil, errors.New("plusieurs bundles dans la source")
					}
					prefix = e.Name()
				}
			}
		}
		if prefix == "" {
			_ = s.Close()
			return nil, errors.New("outils/manifest.json introuvable : ce n'est pas un bundle de suite")
		}
		sub, err := fs.Sub(root, prefix)
		if err != nil {
			_ = s.Close()
			return nil, err
		}
		root = sub
	}
	s.FS, s.Prefix = root, prefix
	err = fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("lien symbolique refusé : %q", p)
		}
		if !d.IsDir() {
			s.Files = append(s.Files, p)
		}
		return nil
	})
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	sort.Strings(s.Files)
	return s, nil
}

func safeName(n string) bool {
	if n == "" || strings.HasPrefix(n, "/") || strings.HasPrefix(n, "\\") || strings.Contains(n, "\\") || strings.Contains(n, ":") {
		return false
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// Check est une vérification du plan.
type Check struct {
	Key    string `json:"key"` // clé de traduction maj.check.*
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Change est la mise à jour d'un exe d'outil.
type Change struct {
	Tool string `json:"tool"`
	Arch string `json:"arch"`
	From string `json:"from,omitempty"` // vide : nouvel outil
	To   string `json:"to,omitempty"`   // vide : outil retiré
}

// Plan est le résultat de la vérification.
type Plan struct {
	Source    string   `json:"source"`
	From      string   `json:"from"` // version de bundle installée
	To        string   `json:"to"`   // version du nouveau bundle
	Consoles  []string `json:"consoles"`
	Changes   []Change `json:"changes"`
	Checks    []Check  `json:"checks"`
	Downgrade bool     `json:"downgrade"`
	OK        bool     `json:"ok"`
	manifest  *catalog.Manifest
	src       *Source
}

// Options règle la vérification.
type Options struct {
	SHA256  string // empreinte attendue de l'archive (page de release)
	Console string // nom de l'exe de la console en cours (casse.exe…)
	Force   bool   // accepter une version plus ancienne
	Accept  func(contract string) bool
}

// Verify vérifie le bundle src par rapport à l'installation current (manifeste
// actuel, nil si absent).
func Verify(src *Source, current *catalog.Manifest, o Options) *Plan {
	pl := &Plan{Source: src.Path, src: src}
	add := func(key string, ok bool, detail string) {
		pl.Checks = append(pl.Checks, Check{Key: key, OK: ok, Detail: detail})
	}
	if o.Accept == nil {
		o.Accept = suite.ContractAccepted
	}
	// Empreinte de l'archive : donnée par le technicien, ou SHA256SUMS voisin.
	if fi, err := os.Stat(src.Path); err == nil && !fi.IsDir() {
		sum, _, err := suite.FileSHA256(src.Path)
		switch want, from := expectedSum(src.Path, o.SHA256); {
		case err != nil:
			add("archive_sum", false, err.Error())
		case want == "":
			add("archive_sum", true, "non vérifiable (ni --sha256 ni SHA256SUMS) : "+sum)
		case strings.EqualFold(want, sum):
			add("archive_sum", true, from)
		default:
			add("archive_sum", false, sum+" ≠ "+want+" ("+from+")")
		}
	}
	b, err := fs.ReadFile(src.FS, "outils/"+catalog.ManifestFile)
	var m catalog.Manifest
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil {
		add("manifest", false, err.Error())
		return pl
	}
	add("manifest", true, fmt.Sprintf("%d", len(m.Tools)))
	pl.manifest, pl.To = &m, m.Suite
	if current != nil {
		pl.From = current.Suite
	}
	// Exe des outils : chemins sûrs, présence, taille, empreinte, contrat, architecture.
	bad := 0
	for i := range m.Tools {
		e := &m.Tools[i]
		detail := ""
		switch {
		case !suite.SafeRelPath(e.File) || len(e.SHA256) != 64:
			detail = "entrée invalide"
		case !validArch(e.Arch):
			detail = "architecture " + e.Arch
		case !o.Accept(e.Contract):
			detail = "contrat " + e.Contract
		default:
			if sum, size, err := fsSum(src.FS, "outils/"+e.File); err != nil {
				detail = err.Error()
			} else if !strings.EqualFold(sum, e.SHA256) || (e.Size > 0 && size != e.Size) {
				detail = "SHA-256 " + sum + " ≠ " + e.SHA256
			}
		}
		if detail != "" {
			bad++
			add("tool", false, e.Tool+"/"+e.Arch+" : "+detail)
		}
	}
	if bad == 0 {
		add("tools", true, fmt.Sprintf("%d", len(m.Tools)))
	}
	// Consoles présentes ; la console en cours doit en faire partie.
	for _, f := range src.Files {
		if !strings.Contains(f, "/") && strings.HasSuffix(strings.ToLower(f), ".exe") {
			pl.Consoles = append(pl.Consoles, f)
		}
	}
	if o.Console != "" {
		found := false
		for _, c := range pl.Consoles {
			found = found || strings.EqualFold(c, o.Console)
		}
		add("suite", found, strings.Join(pl.Consoles, ", "))
	}
	// Version : pas de retour en arrière sans --forcer.
	if c := compareVersions(pl.To, pl.From); pl.From != "" && c < 0 {
		pl.Downgrade = true
		add("version", o.Force, pl.From+" → "+pl.To)
	} else {
		add("version", true, orDash(pl.From)+" → "+orDash(pl.To))
	}
	pl.Changes = changes(current, &m)
	pl.OK = true
	for _, c := range pl.Checks {
		pl.OK = pl.OK && c.OK
	}
	return pl
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func validArch(a string) bool {
	for _, x := range catalog.Arches {
		if x == a {
			return true
		}
	}
	return false
}

func fsSum(fsys fs.FS, name string) (string, int64, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// expectedSum : empreinte donnée, sinon celle du SHA256SUMS voisin de l'archive.
func expectedSum(archive, given string) (sum, from string) {
	if given != "" {
		return strings.TrimSpace(given), "--sha256"
	}
	f, err := os.Open(filepath.Join(filepath.Dir(archive), "SHA256SUMS")) //nolint:gosec // G304 : fichier voisin de l'archive choisie
	if err != nil {
		return "", ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == filepath.Base(archive) {
			return fields[0], "SHA256SUMS"
		}
	}
	return "", ""
}

func changes(cur, next *catalog.Manifest) []Change {
	type k struct{ tool, arch string }
	old := map[k]string{}
	if cur != nil {
		for _, e := range cur.Tools {
			old[k{e.Tool, e.Arch}] = e.Version
		}
	}
	var out []Change
	seen := map[k]bool{}
	for _, e := range next.Tools {
		key := k{e.Tool, e.Arch}
		seen[key] = true
		if old[key] != e.Version {
			out = append(out, Change{Tool: e.Tool, Arch: e.Arch, From: old[key], To: e.Version})
		}
	}
	for key, v := range old {
		if !seen[key] {
			out = append(out, Change{Tool: key.tool, Arch: key.arch, From: v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tool+out[i].Arch < out[j].Tool+out[j].Arch })
	return out
}

// compareVersions compare deux versions « 2.1.0 » (préfixe v et suffixe
// -rc… ignorés) ; 0 si l'une n'est pas numérique.
func compareVersions(a, b string) int {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	if !oka || !okb {
		return 0
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s, _, _ = strings.Cut(s, "-")
	parts := strings.Split(s, ".")
	if s == "" || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
