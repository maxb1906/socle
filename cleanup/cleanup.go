// Package cleanup est le format de sélection de nettoyage échangé entre
// l'analyse (Cadastre, suite d'audit, lecture seule) et l'exécution (Purge,
// suite d'intervention, garde-fous d'écriture). Cadastre ne supprime jamais
// rien : il exporte ce que l'utilisateur a choisi, avec de quoi revérifier
// chaque élément juste avant sa suppression (taille, date, numéro de fichier).
package cleanup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

// Format identifie la version du format.
const Format = "cleanup-selection/1"

// Risques (codes couleur de Cadastre).
const (
	RiskGreen  = "green"  // sans risque
	RiskOrange = "orange" // avec précaution : confirmation explicite
	RiskRed    = "red"    // jamais à la main : refusé à l'import
)

// Item est un fichier, lien ou dossier vide à supprimer.
type Item struct {
	Path       string   `json:"path"`           // chemin absolu
	Rule       string   `json:"rule,omitempty"` // règle de Cadastre ("" : sélection manuelle)
	Risk       string   `json:"risk"`
	Dir        bool     `json:"dir,omitempty"`     // dossier à retirer s'il est vide
	Reparse    bool     `json:"reparse,omitempty"` // lien : seul le lien est retiré
	Size       uint64   `json:"size"`              // taille attendue (revalidation)
	Alloc      uint64   `json:"alloc"`             // espace libéré estimé
	MTime      int64    `json:"mtime"`             // date de modification attendue (Unix, secondes)
	FileID     uint64   `json:"file_id,omitempty"` // numéro de fichier attendu, 0 si inconnu
	Permanent  bool     `json:"permanent_only,omitempty"`
	System     bool     `json:"system,omitempty"` // zone système : droits administrateur
	CloseFirst []string `json:"close_first,omitempty"`
}

// Official est une action officielle (commandes documentées par l'éditeur,
// ex. arrêt de wuauserv autour du cache Windows Update).
type Official struct {
	Rule         string     `json:"rule"`
	Title        suite.Text `json:"title"`
	Risk         string     `json:"risk"`
	Commands     [][]string `json:"commands"`
	RestorePoint bool       `json:"restore_point"`
	Targets      []string   `json:"targets"`
	Alloc        uint64     `json:"alloc"`
	System       bool       `json:"system"`
	// Items : éléments supprimés à l'étape « null » de Commands (ex. vidage
	// du cache Windows Update entre l'arrêt et le redémarrage des services).
	Items []Item `json:"items,omitempty"`
}

// Selection est le fichier exporté par Cadastre et importé par Purge.
type Selection struct {
	Format   string     `json:"format"`
	Tool     string     `json:"tool"`
	Version  string     `json:"version"`
	Host     string     `json:"host"`
	Created  time.Time  `json:"created"`
	Volume   string     `json:"volume"`
	Mode     string     `json:"mode"` // recycle | permanent (souhait de l'utilisateur)
	Items    []Item     `json:"items"`
	Official []Official `json:"official,omitempty"`
	// Orange : l'utilisateur a confirmé les éléments « avec précaution ».
	Orange bool `json:"orange_confirmed"`
}

// Alloc renvoie l'espace estimé libéré par la sélection.
func (s *Selection) Alloc() uint64 {
	var n uint64
	for _, it := range s.Items {
		if !it.Dir {
			n += it.Alloc
		}
	}
	for _, o := range s.Official {
		n += o.Alloc
	}
	return n
}

// Validate refuse une sélection mal formée ou dangereuse : chemin relatif,
// racine de volume, dossiers système interdits, risque rouge, élément
// orange sans confirmation.
func (s *Selection) Validate() error {
	if s.Format != Format {
		return fmt.Errorf("format %q non pris en charge (attendu %q)", s.Format, Format)
	}
	var errs []string
	for _, it := range s.Items {
		switch {
		case !isAbs(it.Path):
			errs = append(errs, "chemin non absolu : "+it.Path)
		case Forbidden(it.Path):
			errs = append(errs, "chemin interdit : "+it.Path)
		case it.Risk == RiskRed:
			errs = append(errs, "risque rouge refusé : "+it.Path)
		case it.Risk == RiskOrange && !s.Orange:
			errs = append(errs, "élément « avec précaution » non confirmé : "+it.Path)
		case it.Risk != RiskGreen && it.Risk != RiskOrange:
			errs = append(errs, "risque inconnu "+it.Risk+" : "+it.Path)
		}
	}
	// Une action officielle (commandes documentées par l'éditeur, ex. DISM
	// pour WinSxS) est la seule voie pour une règle rouge : elle exige la
	// confirmation explicite, comme un élément orange.
	for _, o := range s.Official {
		if (o.Risk == RiskRed || o.Risk == RiskOrange) && !s.Orange {
			errs = append(errs, "action officielle non confirmée : "+o.Rule)
		}
		for _, it := range o.Items {
			if !isAbs(it.Path) || Forbidden(it.Path) {
				errs = append(errs, "chemin interdit ("+o.Rule+") : "+it.Path)
			}
		}
	}
	if len(errs) > 0 {
		if len(errs) > 5 {
			errs = append(errs[:5], fmt.Sprintf("… et %d autre(s)", len(errs)-5))
		}
		return errors.New(strings.Join(errs, " ; "))
	}
	return nil
}

func isAbs(p string) bool {
	return filepath.IsAbs(p) || len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') || strings.HasPrefix(p, `\\`)
}

// forbidden : racines et dossiers que rien ne doit supprimer, quel que soit
// le fichier de sélection (défense en profondeur, en plus de la liste noire
// de Cadastre et des garde-fous de Purge).
var forbidden = []string{
	`windows\system32`, `windows\syswow64`, `windows\winsxs`, `windows\servicing`, `windows\boot`,
	`windows\fonts`, `windows\inf`, `program files\windowsapps`, `system volume information`, `$recycle.bin`,
	`boot`, `efi`, `recovery`,
}

// Forbidden indique un chemin qu'aucune sélection ne peut viser : racine de
// volume, fichier système de premier niveau, dossiers vitaux de Windows.
func Forbidden(p string) bool {
	l := strings.ToLower(strings.ReplaceAll(p, "/", `\`))
	l = strings.TrimPrefix(l, `\\?\`)
	if len(l) >= 2 && l[1] == ':' {
		l = l[2:]
	}
	l = strings.Trim(l, `\`)
	if l == "" {
		return true // racine de volume
	}
	for _, f := range forbidden {
		if l == f || strings.HasPrefix(l, f+`\`) {
			return true
		}
	}
	switch l {
	case "pagefile.sys", "hiberfil.sys", "swapfile.sys", "bootmgr", "windows", "users", "program files", "program files (x86)", "programdata":
		return true
	}
	return false
}

// Save écrit la sélection (JSON indenté).
func (s *Selection) Save(path string) error {
	if s.Format == "" {
		s.Format = Format
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// Load lit et valide une sélection.
func Load(path string) (*Selection, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Selection
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s : %w", path, err)
	}
	return &s, s.Validate()
}
