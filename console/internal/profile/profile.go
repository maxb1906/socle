// Package profile charge et valide les bilans « en un clic » (§ 4) :
// fichiers YAML de <édition>-data/profils/, modifiables et partageables,
// installés depuis les profils livrés au premier lancement.
package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/console/assets"
	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/suite"
	"gopkg.in/yaml.v3"
)

// Portées d'une étape.
const (
	ScopeMachine = "machine" // sur chaque machine ciblée
	ScopeConsole = "console" // une seule fois, depuis la console (outils de portée domaine)
)

// PostReleveDiff : différences entre les relevés des deux machines (Comparaison).
const PostReleveDiff = "releve-diff"

// Step est une étape d'un bilan.
type Step struct {
	Tool    string         `yaml:"tool" json:"tool"`
	Profile string         `yaml:"profile" json:"profile"`
	Params  map[string]any `yaml:"params,omitempty" json:"params,omitempty"`
	Scope   string         `yaml:"scope,omitempty" json:"scope,omitempty"`
}

// Key identifie l'étape dans un bilan (outil, ou outil-profil si l'outil revient).
func (s Step) Key(p *Profile) string {
	n := 0
	for _, o := range p.Steps {
		if o.Tool == s.Tool {
			n++
		}
	}
	if n > 1 {
		return s.Tool + "-" + s.Profile
	}
	return s.Tool
}

// Profile est un bilan.
type Profile struct {
	ID          string     `yaml:"id" json:"id"`
	Order       int        `yaml:"order" json:"order"`
	Label       suite.Text `yaml:"label" json:"label"`
	Description suite.Text `yaml:"description" json:"description"`
	Duration    struct {
		Min int `yaml:"min" json:"min"` // secondes par machine
		Max int `yaml:"max" json:"max"`
	} `yaml:"duration" json:"duration"`
	Targets struct {
		Exact int `yaml:"exact" json:"exact"` // nombre exact de cibles (Comparaison : 2)
		Max   int `yaml:"max" json:"max"`
	} `yaml:"targets" json:"targets"`
	LocalOnly bool `yaml:"local_only" json:"local_only"` // jamais à distance (stress)
	// Remote autorise les cibles distantes dans une édition où le distant est
	// désactivé par défaut (Casse, Établi).
	Remote   bool   `yaml:"remote" json:"remote"`
	Confirm  bool   `yaml:"confirm" json:"confirm"`   // confirmation explicite supplémentaire
	Forensic bool   `yaml:"forensic" json:"forensic"` // avertissement d'empreinte (Scellé)
	Post     string `yaml:"post,omitempty" json:"post,omitempty"`
	Steps    []Step `yaml:"steps" json:"steps"`
	// File est le fichier source ; Builtin indique un profil livré non modifié.
	File    string `yaml:"-" json:"file"`
	Builtin bool   `yaml:"-" json:"builtin"`
}

var reID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

// Parse lit un profil YAML et le valide (forme seulement).
func Parse(b []byte) (*Profile, error) {
	var p Profile
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	for i := range p.Steps {
		if p.Steps[i].Scope == "" {
			p.Steps[i].Scope = ScopeMachine
		}
	}
	return &p, p.check()
}

func (p *Profile) check() error {
	var errs []string
	if !reID.MatchString(p.ID) {
		errs = append(errs, fmt.Sprintf("id %q", p.ID))
	}
	if p.Label.FR == "" || p.Label.EN == "" {
		errs = append(errs, "label fr/en")
	}
	if len(p.Steps) == 0 {
		errs = append(errs, "steps")
	}
	for i, s := range p.Steps {
		if catalog.Lookup(s.Tool) == nil {
			errs = append(errs, fmt.Sprintf("steps[%d]: tool %q", i, s.Tool))
		}
		if s.Profile == "" {
			errs = append(errs, fmt.Sprintf("steps[%d]: profile", i))
		}
		if s.Scope != ScopeMachine && s.Scope != ScopeConsole {
			errs = append(errs, fmt.Sprintf("steps[%d]: scope %q", i, s.Scope))
		}
	}
	if p.Post != "" && p.Post != PostReleveDiff {
		errs = append(errs, fmt.Sprintf("post %q", p.Post))
	}
	if p.Post == PostReleveDiff && p.Targets.Exact != 2 {
		errs = append(errs, "post releve-diff needs targets.exact: 2")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, ", "))
	}
	return nil
}

// source renvoie les profils livrés : ceux de l'édition courante, sinon les
// profils de référence du moteur (assets/profils, tests).
func source() fs.FS {
	if p := edition.Current().Profiles; p != nil {
		return p
	}
	sub, _ := fs.Sub(assets.FS, "profils")
	return sub
}

// Builtin renvoie les profils livrés (embarqués).
func Builtin() ([]*Profile, error) {
	src := source()
	files, err := fs.Glob(src, "*.yaml")
	if err != nil {
		return nil, err
	}
	var out []*Profile
	for _, f := range files {
		b, err := fs.ReadFile(src, f)
		if err != nil {
			return nil, err
		}
		p, err := Parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path.Base(f), err)
		}
		p.File, p.Builtin = f, true
		out = append(out, p)
	}
	sortProfiles(out)
	return out, nil
}

