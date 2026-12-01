// Package config est la forme commune de config.yaml dans la suite
// (Arpent, Aplomb, Jalon, Géomètre…) : technicien, langues et émetteur des
// rapports. La console Géomètre la répercute dans le config.yaml de chaque
// outil (Propagate) sans toucher aux clés propres à l'outil.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileName est le fichier de préférences dans le dossier de données.
const FileName = "config.yaml"

// Issuer est l'émetteur des rapports (page de garde).
type Issuer struct {
	Name    string `yaml:"name" json:"name,omitempty"`
	Company string `yaml:"company" json:"company,omitempty"`
	Contact string `yaml:"contact" json:"contact,omitempty"`
	Legal   string `yaml:"legal" json:"legal,omitempty"`
	Color   string `yaml:"color" json:"color,omitempty"` // #rrggbb
	Logo    string `yaml:"logo" json:"logo,omitempty"`   // relatif au dossier de données
}

// IsZero indique si aucun champ n'est renseigné.
func (i Issuer) IsZero() bool { return i == Issuer{} }

// Common regroupe les clés communes à toute la suite.
type Common struct {
	Technician string `yaml:"technician" json:"technician,omitempty"`
	Lang       string `yaml:"lang" json:"lang,omitempty"`
	ReportLang string `yaml:"report_lang" json:"report_lang,omitempty"`
	Issuer     Issuer `yaml:"issuer" json:"issuer,omitzero"`
}

// Normalize nettoie les valeurs (espaces, couleur invalide, logo hors du dossier).
func (c *Common) Normalize() {
	c.Technician = strings.TrimSpace(c.Technician)
	c.Lang = normLang(c.Lang)
	c.ReportLang = normLang(c.ReportLang)
	c.Issuer.Color = strings.TrimSpace(c.Issuer.Color)
	if c.Issuer.Color != "" && !ValidColor(c.Issuer.Color) {
		c.Issuer.Color = ""
	}
	if !SafeLogo(c.Issuer.Logo) {
		c.Issuer.Logo = ""
	}
}

func normLang(l string) string {
	l = strings.ToLower(strings.TrimSpace(l))
	if l == "fr" || l == "nl" || l == "en" {
		return l
	}
	return ""
}

// ValidColor accepte une couleur CSS #rrggbb.
func ValidColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

// SafeLogo accepte un chemin relatif qui reste dans le dossier de données.
func SafeLogo(p string) bool {
	if p == "" {
		return true
	}
	l := filepath.ToSlash(p)
	return !filepath.IsAbs(p) && !strings.HasPrefix(l, "/") && !strings.HasPrefix(l, "../") && !strings.Contains(l, "/../") && l != ".." && !strings.Contains(l, ":")
}

// Load lit les clés communes de dir/config.yaml ; un fichier absent donne
// une configuration vide.
func Load(dir string) (Common, error) {
	var c Common
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return Common{}, fmt.Errorf("%s: %w", FileName, err)
	}
	c.Normalize()
	return c, nil
}

// Propagate écrit les clés communes dans dir/config.yaml en conservant les
// autres clés et les commentaires du fichier existant. Le logo est copié
// dans dir si srcDir le contient.
func Propagate(c Common, srcDir, dir string) error {
	c.Normalize()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, FileName)
	var doc yaml.Node
	if b, err := os.ReadFile(p); err == nil && len(bytes.TrimSpace(b)) > 0 {
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: not a mapping", p)
	}
	set := func(m *yaml.Node, key string, val *yaml.Node) {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				val.HeadComment, val.LineComment = m.Content[i+1].HeadComment, m.Content[i+1].LineComment
				m.Content[i+1] = val
				return
			}
		}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, val)
	}
	str := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
	set(root, "technician", str(c.Technician))
	set(root, "lang", str(c.Lang))
	set(root, "report_lang", str(c.ReportLang))
	var iss yaml.Node
	if err := iss.Encode(c.Issuer); err != nil {
		return err
	}
	set(root, "issuer", &iss)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if c.Issuer.Logo != "" && SafeLogo(c.Issuer.Logo) && srcDir != "" && filepath.Clean(srcDir) != filepath.Clean(dir) {
		if b, err := os.ReadFile(filepath.Join(srcDir, c.Issuer.Logo)); err == nil {
			dst := filepath.Join(dir, c.Issuer.Logo)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
				_ = os.WriteFile(dst, b, 0o644) //nolint:gosec // chemin relatif vérifié par SafeLogo
			}
		}
	}
	return nil
}
