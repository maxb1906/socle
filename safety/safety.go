// Package safety impose le parcours de toute action en écriture :
// simulation → récapitulatif → confirmation explicite → exécution → journal
// horodaté. Une action peut déclarer une sauvegarde préalable obligatoire :
// si la sauvegarde échoue, l'action n'est pas exécutée.
//
// Le paquet n'importe aucune pile réseau (utilisé par Feuillet).
package safety

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/report"
)

// ErrRefused est renvoyée quand l'utilisateur refuse le plan.
var ErrRefused = errors.New("action refusée par l'utilisateur")

// Action est une opération en écriture.
type Action struct {
	ID          string // identifiant stable, ex. "spooler.purge"
	Description string // texte localisé présenté dans le récapitulatif
	Target      string // objet modifié (file, port, fichier…)
	Destructive bool   // perte de données possible (affiché en évidence)
	NeedsAdmin  bool   // nécessite l'élévation
	// Simulate décrit précisément l'effet sans rien modifier (ex. liste des
	// travaux qui seront perdus). Facultatif.
	Simulate func(ctx context.Context) ([]string, error)
	// Backup réalise la sauvegarde préalable et renvoie les chemins créés.
	// Si Backup est non nul et échoue, Run n'est pas appelé.
	Backup func(ctx context.Context) ([]string, error)
	// Run exécute l'action.
	Run func(ctx context.Context) error
}

// Plan est un ensemble ordonné d'actions soumis à une seule confirmation.
type Plan struct {
	Tool     string
	Title    string
	Actions  []Action
	Warnings []string // avertissements généraux (papier facturé, point de restauration…)
	// StopOnError interrompt le plan au premier échec (défaut : vrai via New).
	StopOnError bool
}

// New crée un plan qui s'arrête au premier échec.
func New(tool, title string) *Plan { return &Plan{Tool: tool, Title: title, StopOnError: true} }

// Add ajoute une action.
func (p *Plan) Add(a Action) *Plan { p.Actions = append(p.Actions, a); return p }

// StepSummary est la vue simulée d'une action.
type StepSummary struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Target      string   `json:"target,omitempty"`
	Destructive bool     `json:"destructive"`
	NeedsAdmin  bool     `json:"needs_admin"`
	HasBackup   bool     `json:"has_backup"`
	Effects     []string `json:"effects,omitempty"`
	SimError    string   `json:"sim_error,omitempty"`
}

// Summary est le récapitulatif présenté avant confirmation.
type Summary struct {
	Tool     string        `json:"tool"`
	Title    string        `json:"title"`
	Steps    []StepSummary `json:"steps"`
	Warnings []string      `json:"warnings,omitempty"`
}

// Text rend le récapitulatif en texte brut (CLI).
func (s Summary) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "== %s ==\n", s.Title)
	for i, st := range s.Steps {
		flag := ""
		if st.Destructive {
			flag += " [!]"
		}
		if st.NeedsAdmin {
			flag += " [admin]"
		}
		if st.HasBackup {
			flag += " [backup]"
		}
		fmt.Fprintf(&b, "%d. %s%s\n", i+1, st.Description, flag)
		if st.Target != "" {
			fmt.Fprintf(&b, "   → %s\n", st.Target)
		}
		for _, e := range st.Effects {
			fmt.Fprintf(&b, "     - %s\n", e)
		}
		if st.SimError != "" {
			fmt.Fprintf(&b, "     ! %s\n", st.SimError)
		}
	}
	for _, w := range s.Warnings {
		fmt.Fprintf(&b, "⚠ %s\n", w)
	}
	return b.String()
}

// Confirmer obtient la décision explicite de l'utilisateur.
type Confirmer interface {
	Confirm(ctx context.Context, s Summary) (bool, error)
}

// ConfirmFunc adapte une fonction en Confirmer.
type ConfirmFunc func(ctx context.Context, s Summary) (bool, error)

// Confirm implémente Confirmer.
func (f ConfirmFunc) Confirm(ctx context.Context, s Summary) (bool, error) { return f(ctx, s) }

// Deny refuse toujours (mode simulation pure, « --dry-run »).
var Deny = ConfirmFunc(func(context.Context, Summary) (bool, error) { return false, nil })

// Simulate calcule le récapitulatif sans rien modifier.
func (p *Plan) Simulate(ctx context.Context) Summary {
	s := Summary{Tool: p.Tool, Title: p.Title, Warnings: p.Warnings}
	for _, a := range p.Actions {
		st := StepSummary{ID: a.ID, Description: a.Description, Target: a.Target,
			Destructive: a.Destructive, NeedsAdmin: a.NeedsAdmin, HasBackup: a.Backup != nil}
		if a.Simulate != nil {
			eff, err := a.Simulate(ctx)
			st.Effects = eff
			if err != nil {
				st.SimError = err.Error()
			}
		}
		s.Steps = append(s.Steps, st)
	}
	return s
}

// Result est le bilan d'exécution.
type Result struct {
	Summary  Summary         `json:"summary"`
	Accepted bool            `json:"accepted"`
	Done     int             `json:"done"`
	Failed   int             `json:"failed"`
	Entries  []report.Action `json:"entries"`
}

// Execute déroule le parcours complet. Le journal reçoit chaque étape.
func Execute(ctx context.Context, p *Plan, c Confirmer, j *Journal) (*Result, error) {
	if c == nil {
		return nil, errors.New("safety: confirmation obligatoire")
	}
	res := &Result{Summary: p.Simulate(ctx)}
	log := func(a Action, phase, detail string, err error, backups []string) {
		e := report.Action{Time: time.Now().UTC(), Tool: p.Tool, Plan: p.Title, Action: a.ID,
			Phase: phase, Target: a.Target, Detail: detail, Backups: backups}
		if err != nil {
			e.Error = err.Error()
		}
		res.Entries = append(res.Entries, e)
		if j != nil {
			j.Write(e)
		}
	}
	for _, a := range p.Actions {
		log(a, "simulated", a.Description, nil, nil)
	}
	ok, err := c.Confirm(ctx, res.Summary)
	if err != nil {
		return res, err
	}
	if !ok {
		for _, a := range p.Actions {
			log(a, "refused", "", nil, nil)
		}
		return res, ErrRefused
	}
	res.Accepted = true
	var firstErr error
	for i, a := range p.Actions {
		if ctx.Err() != nil {
			firstErr = ctx.Err()
			for _, rest := range p.Actions[i:] {
				log(rest, "skipped", "annulé", ctx.Err(), nil)
			}
			break
		}
		log(a, "confirmed", "", nil, nil)
		var backups []string
		if a.Backup != nil {
			b, err := a.Backup(ctx)
			backups = b
			if err != nil {
				log(a, "failed", "sauvegarde impossible : action non exécutée", err, b)
				res.Failed++
				if firstErr == nil {
					firstErr = err
				}
				if p.StopOnError {
					for _, rest := range p.Actions[i+1:] {
						log(rest, "skipped", "plan interrompu", nil, nil)
					}
					break
				}
				continue
			}
			log(a, "backup", "", nil, b)
		}
		if a.Run == nil {
			log(a, "skipped", "aucune exécution définie", nil, nil)
			continue
		}
		if err := a.Run(ctx); err != nil {
			log(a, "failed", "", err, backups)
			res.Failed++
			if firstErr == nil {
				firstErr = err
			}
			if p.StopOnError {
				for _, rest := range p.Actions[i+1:] {
					log(rest, "skipped", "plan interrompu", nil, nil)
				}
				break
			}
			continue
		}
		log(a, "done", "", nil, backups)
		res.Done++
	}
	return res, firstErr
}
