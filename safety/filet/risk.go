package filet

// Risk est le niveau de risque d'une commande ou d'une action en écriture.
type Risk string

const (
	RiskNone   Risk = "none"   // lecture seule
	RiskLow    Risk = "low"    // caches
	RiskMedium Risk = "medium" // profils, restauration
	RiskHigh   Risk = "high"   // résidus de pilotes, filtres
)

// Rank ordonne les risques.
func (r Risk) Rank() int {
	switch r {
	case RiskNone:
		return 0
	case RiskLow:
		return 1
	case RiskMedium:
		return 2
	case RiskHigh:
		return 3
	}
	return 4
}
