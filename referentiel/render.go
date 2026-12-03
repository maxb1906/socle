package referentiel

import (
	"fmt"
	"strings"

	"github.com/maxb1906/socle/v2/suite"
)

// Textes du rendu (FR/NL/EN).
var (
	txtDisclaimer = suite.T3(
		"Aide à l'auto-évaluation : ne remplace pas l'évaluation par un organisme accrédité (CAB). Les exigences non couvertes sont à vérifier par entretien ou revue documentaire.",
		"Hulpmiddel voor zelfevaluatie: vervangt geen beoordeling door een geaccrediteerde instantie (CAB). Niet-gedekte eisen moeten via interview of documentcontrole worden nagegaan.",
		"Self-assessment aid: does not replace an assessment by an accredited body (CAB). Uncovered requirements must be checked through interviews or document review.")
	txtUnverified = suite.T3(
		"Correspondance à valider : niveaux et libellés du référentiel non encore vérifiés sur le document officiel du CCB.",
		"Te valideren koppeling: niveaus en omschrijvingen van het referentiekader nog niet gecontroleerd op het officiële CCB-document.",
		"Mapping to be validated: framework levels and labels not yet checked against the official CCB document.")
	levelNames = map[Level]suite.Text{
		Basic:     suite.T3("Basic", "Basic", "Basic"),
		Important: suite.T3("Important", "Important", "Important"),
		Essential: suite.T3("Essential", "Essential", "Essential"),
	}
	statusNames = map[Status]suite.Text{
		NonCompliant:  suite.T3("non conforme", "niet conform", "non-compliant"),
		Indeterminate: suite.T3("indéterminé", "onbepaald", "undetermined"),
		Compliant:     suite.T3("conforme", "conform", "compliant"),
		NotCovered:    suite.T3("non couvert", "niet gedekt", "not covered"),
	}
	txtHead = map[string]suite.Text{
		"level":     suite.T3("Niveau", "Niveau", "Level"),
		"coverage":  suite.T3("Couverture", "Dekking", "Coverage"),
		"compliant": suite.T3("Conformité", "Conformiteit", "Compliance"),
		"failed":    suite.T3("En défaut", "Tekortkomingen", "Failed"),
		"key":       suite.T3("Mesures clés en défaut", "Kernmaatregelen met tekortkoming", "Key measures failed"),
		"req":       suite.T3("Exigence", "Eis", "Requirement"),
		"evidence":  suite.T3("Constats", "Bevindingen", "Findings"),
		"nis2":      suite.T3("Mesure NIS2 (art. 21.2)", "NIS2-maatregel (art. 21.2)", "NIS2 measure (art. 21.2)"),
		"evaluated": suite.T3("Évaluées", "Geëvalueerd", "Evaluated"),
		"uncovered": suite.T3("Exigences non couvertes par les outils", "Eisen niet gedekt door de tools", "Requirements not covered by the tools"),
		"nonconf":   suite.T3("Exigences en défaut", "Eisen met tekortkomingen", "Failed requirements"),
	}
)

// LevelName renvoie le nom d'un niveau.
func LevelName(l Level, lang string) string { return levelNames[l].In(lang) }

// StatusName renvoie le libellé d'un statut.
func StatusName(s Status, lang string) string { return statusNames[s].In(lang) }

// Disclaimer renvoie l'avertissement du rapport (et la mention « à valider »).
func (c *Coverage) Disclaimer(lang string) []string {
	out := []string{txtDisclaimer.In(lang)}
	if !c.Verified {
		out = append(out, txtUnverified.In(lang))
	}
	return out
}

// Head renvoie un libellé d'en-tête du rendu.
func Head(key, lang string) string { return txtHead[key].In(lang) }

// SummaryLine résume le niveau visé en une ligne (ticket, synthèse).
func (c *Coverage) SummaryLine(lang string) string {
	l := c.Level(c.Target)
	return fmt.Sprintf("%s %s — %s %d %% · %s %d %% · %s %d",
		c.Name.In(lang), LevelName(c.Target, lang),
		Head("coverage", lang), l.CoveragePct(), Head("compliant", lang), l.CompliancePct(), Head("failed", lang), l.NonCompliant)
}

// Markdown rend la couverture en Markdown (synthese.md, commande referentiel).
func (c *Coverage) Markdown(lang string) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	for _, d := range c.Disclaimer(lang) {
		w("> %s\n", d)
	}
	w("\n| %s | %s | %s | %s | %s |\n|---|---|---|---|---|\n", Head("level", lang), Head("coverage", lang), Head("compliant", lang), Head("failed", lang), Head("key", lang))
	for _, l := range c.Levels {
		w("| %s | %d %% (%d/%d) | %d %% | %d | %d/%d |\n", LevelName(l.Level, lang), l.CoveragePct(), l.Evaluated, l.Total, l.CompliancePct(), l.NonCompliant, l.KeyFailed, l.KeyTotal)
	}
	if f := c.Failed(); len(f) > 0 {
		w("\n**%s**\n\n| %s | %s |\n|---|---|\n", Head("nonconf", lang), Head("req", lang), Head("evidence", lang))
		for _, r := range f {
			w("| %s %s | %s |\n", r.Control.ID, mdEscape(r.Control.Title.In(lang)), mdEscape(EvidenceText(r.Evidence, lang)))
		}
	}
	w("\n| %s | %s | %s |\n|---|---|---|\n", Head("nis2", lang), Head("evaluated", lang), Head("failed", lang))
	for _, n := range c.NIS2 {
		w("| %s) %s | %d/%d | %d |\n", n.Measure, n.Label.In(lang), n.Evaluated, n.Total, n.NonCompliant)
	}
	if u := c.Uncovered(); len(u) > 0 {
		w("\n**%s** (%d) : ", Head("uncovered", lang), len(u))
		ids := make([]string, len(u))
		for i, r := range u {
			ids[i] = r.Control.ID
		}
		w("%s\n", strings.Join(ids, ", "))
	}
	return b.String()
}

// EvidenceText résume les constats d'une exigence en défaut.
func EvidenceText(ev []Evidence, lang string) string {
	var parts []string
	seen := map[string]bool{}
	for _, e := range ev {
		k := e.Tool + "|" + e.Finding
		if seen[k] {
			continue
		}
		seen[k] = true
		n := 0
		for _, x := range ev {
			if x.Tool == e.Tool && x.Finding == e.Finding {
				n++
			}
		}
		s := e.Tool + ":" + e.Finding
		if t := e.Title.In(lang); t != "" {
			s += " (" + t + ")"
		}
		if n > 1 {
			s += fmt.Sprintf(" ×%d", n)
		}
		parts = append(parts, s)
		if len(parts) == 5 {
			parts = append(parts, "…")
			break
		}
	}
	return strings.Join(parts, " ; ")
}

func mdEscape(s string) string { return strings.ReplaceAll(s, "|", "\\|") }
