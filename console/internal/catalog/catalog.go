// Package catalog découvre les outils de la suite dans outils/, vérifie leur
// intégrité (outils/manifest.json : version, architecture, SHA-256, version
// du contrat) et leur conformité au contrat suite (« suite info --json »).
// Un outil absent, modifié, hors plage de contrat ou non conforme est grisé
// avec la raison ; un exe modifié n'est jamais exécuté ni poussé.
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/procutil"
)

// ManifestFile est le manifeste d'intégrité des outils.
const ManifestFile = "manifest.json"

// Arches sont les architectures Windows de la suite.
var Arches = []string{"amd64", "arm64"}

// Info décrit un outil connu des suites (registre de socle/console/edition).
type Info = edition.Tool

// Known renvoie les outils connus dans l'ordre de l'édition courante : ses
// outils d'abord, puis ceux des autres suites (acceptés s'ils sont présents
// dans outils/).
func Known() []Info { return edition.Current().Ordered() }

// Own indique si l'outil appartient à la suite de l'édition courante.
func Own(id string) bool { return edition.Current().Own(id) }

// Lookup renvoie l'outil id (nil s'il est inconnu).
func Lookup(id string) *Info { return edition.Lookup(id) }

// ExeName renvoie le nom de fichier de l'outil pour un système.
func ExeName(id, goos string) string {
	base := id
	if in := Lookup(id); in != nil {
		base = in.Base
	}
	if goos == "windows" {
		return base + ".exe"
	}
	return base
}

// Manifest est outils/manifest.json.
type Manifest struct {
	Suite     string    `json:"suite"` // version du bundle de la suite
	Generated time.Time `json:"generated"`
	Tools     []Entry   `json:"tools"`
}

// Entry est un exe épinglé.
type Entry struct {
	Tool     string `json:"tool"`
	Version  string `json:"version"`
	Arch     string `json:"arch"`
	OS       string `json:"os"`
	File     string `json:"file"` // relatif à outils/, séparateur « / »
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Contract string `json:"contract"`
	Source   string `json:"source,omitempty"` // dépôt et révision d'origine
}

// State est l'état d'un outil dans le catalogue.
type State string

const (
	StateOK            State = "ok"
	StateMissing       State = "missing"       // listé mais absent
	StateUnlisted      State = "unlisted"      // présent mais pas dans le manifeste
	StateModified      State = "modified"      // empreinte différente du manifeste
	StateIncompatible  State = "incompatible"  // version de contrat hors plage
	StateNonConformant State = "nonconformant" // « suite info » absent ou invalide
	StateUnchecked     State = "unchecked"     // intègre, non exécutable ici (autre architecture)
)

// Usable indique un état qui permet d'utiliser l'outil.
func (s State) Usable() bool { return s == StateOK || s == StateUnchecked }

