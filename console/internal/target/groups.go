package target

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Group est un groupe de cibles enregistré par client / site.
type Group struct {
	Name    string    `yaml:"name" json:"name"`
	Client  string    `yaml:"client" json:"client"`
	Site    string    `yaml:"site" json:"site"`
	Targets []Target  `yaml:"targets" json:"targets"`
	Updated time.Time `yaml:"updated" json:"updated"`
}

// GroupsFile est le fichier des groupes dans geometre-data/cibles/.
const GroupsFile = "groupes.yaml"

// LoadGroups lit les groupes enregistrés.
func LoadGroups(dir string) ([]Group, error) {
	b, err := os.ReadFile(filepath.Join(dir, GroupsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var gs []Group
	if err := yaml.Unmarshal(b, &gs); err != nil {
		return nil, fmt.Errorf("%s: %w", GroupsFile, err)
	}
	return gs, nil
}

// SaveGroup ajoute ou remplace un groupe (même nom, client et site).
func SaveGroup(dir string, g Group) error {
	if strings.TrimSpace(g.Name) == "" || len(g.Targets) == 0 {
		return errors.New("group name and targets required")
	}
	gs, err := LoadGroups(dir)
	if err != nil {
		return err
	}
	g.Updated = time.Now().UTC().Truncate(time.Second)
	replaced := false
	for i := range gs {
		if same(gs[i], g) {
			gs[i], replaced = g, true
		}
	}
	if !replaced {
		gs = append(gs, g)
	}
	return writeGroups(dir, gs)
}

// DeleteGroup supprime un groupe.
func DeleteGroup(dir string, g Group) error {
	gs, err := LoadGroups(dir)
	if err != nil {
		return err
	}
	var out []Group
	found := false
	for _, x := range gs {
		if same(x, g) {
			found = true
			continue
		}
		out = append(out, x)
	}
	if !found {
		return fs.ErrNotExist
	}
	return writeGroups(dir, out)
}

// FindGroup cherche un groupe par nom (et client/site s'ils sont donnés).
func FindGroup(gs []Group, name, client, site string) *Group {
	var match []Group
	for _, g := range gs {
		if !strings.EqualFold(g.Name, name) {
			continue
		}
		if client != "" && !strings.EqualFold(g.Client, client) || site != "" && !strings.EqualFold(g.Site, site) {
			continue
		}
		match = append(match, g)
	}
	if len(match) == 1 {
		return &match[0]
	}
	return nil
}

func same(a, b Group) bool {
	return strings.EqualFold(a.Name, b.Name) && strings.EqualFold(a.Client, b.Client) && strings.EqualFold(a.Site, b.Site)
}

func writeGroups(dir string, gs []Group) error {
	sort.SliceStable(gs, func(i, j int) bool {
		return strings.ToLower(gs[i].Client+"\x00"+gs[i].Site+"\x00"+gs[i].Name) < strings.ToLower(gs[j].Client+"\x00"+gs[j].Site+"\x00"+gs[j].Name)
	})
	b, err := yaml.Marshal(gs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, GroupsFile)
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