// Install copie les profils livrés absents de dir (jamais d'écrasement).
func Install(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	src := source()
	files, _ := fs.Glob(src, "*.yaml")
	for _, f := range files {
		dst := filepath.Join(dir, path.Base(f))
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		b, err := fs.ReadFile(src, f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// LoadError est un profil illisible ou invalide.
type LoadError struct {
	File string
	Err  error
}

func (e LoadError) Error() string { return e.File + ": " + e.Err.Error() }

// Load lit les profils de dir ; un profil invalide est signalé sans bloquer
// les autres. Les profils livrés absents du dossier restent disponibles.
func Load(dir string) ([]*Profile, []LoadError) {
	builtin, err := Builtin()
	var errs []LoadError
	if err != nil {
		errs = append(errs, LoadError{"assets", err})
	}
	byID := map[string]*Profile{}
	for _, p := range builtin {
		byID[p.ID] = p
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			errs = append(errs, LoadError{filepath.Base(f), err})
			continue
		}
		p, err := Parse(b)
		if err != nil {
			errs = append(errs, LoadError{filepath.Base(f), err})
			continue
		}
		p.File = f
		if bp := byID[p.ID]; bp != nil {
			bb, _ := fs.ReadFile(source(), bp.File)
			p.Builtin = string(bb) == string(b)
		}
		byID[p.ID] = p
	}
	out := make([]*Profile, 0, len(byID))
	for _, p := range byID {
		out = append(out, p)
	}
	sortProfiles(out)
	return out, errs
}

func sortProfiles(ps []*Profile) {
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].Order != ps[j].Order {
			if ps[i].Order == 0 {
				return false
			}
			if ps[j].Order == 0 {
				return true
			}
			return ps[i].Order < ps[j].Order
		}
		return ps[i].ID < ps[j].ID
	})
}

// Find renvoie le profil id.
func Find(ps []*Profile, id string) *Profile {
	for _, p := range ps {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Issue est un problème de validation d'un profil contre le catalogue.
type Issue struct {
	Step   int    `json:"step"`
	Tool   string `json:"tool"`
	Key    string `json:"key"` // clé de traduction (profile.issue.*)
	Detail string `json:"detail,omitempty"`
	// State et Reason : état de l'outil dans le catalogue (catalog.state.*)
	// et raison (catalog.reason.*), pour expliquer une étape grisée.
	State  string `json:"state,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Blocking : l'étape ne peut pas s'exécuter (outil absent, profil inconnu,
	// distant interdit) ; sinon simple avertissement.
	Blocking bool `json:"blocking"`
}

// Validate vérifie le profil contre le catalogue pour des cibles locales
// et/ou distantes.
func (p *Profile) Validate(cat *catalog.Catalog, remote bool) []Issue {
	var out []Issue
	for i, s := range p.Steps {
		m := cat.ToolManifest(s.Tool)
		if m == nil {
			is := Issue{Step: i, Tool: s.Tool, Key: "profile.issue.tool_unavailable", Blocking: true, State: string(catalog.StateMissing)}
			// Raison du premier exe de l'outil trouvé dans le catalogue.
			for _, st := range cat.Status {
				if st.Tool == s.Tool {
					is.State, is.Reason, is.Detail = string(st.State), st.Reason, st.Detail
					if !st.State.Usable() {
						break
					}
				}
			}
			out = append(out, is)
			continue
		}
		tp := m.Profile(s.Profile)
		if tp == nil {
			out = append(out, Issue{Step: i, Tool: s.Tool, Key: "profile.issue.unknown_profile", Detail: s.Profile, Blocking: true})
			continue
		}
		if remote && s.Scope == ScopeMachine && !tp.Remote {
			out = append(out, Issue{Step: i, Tool: s.Tool, Key: "profile.issue.not_remote", Detail: s.Profile, Blocking: true})
		}
		for k := range s.Params {
			if _, ok := tp.Params[k]; !ok {
				out = append(out, Issue{Step: i, Tool: s.Tool, Key: "profile.issue.unknown_param", Detail: k})
			}
		}
	}
	if remote && p.LocalOnly {
		out = append(out, Issue{Step: -1, Key: "profile.issue.local_only", Blocking: true})
	}
	return out
}

// ApplyOverrides applique des surcharges « outil.param=valeur » (cibles
// Jalon, durée Tamis, plage Arpent…) ; une valeur « a,b » devient une liste
// si le paramètre par défaut en est une.
func (p *Profile) ApplyOverrides(over []string) (*Profile, error) {
	cp := *p
	cp.Steps = make([]Step, len(p.Steps))
	for i, s := range p.Steps {
		s.Params = cloneParams(s.Params)
		cp.Steps[i] = s
	}
	for _, o := range over {
		k, v, ok := strings.Cut(o, "=")
		tool, name, ok2 := strings.Cut(k, ".")
		if !ok || !ok2 || name == "" {
			return nil, fmt.Errorf("%q: tool.param=value expected", o)
		}
		found := false
		for i := range cp.Steps {
			s := &cp.Steps[i]
			if s.Tool != tool && s.Key(&cp) != tool {
				continue
			}
			found = true
			if s.Params == nil {
				s.Params = map[string]any{}
			}
			s.Params[name] = parseValue(v, s.Params[name])
		}
		if !found {
			return nil, fmt.Errorf("%q: no step for %s", o, tool)
		}
	}
	return &cp, nil
}

func cloneParams(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func parseValue(v string, prev any) any {
	switch prev.(type) {
	case []any, []string:
		var list []any
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				list = append(list, x)
			}
		}
		return list
	case bool:
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	case int, float64:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return v
}
