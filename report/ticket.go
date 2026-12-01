package report

import (
	"fmt"
	"strings"
)

// Ticket renvoie un résumé factuel de 5 à maxLines lignes, copiable dans
// GLPI, ServiceNow, TOPdesk… Les constats OK/Info ne sont listés que s'il
// reste de la place.
func (r *Report) Ticket(maxLines int) string {
	if maxLines < 5 {
		maxLines = 5
	}
	var lines []string
	c := map[Severity]int{}
	all := r.allFindings()
	for _, f := range all {
		c[f.Finding.Severity]++
	}
	lines = append(lines, fmt.Sprintf("[%s/%s %s] %s — %s — %s",
		r.Suite, r.Tool, r.ToolVersion, r.Title, r.Host.Name, r.StartedAt.Local().Format("2006-01-02 15:04")))
	colon := ": "
	if r.Language == "fr" {
		colon = " : " // typographie française
	}
	lines = append(lines, fmt.Sprintf("%s%s%s %d · %s %d · %s %d · %s %d",
		label(r.Language, "summary"), colon,
		label(r.Language, "critical"), c[SevCritical],
		label(r.Language, "problem"), c[SevProblem],
		label(r.Language, "warning"), c[SevWarning],
		label(r.Language, "ok"), c[SevOK]))
	// Constats triés par sévérité décroissante.
	sorted := make([]taggedFinding, len(all))
	copy(sorted, all)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].Finding.Severity.Rank() > sorted[j-1].Finding.Severity.Rank(); j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	room := maxLines - len(lines)
	if len(r.Limits) > 0 {
		room-- // une ligne réservée aux limites
	}
	shown := 0
	for _, tf := range sorted {
		f := tf.Finding
		if f.Severity.Rank() < SevWarning.Rank() && shown >= 3 {
			break
		}
		if shown == room-1 && len(sorted)-shown > 1 {
			lines = append(lines, fmt.Sprintf(label(r.Language, "and_more"), len(sorted)-shown))
			break
		}
		if shown >= room {
			break
		}
		s := fmt.Sprintf("- [%s] %s", strings.ToUpper(label(r.Language, string(f.Severity))), f.Title)
		if f.Subject != "" {
			s += " (" + f.Subject + ")"
		}
		if tf.Tool != "" && tf.Tool != r.Tool {
			s = "- " + tf.Tool + " " + s[2:]
		}
		lines = append(lines, oneLine(s, 160))
		shown++
	}
	if len(r.Limits) > 0 {
		lines = append(lines, oneLine(label(r.Language, "limits")+colon+strings.Join(r.Limits, " ; "), 200))
	}
	if len(all) == 0 {
		lines = append(lines, "- "+label(r.Language, "none"))
	}
	// Compléments factuels pour atteindre 5 lignes minimum.
	extra := []string{
		fmt.Sprintf("%s%s%s (%s)", label(r.Language, "host"), colon, r.Host.Name, r.Host.OS),
		fmt.Sprintf("%s%s%s", label(r.Language, "elevated"), colon, label(r.Language, map[bool]string{true: "yes", false: "no"}[r.Host.Elevated])),
		fmt.Sprintf("%s%s%s", label(r.Language, "finished"), colon, r.FinishedAt.Local().Format("2006-01-02 15:04:05")),
	}
	for i := 0; len(lines) < 5 && i < len(extra); i++ {
		lines = append(lines, strings.TrimSpace(extra[i]))
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return strings.Join(lines, "\n")
}

type taggedFinding struct {
	Tool    string
	Finding Finding
}

func (r *Report) allFindings() []taggedFinding {
	var out []taggedFinding
	for _, f := range r.Findings {
		out = append(out, taggedFinding{r.Tool, f})
	}
	for _, c := range r.Children {
		out = append(out, c.allFindings()...)
	}
	return out
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
