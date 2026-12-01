package report

// Codes de sortie normalisés, communs à tous les outils des suites.
const (
	ExitOK       = 0 // aucun problème (constats OK/Info uniquement)
	ExitWarnings = 1 // au moins un avertissement
	ExitProblems = 2 // au moins un problème ou constat critique
	ExitError    = 3 // erreur d'exécution (l'analyse n'a pas pu aboutir)
	ExitUsage    = 4 // erreur d'utilisation (arguments)
	ExitNoRights = 5 // droits insuffisants pour l'opération demandée
	ExitRefused  = 6 // action refusée par l'utilisateur (safety)
)

// ExitCode dérive le code de sortie de la pire sévérité du rapport.
func (r *Report) ExitCode() int {
	switch r.Worst() {
	case SevCritical, SevProblem:
		return ExitProblems
	case SevWarning:
		return ExitWarnings
	}
	return ExitOK
}
