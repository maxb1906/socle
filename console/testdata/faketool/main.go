// Outil factice de la suite pour les tests de Géomètre sur la devbox : il
// prend l'identité de l'outil d'après le nom de son exe (aplomb, releve,
// rodage-cli…), annonce les mêmes profils que l'outil réel et renvoie le
// result.json de fixtures/<outil>.json (contrat suite v1, socle).
//
// Paramètres de test : fail (erreur), sleep (durée), status (forcé).
package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

//go:embed fixtures/*.json
var fixtures embed.FS

var profiles = map[string][]suite.Profile{
	"aplomb":    {{ID: "rapide", Label: suite.T("Audit de sécurité complet", "Full security audit"), Admin: suite.AdminRecommended, Remote: true, DurationS: 60}},
	"arpent":    {{ID: "rapide", Label: suite.T("Inventaire du sous-réseau", "Subnet inventory"), Remote: true, DurationS: 300, Params: map[string]any{"range": "", "ports": "quick", "site": "geometre", "technician": "", "udp": true}}},
	"jalon":     {{ID: "rapide", Label: suite.T("Passerelle, DNS et cibles métier", "Gateway, DNS and business targets"), Remote: true, DurationS: 45, Params: map[string]any{"cibles": []any{"https://www.microsoft.com"}}}},
	"releve":    {{ID: "rapide", Label: suite.T("Inventaire applicatif", "Application inventory"), Admin: suite.AdminRecommended, Remote: true, DurationS: 60}},
	"cadastre":  {{ID: "resume", Label: suite.T("Analyse disque (résumé)", "Disk analysis (summary)"), Admin: suite.AdminRecommended, Remote: true, DurationS: 90}},
	"rodage":    {{ID: "info", Label: suite.T("Inventaire matériel", "Hardware inventory"), Remote: true, DurationS: 10}, {ID: "stress", Label: suite.T("Stress", "Stress"), Remote: false, DurationS: 600, Params: map[string]any{"duration": "10m"}}},
	"tamis":     {{ID: "capture", Label: suite.T("Capture", "Capture"), Admin: suite.AdminRequired, Remote: true, DurationS: 300, Params: map[string]any{"duree": "5m"}}},
	"scelle":    {{ID: "rapide", Label: suite.T("Collecte volatile", "Volatile collection"), Admin: suite.AdminRequired, Remote: true, DurationS: 120, Params: map[string]any{"recipients": []any{}, "window": "48h", "case": "", "operator": "", "reason": "", "console_footprint": []any{}, "allow_system_volume": true}}},
	"trousseau": {{ID: "rapide", Label: suite.T("Cartographie AD", "AD mapping"), Remote: false, DurationS: 300}},
}

var domains = map[string]string{"aplomb": "securite-windows", "arpent": "reseau", "jalon": "connectivite", "releve": "applicatif",
	"cadastre": "stockage", "rodage": "materiel", "tamis": "trafic", "scelle": "forensic", "trousseau": "active-directory"}

func toolName() string {
	n := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	n = strings.TrimSuffix(n, "-cli")
	if _, ok := profiles[n]; !ok {
		return "aplomb"
	}
	return n
}

func main() {
	if !suite.IsSuiteCommand(os.Args[1:]) {
		fmt.Println("interface native")
		return
	}
	name := toolName()
	scope := suite.ScopeMachine
	switch name {
	case "arpent":
		scope = suite.ScopeNetwork
	case "jalon":
		scope = suite.ScopeConnectivity
	case "trousseau":
		scope = suite.ScopeDomain
	}
	t := suite.ToolFunc{
		M: suite.Manifest{Tool: name, Version: "1.0.0-test", Domain: domains[name], Scope: scope, Profiles: profiles[name], Outputs: []string{"html"}},
		F: func(ctx context.Context, req *suite.Request, em *suite.Emitter) (*suite.Result, error) {
			em.Phase("collect", suite.T("Collecte", "Collection"))
			if d := req.ParamDuration("sleep", 0); d > 0 {
				select {
				case <-time.After(d):
				case <-ctx.Done():
					return &suite.Result{Summary: suite.T("Interrompu", "Interrupted")}, nil
				}
			}
			if req.ParamBool("fail", false) {
				return nil, fmt.Errorf("échec simulé")
			}
			em.Progress(50)
			b, err := fixtures.ReadFile("fixtures/" + name + ".json")
			if err != nil {
				return nil, err
			}
			var r suite.Result
			if err := json.Unmarshal(b, &r); err != nil {
				return nil, err
			}
			r.Host = suite.Host{}
			if s := req.Param("status", ""); s != "" {
				r.Status = suite.Status(s)
			}
			report := fmt.Sprintf("<html><body><h1>%s</h1><p>%s</p></body></html>", name, r.Summary.In(req.ReportLang))
			if err := os.WriteFile(filepath.Join(req.Out, "rapport.html"), []byte(report), 0o644); err != nil {
				return nil, err
			}
			for _, f := range r.Findings {
				em.Finding(f)
			}
			r.Artifacts = nil
			em.Progress(100)
			return &r, nil
		},
	}
	os.Exit(suite.Main(os.Args[2:], t, os.Stdout, os.Stderr))
}
