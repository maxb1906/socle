// Package referentiel rattache les constats des outils des suites à un
// référentiel de sécurité — le CyberFundamentals Framework (CyFun) 2023 du
// Centre pour la Cybersécurité Belgique, et par lui aux mesures de
// l'article 21 de NIS2 — et calcule un taux de couverture et de conformité
// par niveau (Basic, Important, Essential).
//
// Le référentiel et les correspondances sont des fichiers YAML embarqués
// (data/) ; le moteur est générique (un référentiel = un fichier). C'est une
// aide à l'auto-évaluation : elle ne remplace pas l'évaluation par un
// organisme accrédité. Go pur, sans réseau.
package referentiel

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/maxb1906/socle/v2/suite"
)

//go:embed data
var dataFS embed.FS

// Level est un niveau d'assurance CyFun.
type Level string

// Niveaux, du plus bas au plus haut : chacun inclut les exigences des précédents.
const (
	Basic     Level = "basic"
	Important Level = "important"
	Essential Level = "essential"
)

// Levels liste les niveaux dans l'ordre croissant.
var Levels = []Level{Basic, Important, Essential}

// Rank : 0 basic, 1 important, 2 essential, -1 inconnu.
func (l Level) Rank() int {
	for i, v := range Levels {
		if v == l {
			return i
		}
	}
	return -1
}

// Valid indique un niveau connu.
func (l Level) Valid() bool { return l.Rank() >= 0 }

// ParseLevel accepte basic|important|essential (et les formes françaises
// « base », « essentiel »).
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "basic", "base", "basis":
		return Basic, true
	case "important", "belangrijk":
		return Important, true
	case "essential", "essentiel", "essentieel":
		return Essential, true
	}
	return "", false
}

// NIS2Measures : mesures de l'article 21.2 de la directive NIS2 (UE 2022/2555).
var NIS2Measures = map[string]suite.Text{
	"a": suite.T3("Analyse des risques et politiques de sécurité", "Risicoanalyse en beveiligingsbeleid", "Risk analysis and security policies"),
	"b": suite.T3("Gestion des incidents", "Incidentenbehandeling", "Incident handling"),
	"c": suite.T3("Continuité des activités, sauvegardes, gestion de crise", "Bedrijfscontinuïteit, back-ups, crisisbeheer", "Business continuity, backups, crisis management"),
	"d": suite.T3("Sécurité de la chaîne d'approvisionnement", "Beveiliging van de toeleveringsketen", "Supply chain security"),
	"e": suite.T3("Sécurité des systèmes : acquisition, maintenance, vulnérabilités", "Beveiliging van systemen: aanschaf, onderhoud, kwetsbaarheden", "System security: acquisition, maintenance, vulnerabilities"),
	"f": suite.T3("Évaluation de l'efficacité des mesures", "Beoordeling van de doeltreffendheid", "Assessing the effectiveness of measures"),
	"g": suite.T3("Cyberhygiène et formation", "Cyberhygiëne en opleiding", "Cyber hygiene and training"),
	"h": suite.T3("Cryptographie et chiffrement", "Cryptografie en versleuteling", "Cryptography and encryption"),
	"i": suite.T3("Ressources humaines, contrôle d'accès, gestion des actifs", "Personeelsbeveiliging, toegangsbeheer, beheer van middelen", "Human resources, access control, asset management"),
	"j": suite.T3("Authentification multifacteur et communications sécurisées", "Multifactorauthenticatie en beveiligde communicatie", "Multi-factor authentication and secured communications"),
}

// Control est une exigence du référentiel.
type Control struct {
	ID       string     `yaml:"id" json:"id"`
	Level    Level      `yaml:"niveau" json:"level"`
	Key      bool       `yaml:"cle" json:"key"`
	NIS2     []string   `yaml:"nis2" json:"nis2,omitempty"`
	Title    suite.Text `yaml:"titre" json:"title"`
	Verified bool       `yaml:"verifie" json:"verified"`
}

// Function renvoie la fonction NIST (ID, PR, DE, RS, RC).
func (c Control) Function() string {
	f, _, _ := strings.Cut(c.ID, ".")
	return f
}

// Framework est un référentiel.
type Framework struct {
	ID       string     `yaml:"id" json:"id"`
	Name     suite.Text `yaml:"nom" json:"name"`
	Source   string     `yaml:"source" json:"source"`
	Verified bool       `yaml:"verifie" json:"verified"`
	Controls []Control  `yaml:"exigences" json:"controls"`
	index    map[string]int
}

