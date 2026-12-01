package filet

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

// Step est une étape élémentaire d'une action planifiée (affichée dans la
// simulation).
type Step struct {
	Kind   string     `json:"kind"`   // move, delete, reg-export, reg-delete, service-stop, run…
	Target string     `json:"target"` // chemin, clé, service, commande
	Detail suite.Text `json:"detail,omitzero"`
}

// Action est une action planifiée : ce qui sera fait, la taille, le risque,
// la réversibilité.
type Action struct {
	ID         string            `json:"id"`       // identifiant unique dans le plan
	Kind       string            `json:"kind"`     // famille (profiles.delete, cache.wu…)
	Category   string            `json:"category"` // profils, residus, caches, restauration…
	Title      suite.Text        `json:"title"`
	Risk       Risk              `json:"risk"`
	Reversible bool              `json:"reversible"`
	Reboot     bool              `json:"reboot"`
	Admin      bool              `json:"admin"`
	Size       int64             `json:"size"` // octets récupérés ou copiés
	Selected   bool              `json:"selected"`
	Steps      []Step            `json:"steps"`
	Warnings   []suite.Text      `json:"warnings,omitempty"`
	Params     map[string]string `json:"params,omitempty"`
}

// Plan est le résultat d'une simulation, réutilisable pour l'exécution
// (éventuellement par un processus élevé).
type Plan struct {
	Tool    string    `json:"tool"`
	Host    string    `json:"host"`
	Created time.Time `json:"created"`
	Profile string    `json:"profile,omitempty"`
	Actions []Action  `json:"actions"`
}

// SelectedActions renvoie les actions cochées.
func (p *Plan) SelectedActions() []Action {
	var out []Action
	for _, a := range p.Actions {
		if a.Selected {
			out = append(out, a)
		}
	}
	return out
}

// Select coche exactement les actions dont l'identifiant est fourni.
func (p *Plan) Select(ids []string) {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for i := range p.Actions {
		p.Actions[i].Selected = set[p.Actions[i].ID]
	}
}

// Totals résume les actions cochées.
type Totals struct {
	Count        int   `json:"count"`
	Size         int64 `json:"size"`
	MaxRisk      Risk  `json:"max_risk"`
	Reboot       bool  `json:"reboot"`
	Admin        bool  `json:"admin"`
	Irreversible int   `json:"irreversible"`
	RestorePoint bool  `json:"restore_point"` // un point de restauration sera tenté
}

// Totals calcule le résumé des actions cochées.
func (p *Plan) Totals() Totals {
	t := Totals{MaxRisk: RiskNone}
	for _, a := range p.SelectedActions() {
		t.Count++
		t.Size += a.Size
		if a.Risk.Rank() > t.MaxRisk.Rank() {
			t.MaxRisk = a.Risk
		}
		t.Reboot = t.Reboot || a.Reboot
		t.Admin = t.Admin || a.Admin
		if !a.Reversible {
			t.Irreversible++
		}
	}
	t.RestorePoint = t.MaxRisk.Rank() >= RiskMedium.Rank()
	return t
}

// Save écrit le plan en JSON (droits restreints).
func (p *Plan) Save(path string) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// LoadPlan relit un plan enregistré.
func LoadPlan(path string) (*Plan, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Plan
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("plan illisible : %w", err)
	}
	return &p, nil
}

// HumanSize rend une taille lisible (Go, Mo, Ko).
func HumanSize(n int64) string {
	const k = 1024
	switch {
	case n >= k*k*k:
		return fmt.Sprintf("%.1f Go", float64(n)/(k*k*k))
	case n >= k*k:
		return fmt.Sprintf("%.1f Mo", float64(n)/(k*k))
	case n >= k:
		return fmt.Sprintf("%.0f Ko", float64(n)/k)
	}
	return fmt.Sprintf("%d o", n)
}
