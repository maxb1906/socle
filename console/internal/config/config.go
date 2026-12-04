// Package config lit et écrit geometre-data/config.yaml : la forme commune
// de la suite (technicien, langues, émetteur — paquet socle/config),
// répercutée dans le config.yaml de chaque outil, et les réglages propres à
// la console (parallélisme, délais, transport distant, chiffrement).
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	sconfig "github.com/maxb1906/socle/v2/config"
	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/suite"
	"gopkg.in/yaml.v3"
)

// Config est le contenu de config.yaml.
type Config struct {
	sconfig.Common `yaml:",inline"`

	// Parallel est le nombre de machines traitées en parallèle (défaut 8).
	Parallel int `yaml:"parallel" json:"parallel"`
	// ToolTimeout est le délai maximal par outil (0 : selon la durée du profil).
	ToolTimeout Duration `yaml:"tool_timeout" json:"tool_timeout"`
	// Budget borne la durée totale d'un bilan (0 : aucune borne).
	Budget Duration `yaml:"budget" json:"budget"`
	// Contracts liste les versions du contrat suite acceptées.
	Contracts []string `yaml:"contracts" json:"contracts"`
	// ScelleRecipients sont les destinataires age des archives Scellé ; vide,
	// une clé est créée pour chaque intervention et rangée dans le dossier.
	ScelleRecipients []string `yaml:"scelle_recipients" json:"scelle_recipients"`
	// NTLM autorise l'authentification NTLM (hors domaine) ; Kerberos sinon.
	NTLM bool `yaml:"ntlm" json:"ntlm"`
	// HTTPSOnly refuse WinRM en HTTP (5985), même en domaine.
	HTTPSOnly bool `yaml:"https_only" json:"https_only"`
	// Browser force le navigateur utilisé pour le PDF (Edge ou Chrome).
	Browser string `yaml:"browser" json:"browser"`
	// RemoteDir est le dossier de travail sur les cibles (fixe et documenté,
	// pour les exclusions antivirus).
	RemoteDir string `yaml:"remote_dir" json:"remote_dir"`
	// CyFunLevel est le niveau CyberFundamentals visé par la synthèse
	// (basic, important, essential ; défaut important).
	CyFunLevel string `yaml:"cyfun_niveau,omitempty" json:"cyfun_niveau,omitempty"`
	// ConstatsURL : adresse du site des pages de référence des constats
	// (tools/refconstats) ; à défaut, le dossier constats/ livré avec la
	// suite est utilisé s'il existe.
	ConstatsURL string `yaml:"constats_url,omitempty" json:"constats_url,omitempty"`
}

// Duration est une durée lisible en YAML (« 15m »).
type Duration time.Duration

// UnmarshalYAML accepte « 15m », « 90s » ou un nombre de secondes.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	s := strings.TrimSpace(n.Value)
	if s == "" || s == "0" {
		*d = 0
		return nil
	}
	if v, err := time.ParseDuration(s); err == nil {
		*d = Duration(v)
		return nil
	}
	var secs int
	if _, err := fmt.Sscan(s, &secs); err == nil {
		*d = Duration(time.Duration(secs) * time.Second)
		return nil
	}
	return fmt.Errorf("invalid duration %q", s)
}

// MarshalYAML écrit la durée sous forme lisible.
func (d Duration) MarshalYAML() (any, error) {
	if d == 0 {
		return "0", nil
	}
	return time.Duration(d).String(), nil
}

// D renvoie la durée.
func (d Duration) D() time.Duration { return time.Duration(d) }

// DefaultRemoteDir est le dossier de travail des cibles distantes
// (C:\ProgramData\<édition> : Geometre, Casse, Etabli).
func DefaultRemoteDir() string { return `C:\ProgramData\` + edition.Current().Dir }

// Defaults remplit les valeurs absentes.
func (c *Config) Defaults() {
	c.Normalize()
	if c.Parallel <= 0 {
		c.Parallel = 8
	}
	if c.Parallel > 64 {
		c.Parallel = 64
	}
	// Ancienne valeur par défaut (contrat 1 seul) : le contrat 2 s'y ajoute,
	// sans quoi les outils migrés seraient tous grisés.
	if len(c.Contracts) == 0 || len(c.Contracts) == 1 && c.Contracts[0] == "1" {
		c.Contracts = append([]string(nil), suite.AcceptedContracts...)
	}
	if c.RemoteDir == "" || !strings.HasPrefix(strings.ToUpper(c.RemoteDir), `C:\`) {
		c.RemoteDir = DefaultRemoteDir()
	}
}

// AcceptsContract indique si la version de contrat v est acceptée.
func (c *Config) AcceptsContract(v string) bool {
	for _, x := range c.Contracts {
		if x == v {
			return true
		}
	}
	return false
}

// Load lit path ; un fichier absent donne la configuration par défaut.
func Load(path string) (*Config, error) {
	c := &Config{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		c.Defaults()
		return c, nil
	}
	if err != nil {
		c.Defaults()
		return c, err
	}
	if err := yaml.Unmarshal(b, c); err != nil {
		d := &Config{}
		d.Defaults()
		return d, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	c.Defaults()
	return c, nil
}

// Template est le fichier commenté créé au premier lancement.
const Template = `# Configuration de Géomètre / Géomètre configuration
# Toutes les clés sont facultatives. / All keys are optional.

# Forme commune de la suite, répercutée dans la configuration de chaque outil.
technician: ""
lang: ""          # fr | en (vide : langue du système)
report_lang: ""   # langue de la synthèse et des rapports (vide : celle de l'interface)
issuer:
  name: ""
  company: ""
  contact: ""
  legal: ""
  color: ""       # #rrggbb
  logo: ""        # image relative à ce dossier : logo.png

# Console
parallel: 8       # machines traitées en parallèle
tool_timeout: 0   # délai par outil (0 : selon le profil)
budget: 0         # durée maximale d'un bilan (0 : aucune)
contracts: ["1", "2"]  # versions du contrat suite acceptées

# Exécution distante (PowerShell Remoting)
ntlm: false       # autoriser NTLM hors domaine (Kerberos sinon)
https_only: false # refuser WinRM en HTTP (5985)
remote_dir: 'C:\ProgramData\Geometre'

# Scellé : destinataires age des archives (age1…). Vide : une clé par intervention.
scelle_recipients: []

# Navigateur pour le PDF (vide : Edge ou Chrome détecté)
browser: ""
`

// WriteTemplate crée config.yaml s'il n'existe pas.
func WriteTemplate(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	ed := edition.Current()
	t := strings.NewReplacer("Géomètre", ed.Name, `C:\ProgramData\Geometre`, DefaultRemoteDir()).Replace(Template)
	return os.WriteFile(path, []byte(t), 0o644)
}

// Save écrit la configuration (les commentaires du modèle sont perdus).
func Save(path string, c *Config) error {
	c.Defaults()
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append([]byte("# Configuration de "+edition.Current().Name+" / "+edition.Current().Name+" configuration\n"), b...), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
