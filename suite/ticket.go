package suite

import (
	"fmt"
	"strings"
)

// NormalizeTicket garantit un résumé « ticket » de TicketMin à TicketMax
// lignes, sans retour à la ligne interne : celui de l'outil s'il convient
// (tronqué à TicketMax), sinon un résumé construit depuis le résultat.
func NormalizeTicket(lines []string, r *Result, lang string) []string {
	var clean []string
	for _, l := range lines {
		for _, p := range strings.Split(strings.ReplaceAll(l, "\r", ""), "\n") {
			if p = strings.TrimSpace(p); p != "" {
				clean = append(clean, p)
			}
		}
	}
	if len(clean) >= TicketMin {
		if len(clean) > TicketMax {
			clean = clean[:TicketMax]
		}
		return clean
	}
	return BuildTicket(r, lang)
}

var ticketWords = map[string][6]string{
	// statut, points d'attention, lacunes, aucun point, rapport, critiques/élevés
	"fr": {"Statut", "Points d'attention", "Lacunes", "aucun point d'attention", "Rapport", "critiques/élevés"},
	"nl": {"Status", "Aandachtspunten", "Hiaten", "geen aandachtspunten", "Rapport", "kritiek/hoog"},
	"en": {"Status", "Findings", "Gaps", "no findings", "Report", "critical/high"},
	"de": {"Status", "Befunde", "Lücken", "keine Befunde", "Bericht", "kritisch/hoch"},
}

var statusWords = map[Status][4]string{
	StatusOK:      {"OK", "OK", "OK", "OK"},
	StatusWarn:    {"avertissements", "waarschuwingen", "warnings", "Warnungen"},
	StatusFail:    {"problèmes", "problemen", "problems", "Probleme"},
	StatusPartial: {"partiel (interrompu)", "gedeeltelijk (onderbroken)", "partial (interrupted)", "teilweise (unterbrochen)"},
	StatusError:   {"erreur d'exécution", "uitvoeringsfout", "execution error", "Ausführungsfehler"},
	StatusDenied:  {"droits insuffisants", "onvoldoende rechten", "insufficient rights", "unzureichende Rechte"},
	StatusRefused: {"action refusée", "actie geweigerd", "action refused", "Aktion abgelehnt"},
}

// BuildTicket construit un résumé ticket de 5 à 10 lignes depuis un résultat.
func BuildTicket(r *Result, lang string) []string {
	if !ValidLang(lang) {
		lang = "fr"
	}
	w := ticketWords[lang]
	li := map[string]int{"fr": 0, "nl": 1, "en": 2, "de": 3}[lang]
	st := string(r.Status)
	if sw, ok := statusWords[r.Status]; ok {
		st = sw[li]
	}
	head := r.Tool
	if r.Version != "" {
		head += " " + r.Version
	}
	if r.Host.Name != "" {
		head += " — " + r.Host.Name
	}
	if !r.Ended.IsZero() {
		head += " — " + r.Ended.Format("2006-01-02 15:04")
	}
	out := []string{head, w[0] + " : " + st}
	if lang != "fr" {
		out[1] = w[0] + ": " + st
	}
	for _, l := range strings.Split(r.Summary.In(lang), "\n") {
		if l = strings.TrimSpace(l); l != "" && len(out) < 5 {
			out = append(out, l)
		}
	}
	sep := " : "
	if lang != "fr" {
		sep = ": "
	}
	if n := r.Counts.Total(); n > 0 {
		out = append(out, fmt.Sprintf("%s%s%d (%d %s)", w[1], sep, n, r.Counts.Critical+r.Counts.High, w[5]))
	} else {
		out = append(out, w[1]+sep+w[3])
	}
	for _, f := range r.Findings {
		if len(out) >= TicketMax-2 {
			break
		}
		if f.Severity == SevInfo {
			continue
		}
		out = append(out, fmt.Sprintf("- [%s] %s", f.Severity, f.Title.In(lang)))
	}
	if len(r.Gaps) > 0 {
		out = append(out, fmt.Sprintf("%s%s%d", w[2], sep, len(r.Gaps)))
	}
	for _, a := range r.Artifacts {
		if a.Kind == KindReport {
			out = append(out, w[4]+sep+a.Path)
			break
		}
	}
	for len(out) < TicketMin {
		out = append(out, fmt.Sprintf("%s%s%s", w[0], sep, string(r.Status)))
		if len(out) < TicketMin {
			out = append(out, "run "+r.RunID)
		}
	}
	if len(out) > TicketMax {
		out = out[:TicketMax]
	}
	return out
}
