package page

import (
	"fmt"
	"html"
	"html/template"
	"math"
	"strings"
)

// renderSVG dessine un graphique en barres ou en courbe, sans dépendance.
func renderSVG(c *Chart) template.HTML {
	if c == nil || len(c.Values) == 0 {
		return ""
	}
	const w, h, left, bottom, top, right = 760.0, 240.0, 56.0, 46.0, 14.0, 12.0
	maxV := c.Threshold
	for _, v := range c.Values {
		maxV = math.Max(maxV, v)
	}
	if maxV <= 0 {
		maxV = 1
	}
	maxV = niceCeil(maxV)
	plotW, plotH := w-left-right, h-top-bottom
	y := func(v float64) float64 { return top + plotH - v/maxV*plotH }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg" role="img" font-family="Segoe UI,Arial,sans-serif" font-size="11">`, w, h)
	for i := 0; i <= 4; i++ {
		v := maxV * float64(i) / 4
		yy := y(v)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#e3e7ec"/>`, left, yy, w-right, yy)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" fill="#5d6878">%s%s</text>`, left-6, yy+4, trimFloat(v), html.EscapeString(c.Unit))
	}
	n := len(c.Values)
	step := plotW / float64(n)
	labelEvery := int(math.Ceil(float64(n) / 12))
	if labelEvery < 1 {
		labelEvery = 1
	}
	if c.Kind == "line" {
		var pts []string
		for i, v := range c.Values {
			x := left + step*(float64(i)+0.5)
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y(v)))
		}
		fmt.Fprintf(&b, `<polyline fill="none" stroke="#8a5a2b" stroke-width="2" points="%s"/>`, strings.Join(pts, " "))
		for i, v := range c.Values {
			x := left + step*(float64(i)+0.5)
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="2.5" fill="#8a5a2b"><title>%s : %s%s</title></circle>`, x, y(v), label(c, i), trimFloat(v), html.EscapeString(c.Unit))
		}
	} else {
		bw := math.Max(step*0.7, 1)
		for i, v := range c.Values {
			x := left + step*float64(i) + (step-bw)/2
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#c9934f"><title>%s : %s%s</title></rect>`, x, y(v), bw, top+plotH-y(v), label(c, i), trimFloat(v), html.EscapeString(c.Unit))
		}
	}
	if c.Threshold > 0 {
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#b3261e" stroke-dasharray="5,4"/>`, left, y(c.Threshold), w-right, y(c.Threshold))
	}
	for i := range c.Values {
		if i%labelEvery != 0 {
			continue
		}
		x := left + step*(float64(i)+0.5)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" fill="#5d6878" transform="rotate(-35 %.1f %.1f)">%s</text>`, x, h-bottom+14, x, h-bottom+14, label(c, i))
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String()) //nolint:gosec // SVG construit ici, valeurs échappées
}

func label(c *Chart, i int) string {
	if i < len(c.Labels) {
		return html.EscapeString(c.Labels[i])
	}
	return ""
}

func niceCeil(v float64) float64 {
	exp := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*exp >= v {
			return m * exp
		}
	}
	return 10 * exp
}

func trimFloat(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.1f", v), "0"), ".")
}
