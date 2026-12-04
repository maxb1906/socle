package console

import (
	"context"
	"os"
	"path/filepath"

	"github.com/maxb1906/socle/v2/crash"
	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/bilan"
	"github.com/maxb1906/socle/v2/console/internal/config"
	"github.com/maxb1906/socle/v2/console/internal/dossier"
)

// FinishHooks renvoie les étapes de fin d'un bilan, communes à la CLI et à
// la fenêtre : synthèse, PDF (facultatif ; onPDFErr signale un échec sans
// bloquer), puis empreintes SHA-256 du dossier (journal déjà fermé).
func FinishHooks(dataDir, work string, cfg *config.Config, pdf bool, onPDFErr func(error)) []func(context.Context, *bilan.Outcome) error {
	return finishHooks(dataDir, work, cfg, pdf, onPDFErr, "")
}

// finishHooks : idem, avec le nom de la planification (mode planifié).
func finishHooks(dataDir, work string, cfg *config.Config, pdf bool, onPDFErr func(error), planned string) []func(context.Context, *bilan.Outcome) error {
	return []func(context.Context, *bilan.Outcome) error{
		func(ctx context.Context, out *bilan.Outcome) error {
			_, files, err := dossier.Write(dossier.Input{Plan: out.Plan, Started: out.Started, Ended: out.Ended, Interrupted: out.Interrupted,
				Version: out.Version, Common: cfg.Common, DataDir: dataDir, CyFunLevel: cfg.CyFunLevel, Planned: planned, DocBase: docBase(cfg)}, out.Plan.ReportLang)
			out.Files = append(out.Files, files...)
			if err != nil || !pdf {
				return err
			}
			p, perr := dossier.PDF(ctx, out.Dir, work, cfg.Browser)
			if perr != nil {
				if onPDFErr != nil {
					onPDFErr(perr)
				}
				return nil
			}
			out.Files = append(out.Files, p)
			return nil
		},
		func(_ context.Context, out *bilan.Outcome) error {
			out.Files = append(out.Files, collectCrashes(dataDir, out)...)
			return nil
		},
		func(ctx context.Context, out *bilan.Outcome) error {
			p, err := dossier.WriteHashes(out.Dir)
			if err == nil {
				out.Files = append(out.Files, p)
			}
			return err
		},
	}
}

// collectCrashes range dans annexes/plantages/<machine>/<outil>/ les rapports
// de plantage laissés par les outils locaux en erreur (dossier de données de
// l'outil, <console>-data/outils/<outil>/plantages), y compris les erreurs
// fatales du runtime (converties par crash.Salvage). Les cibles distantes
// gardent leurs rapports sur le poste (dossier de travail de la console).
func collectCrashes(dataDir string, out *bilan.Outcome) []string {
	var files []string
	for _, m := range out.Plan.Machines {
		if !m.Target.Local {
			continue
		}
		for _, j := range m.Jobs {
			if j.Status != suite.StatusError {
				continue
			}
			src := filepath.Join(dataDir, "outils", j.Step.Tool, crash.DirName)
			crash.Salvage(j.Step.Tool, j.Version, src)
			got, _ := crash.Collect(src, filepath.Join(out.Dir, "annexes", crash.DirName, m.Dir, j.Step.Tool), out.Started)
			files = append(files, got...)
		}
	}
	return files
}

// docBase : site des pages de référence (config constats_url), sinon le
// dossier constats/ à côté de la console s'il existe.
func docBase(cfg *config.Config) string {
	if cfg.ConstatsURL != "" {
		return cfg.ConstatsURL
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	d := filepath.Join(filepath.Dir(exe), "constats")
	if _, err := os.Stat(filepath.Join(d, "index.html")); err != nil {
		return ""
	}
	return d
}