// Status est l'état d'un exe (un outil, une architecture).
type Status struct {
	Tool     string          `json:"tool"`
	Arch     string          `json:"arch"`
	Path     string          `json:"path"`
	Entry    *Entry          `json:"entry,omitempty"`
	Manifest *suite.Manifest `json:"manifest,omitempty"`
	State    State           `json:"state"`
	// Reason est une clé de traduction (catalog.reason.*) et Detail un complément brut.
	Reason string `json:"reason,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Catalog est l'ensemble des outils trouvés.
type Catalog struct {
	Dir      string    `json:"dir"`
	Manifest *Manifest `json:"manifest,omitempty"`
	Status   []*Status `json:"status"`
	// ManifestErr est l'erreur de lecture du manifeste (absent ou invalide).
	ManifestErr string `json:"manifest_error,omitempty"`
	GOOS        string `json:"goos"`
}

// Load lit le manifeste de dir et vérifie les empreintes (sans exécuter).
func Load(dir string) *Catalog {
	c := &Catalog{Dir: dir, GOOS: "windows"}
	m, err := ReadManifest(filepath.Join(dir, ManifestFile))
	if err != nil {
		c.ManifestErr = err.Error()
	} else {
		c.Manifest = m
		if len(m.Tools) > 0 && m.Tools[0].OS != "" {
			c.GOOS = m.Tools[0].OS
		}
	}
	listed := map[string]bool{}
	if m != nil {
		for i := range m.Tools {
			e := &m.Tools[i]
			p := filepath.Join(dir, filepath.FromSlash(e.File))
			listed[filepath.Clean(p)] = true
			st := &Status{Tool: e.Tool, Arch: e.Arch, Path: p, Entry: e, State: StateUnchecked}
			if err := VerifyFile(p, e); err != nil {
				st.State, st.Detail = StateModified, err.Error()
				st.Reason = "catalog.reason.modified"
				if errors.Is(err, fs.ErrNotExist) {
					st.State, st.Reason = StateMissing, "catalog.reason.missing"
				}
			}
			c.Status = append(c.Status, st)
		}
	}
	// Exe présents mais non listés : jamais exécutés (intégrité inconnue).
	for _, arch := range Arches {
		for _, k := range Known() {
			for _, goos := range []string{"windows", runtime.GOOS} {
				p := filepath.Clean(filepath.Join(dir, arch, ExeName(k.ID, goos)))
				if listed[p] {
					continue
				}
				if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
					listed[p] = true
					c.Status = append(c.Status, &Status{Tool: k.ID, Arch: arch, Path: p, State: StateUnlisted, Reason: "catalog.reason.unlisted"})
				}
			}
		}
	}
	c.sort()
	return c
}

func (c *Catalog) sort() {
	order := map[string]int{}
	for i, k := range Known() {
		order[k.ID] = i
	}
	sort.SliceStable(c.Status, func(i, j int) bool {
		a, b := c.Status[i], c.Status[j]
		if order[a.Tool] != order[b.Tool] {
			return order[a.Tool] < order[b.Tool]
		}
		return a.Arch < b.Arch
	})
}

// ReadManifest lit un manifeste d'outils.
func ReadManifest(path string) (*Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	for _, e := range m.Tools {
		if e.Tool == "" || e.File == "" || len(e.SHA256) != 64 || !suite.SafeRelPath(e.File) {
			return nil, fmt.Errorf("%s: invalid entry %+v", filepath.Base(path), e)
		}
	}
	return &m, nil
}

// WriteManifest écrit un manifeste d'outils.
func WriteManifest(path string, m *Manifest) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// VerifyFile vérifie qu'un exe correspond à son entrée de manifeste.
func VerifyFile(path string, e *Entry) error {
	sum, size, err := suite.FileSHA256(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(sum, e.SHA256) || (e.Size > 0 && size != e.Size) {
		return fmt.Errorf("SHA-256 %s ≠ %s", sum, e.SHA256)
	}
	return nil
}

// Runnable indique si un exe de cette architecture peut être lancé ici.
func (c *Catalog) Runnable(st *Status) bool {
	if c.GOOS != runtime.GOOS {
		return false
	}
	if st.Arch == runtime.GOARCH {
		return true
	}
	// Windows arm64 exécute aussi les exe amd64 (émulation).
	return runtime.GOOS == "windows" && runtime.GOARCH == "arm64" && st.Arch == "amd64"
}

// Probe exécute « suite info --json » sur chaque exe intègre exécutable ici
// et vérifie le manifeste ; accept dit si une version de contrat est acceptée.
// Le manifeste obtenu est repris pour les autres architectures du même outil
// et de la même version.
func (c *Catalog) Probe(ctx context.Context, accept func(string) bool) {
	var wg sync.WaitGroup
	for _, st := range c.Status {
		if st.State != StateUnchecked || !c.Runnable(st) {
			continue
		}
		wg.Add(1)
		go func(st *Status) {
			defer wg.Done()
			probe(ctx, st, accept)
		}(st)
	}
	wg.Wait()
	for _, st := range c.Status {
		if st.State != StateUnchecked || st.Manifest != nil {
			continue
		}
		for _, o := range c.Status {
			if o.Tool == st.Tool && o.Manifest != nil && o.Entry != nil && st.Entry != nil && o.Entry.Version == st.Entry.Version {
				m := *o.Manifest
				m.Arch = st.Arch
				st.Manifest = &m
				if o.State != StateOK {
					st.State, st.Reason, st.Detail = o.State, o.Reason, o.Detail
				}
				break
			}
		}
		if st.Manifest == nil && st.Entry != nil && !accept(st.Entry.Contract) {
			st.State, st.Reason, st.Detail = StateIncompatible, "catalog.reason.contract", st.Entry.Contract
		}
	}
}

func probe(ctx context.Context, st *Status, accept func(string) bool) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, st.Path, "suite", "info", "--json")
	cmd.Stdout, cmd.Stderr = &out, &errb
	cmd.Dir = filepath.Dir(st.Path)
	procutil.Hide(cmd)
	if err := cmd.Run(); err != nil {
		st.State, st.Reason, st.Detail = StateNonConformant, "catalog.reason.no_suite", strings.TrimSpace(err.Error()+" "+firstLine(errb.String()))
		return
	}
	var m suite.Manifest
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		st.State, st.Reason, st.Detail = StateNonConformant, "catalog.reason.bad_manifest", err.Error()
		return
	}
	if err := suite.ValidateManifest(&m); err != nil {
		st.State, st.Reason, st.Detail = StateNonConformant, "catalog.reason.bad_manifest", err.Error()
		return
	}
	st.Manifest = &m
	switch {
	case m.Tool != st.Tool:
		st.State, st.Reason, st.Detail = StateNonConformant, "catalog.reason.wrong_tool", m.Tool
	case !accept(m.Contract):
		st.State, st.Reason, st.Detail = StateIncompatible, "catalog.reason.contract", m.Contract
	case st.Entry != nil && st.Entry.Version != "" && m.Version != st.Entry.Version:
		st.State, st.Reason, st.Detail = StateNonConformant, "catalog.reason.version", m.Version+" ≠ "+st.Entry.Version
	default:
		st.State = StateOK
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// Get renvoie l'état de l'outil tool pour l'architecture arch (nil si absent).
func (c *Catalog) Get(tool, arch string) *Status {
	for _, st := range c.Status {
		if st.Tool == tool && st.Arch == arch {
			return st
		}
	}
	return nil
}

// ToolManifest renvoie le manifeste « suite info » connu de l'outil (toutes
// architectures confondues), nil s'il n'a pas pu être lu.
func (c *Catalog) ToolManifest(tool string) *suite.Manifest {
	for _, st := range c.Status {
		if st.Tool == tool && st.Manifest != nil && st.State.Usable() {
			return st.Manifest
		}
	}
	return nil
}

// LocalArch est l'architecture des outils exécutés sur la machine de la console.
func LocalArch() string {
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "amd64"
}

// ErrUnavailable : outil absent ou inutilisable pour cette architecture.
var ErrUnavailable = errors.New("tool unavailable")

// Usable renvoie l'exe utilisable de tool pour arch, ou une erreur avec la raison.
// Sous Windows arm64, l'exe amd64 sert de repli.
func (c *Catalog) Usable(tool, arch string) (*Status, error) {
	st := c.Get(tool, arch)
	if (st == nil || !st.State.Usable()) && arch == "arm64" {
		if alt := c.Get(tool, "amd64"); alt != nil && alt.State.Usable() {
			return alt, nil
		}
	}
	if st == nil {
		return nil, fmt.Errorf("%w: %s (%s)", ErrUnavailable, tool, arch)
	}
	if !st.State.Usable() {
		return st, fmt.Errorf("%w: %s (%s): %s %s", ErrUnavailable, tool, arch, st.State, st.Detail)
	}
	return st, nil
}
