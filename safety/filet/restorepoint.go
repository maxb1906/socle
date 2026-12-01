package filet

import "time"

// RestorePoint décrit le résultat d'une tentative de point de restauration.
type RestorePoint struct {
	Created  bool      `json:"created"`
	Existing time.Time `json:"existing,omitzero"` // point récent réutilisé (limite de 24 h)
	Disabled bool      `json:"disabled"`          // protection système désactivée
	Error    string    `json:"error,omitempty"`
}

// OK indique qu'un filet système existe (point créé ou point de moins de
// 24 h).
func (r RestorePoint) OK() bool { return r.Created || !r.Existing.IsZero() }
