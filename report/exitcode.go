package report

import "github.com/maxb1906/socle/v2/suite"

// Codes de sortie : ceux du contrat v2 (socle/suite), communs aux trois suites.
const (
	ExitOK          = suite.ExitOK          // aucun problème (constats OK/Info uniquement)
	ExitWarnings    = suite.ExitWarn        // au moins un avertissement
	ExitProblems    = suite.ExitFail        // au moins un problème ou constat critique
	ExitError       = suite.ExitError       // erreur d'exécution (l'analyse n'a pas pu aboutir)
	ExitInterrupted = suite.ExitInterrupted // interrompu (Ctrl+C, délai)
	ExitNoRights    = suite.ExitNoRights    // droits insuffisants pour l'opération demandée
	ExitRefused     = suite.ExitRefused     // action refusée par l'utilisateur (safety)
	ExitUsage       = suite.ExitUsage       // erreur d'utilisation (arguments) — 4 avant le contrat v2
	ExitReboot      = suite.ExitReboot      // redémarrage requis
)

// LegacyUsageExit est l'ancien code « mauvaise utilisation » de Casse (v1.x).
const LegacyUsageExit = 4

// Legacy convertit un code de sortie v2 vers la correspondance de Casse v1.x
// (option --legacy-exit-codes, conservée une version) : seul « mauvaise
// utilisation » change (7 → 4) ; 8 (redémarrage) n'existait pas et devient 0.
func Legacy(code int) int {
	switch code {
	case ExitUsage:
		return LegacyUsageExit
	case ExitReboot:
		return ExitOK
	}
	return code
}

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