// Control renvoie l'exigence id (nil si inconnue).
func (f *Framework) Control(id string) *Control {
	if i, ok := f.index[id]; ok {
		return &f.Controls[i]
	}
	return nil
}

// Rule rattache un constat (motif) à des exigences.
type Rule struct {
	Finding  string   `yaml:"constat" json:"finding"`
	Controls []string `yaml:"exigences" json:"controls"`
}

// Match indique si l'identifiant de constat id correspond au motif de la règle.
func (r Rule) Match(id string) bool {
	ok, err := path.Match(r.Finding, id)
	return err == nil && ok
}

// Mapping est la correspondance d'un outil.
type Mapping struct {
	Tool      string `yaml:"outil" json:"tool"`
	Framework string `yaml:"referentiel" json:"framework"`
	// Coverage : exigences évaluées par la seule exécution réussie de l'outil.
	Coverage []string `yaml:"couverture" json:"coverage,omitempty"`
	Rules    []Rule   `yaml:"regles" json:"rules"`
}

// Set est un référentiel et les correspondances des outils.
type Set struct {
	Framework *Framework
	Mappings  map[string]*Mapping // par outil
}

// Default charge le référentiel CyFun 2023 et les correspondances embarqués.
func Default() (*Set, error) {
	return Load(dataFS, "data/cyfun-2023.yaml", "data/correspondances")
}

// Load charge un référentiel et un dossier de correspondances (*.yaml) depuis fsys.
func Load(fsys fs.FS, frameworkFile, mappingDir string) (*Set, error) {
	b, err := fs.ReadFile(fsys, frameworkFile)
	if err != nil {
		return nil, err
	}
	var f Framework
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s : %w", frameworkFile, err)
	}
	f.index = map[string]int{}
	for i, c := range f.Controls {
		f.index[c.ID] = i
	}
	s := &Set{Framework: &f, Mappings: map[string]*Mapping{}}
	entries, err := fs.ReadDir(fsys, mappingDir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		b, err := fs.ReadFile(fsys, path.Join(mappingDir, e.Name()))
		if err != nil {
			return nil, err
		}
		var m Mapping
		if err := yaml.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("%s : %w", e.Name(), err)
		}
		if m.Framework != f.ID {
			continue
		}
		if _, dup := s.Mappings[m.Tool]; dup {
			return nil, fmt.Errorf("%s : correspondance de %s en double", e.Name(), m.Tool)
		}
		s.Mappings[m.Tool] = &m
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Validate vérifie le référentiel et les correspondances.
func (s *Set) Validate() error {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	f := s.Framework
	if f.ID == "" || len(f.Controls) == 0 {
		add("référentiel vide")
	}
	seen := map[string]bool{}
	for _, c := range f.Controls {
		if seen[c.ID] {
			add("exigence %s en double", c.ID)
		}
		seen[c.ID] = true
		if !c.Level.Valid() {
			add("%s : niveau %q inconnu", c.ID, c.Level)
		}
		if c.Title.FR == "" || c.Title.NL == "" || c.Title.EN == "" {
			add("%s : titre FR/NL/EN incomplet", c.ID)
		}
		for _, n := range c.NIS2 {
			if _, ok := NIS2Measures[n]; !ok {
				add("%s : mesure NIS2 %q inconnue", c.ID, n)
			}
		}
	}
	tools := make([]string, 0, len(s.Mappings))
	for t := range s.Mappings {
		tools = append(tools, t)
	}
	sort.Strings(tools)
	for _, t := range tools {
		m := s.Mappings[t]
		for _, id := range m.Coverage {
			if f.Control(id) == nil {
				add("%s : couverture %s inconnue", t, id)
			}
		}
		for _, r := range m.Rules {
			if _, err := path.Match(r.Finding, ""); err != nil || r.Finding == "" {
				add("%s : motif %q invalide", t, r.Finding)
			}
			if len(r.Controls) == 0 {
				add("%s : %s sans exigence", t, r.Finding)
			}
			for _, id := range r.Controls {
				if f.Control(id) == nil {
					add("%s : %s vise %s, inconnue", t, r.Finding, id)
				}
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("référentiel %s : %s", f.ID, strings.Join(errs, " ; "))
	}
	return nil
}

// ControlsFor renvoie les exigences rattachées au constat id de l'outil tool.
func (s *Set) ControlsFor(tool, id string) []string {
	m := s.Mappings[tool]
	if m == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range m.Rules {
		if r.Match(id) {
			for _, c := range r.Controls {
				if !seen[c] {
					seen[c] = true
					out = append(out, c)
				}
			}
		}
	}
	return out
}
