package report

import (
	"fmt"
	"strings"

	"github.com/maxb1906/socle/v2/suite"
)

// Translate rend un texte du rapport (produit dans la langue du rapport)
// dans les trois langues du contrat ; nil : le même texte partout.
type Translate func(text string) suite.Text

// SuiteSeverity convertit une sévérité du rapport en sévérité du contrat ;
// ok indique un constat à reporter (les vérifications réussies ne sont pas
// des points d'attention).
func SuiteSeverity(s Severity) (suite.Severity, bool) {
	switch s {
	case SevCritical:
		return suite.SevCritical, true
	case SevProblem:
		return suite.SevHigh, true
	case SevWarning:
		return suite.SevMedium, true
	case SevInfo:
		return suite.SevInfo, true
	}
	return "", false
}

var summaryWords = map[string][5]string{
	// critiques, problèmes, avertissements, aucun problème, droits
	"fr": {"critique(s)", "problème(s)", "avertissement(s)", "Aucun problème détecté.", "Vérifications incomplètes faute de droits administrateur."},
	"nl": {"kritiek(e)", "probleem/problemen", "waarschuwing(en)", "Geen problemen gevonden.", "Controles onvolledig zonder beheerdersrechten."},
	"en": {"critical", "problem(s)", "warning(s)", "No problem found.", "Checks incomplete without administrator rights."},
}

// ToResult rend le rapport en enveloppe result.json v2 : statut, points
// d'attention (avec le texte en FR/NL/EN via tr), compteurs, lacunes (limites
// de l'analyse, droits), journal des actions et résumé ticket. Les champs
// d'enveloppe (outil, version, hôte, horodatages, artefacts) sont complétés
// par suite.Main.
func (r *Report) ToResult(tr Translate) *suite.Result {
	if tr == nil {
		tr = func(s string) suite.Text { return suite.Text{FR: s, NL: s, EN: s} }
	}
	res := &suite.Result{Findings: []suite.Finding{}, Gaps: []suite.Gap{}, Journal: []suite.Action{}}
	c := map[Severity]int{}
	needAdmin := false
	for _, tf := range r.allFindings() {
		f := tf.Finding
		c[f.Severity]++
		if f.NeedsAdmin {
			needAdmin = true
		}
		sev, ok := SuiteSeverity(f.Severity)
		if !ok {
			continue
		}
		res.Counts.Add(sev)
		title := tr(f.Title)
		if f.Subject != "" {
			title = suite.Text{FR: title.FR + " (" + f.Subject + ")", NL: title.NL + " (" + f.Subject + ")", EN: title.EN + " (" + f.Subject + ")"}
		}
		if tf.Tool != "" && tf.Tool != r.Tool {
			title = suite.Text{FR: tf.Tool + " : " + title.FR, NL: tf.Tool + ": " + title.NL, EN: tf.Tool + ": " + title.EN}
		}
		sf := suite.Finding{ID: findingID(f.Code), Severity: sev, TitleKey: f.Code, Title: title, Params: f.Evidence, Ref: "report.html"}
		if f.Remediation != "" {
			sf.Hint = tr(f.Remediation)
		} else if f.Detail != "" {
			sf.Hint = tr(f.Detail)
		}
		res.Findings = append(res.Findings, sf)
	}
	switch r.Worst() {
	case SevCritical, SevProblem:
		res.Status = suite.StatusFail
	case SevWarning:
		res.Status = suite.StatusWarn
	default:
		res.Status = suite.StatusOK
	}
	for _, l := range r.Limits {
		res.Gaps = append(res.Gaps, suite.Gap{Reason: "limit", Impact: tr(l)})
	}
	if needAdmin {
		w := summaryWords
		res.Gaps = append(res.Gaps, suite.Gap{Reason: suite.GapNotAdmin, Impact: suite.T3(w["fr"][4], w["nl"][4], w["en"][4])})
	}
	title := tr(r.Title)
	line := func(lang string) string {
		w := summaryWords[lang]
		n := c[SevCritical] + c[SevProblem] + c[SevWarning]
		if n == 0 {
			return w[3]
		}
		return fmt.Sprintf("%d %s, %d %s, %d %s.", c[SevCritical], w[0], c[SevProblem], w[1], c[SevWarning], w[2])
	}
	res.Summary = suite.Text{FR: title.FR + "\n" + line("fr"), NL: title.NL + "\n" + line("nl"), EN: title.EN + "\n" + line("en")}
	if len(res.Findings) > 0 && res.Findings[0].Severity != suite.SevInfo {
		top := res.Findings[0].Title
		res.Summary.FR += "\n" + top.FR
		res.Summary.NL += "\n" + top.NL
		res.Summary.EN += "\n" + top.EN
	}
	res.Journal = append(res.Journal, r.Actions...)
	res.Ticket = strings.Split(r.Ticket(suite.TicketMax), "\n")
	return res
}

// findingID ramène un code de constat au format du contrat.
func findingID(code string) string {
	var b strings.Builder
	for _, r := range code {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == ':', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	s := strings.TrimLeft(b.String(), "._:-")
	if s == "" {
		s = "finding"
	}
	if len(s) > 96 {
		s = s[:96]
	}
	return s
}
