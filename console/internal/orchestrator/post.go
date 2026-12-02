package orchestrator

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
	"github.com/maxb1906/socle/v2/console/internal/procutil"
)

// ParamsToken est remplacé par chaque session par le chemin du fichier de
// paramètres (local : dossier de travail ; distant : poussé avec l'exe).
const ParamsToken = "{{params}}" //nolint:gosec // G101 : jeton de substitution, pas un secret

// runPost exécute l'étape finale de la Comparaison : « releve diff A B »
// sur la console, avec les deux relevés rapatriés (A = référence).
func (o *Orchestrator) runPost(ctx context.Context, pl *Plan) {
	j := pl.Post
	j.Started = time.Now().UTC()
	o.emit(Event{Kind: EvStepStart, Step: j.Key, Tool: "releve", Job: j})
	defer func() {
		j.Ended, j.State, j.Progress = time.Now().UTC(), StateDone, 100
		o.emit(Event{Kind: EvStepEnd, Step: j.Key, Tool: "releve", Job: j, Status: j.Status})
	}()
	var snaps []string
	for _, m := range pl.Machines {
		for _, mj := range m.Jobs {
			if mj.Step.Tool != "releve" || mj.Result == nil {
				continue
			}
			for _, a := range mj.Result.Artifacts {
				if strings.HasSuffix(a.Path, ".releve") {
					snaps = append(snaps, filepath.Join(mj.OutDir, filepath.FromSlash(a.Path)))
				}
			}
		}
	}
	if len(snaps) != 2 {
		j.Status, j.Err = suite.StatusError, "job.err.diff_inputs"
		return
	}
	tool, err := o.Catalog.Usable("releve", catalog.LocalArch())
	if err != nil {
		j.Status, j.Err, j.ErrDetail = suite.StatusError, "job.err.tool_unavailable", err.Error()
		return
	}
	if err := os.MkdirAll(j.OutDir, 0o755); err != nil {
		j.Status, j.Err, j.ErrDetail = suite.StatusError, "job.err.io", err.Error()
		return
	}
	html, js := filepath.Join(j.OutDir, "differences.html"), filepath.Join(j.OutDir, "differences.json")
	cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(cctx, tool.Path, "diff", snaps[0], snaps[1], "--html", html, "--json", js)
	cmd.Stdout, cmd.Stderr = &out, &out
	procutil.Hide(cmd)
	err = cmd.Run()
	o.audit("diff", nil, j, "", map[string]string{"a": filepath.Base(snaps[0]), "b": filepath.Base(snaps[1])})
	if _, serr := os.Stat(html); err != nil && serr != nil {
		j.Status, j.Err, j.ErrDetail = suite.StatusError, "job.err.run", strings.TrimSpace(out.String()+" "+err.Error())
		return
	}
	j.Status = suite.StatusOK
	j.Result = &suite.Result{Tool: "releve", Status: suite.StatusOK,
		Summary: suite.T("Différences entre "+pl.Machines[0].Dir+" (référence) et "+pl.Machines[1].Dir+" : voir differences.html.",
			"Differences between "+pl.Machines[0].Dir+" (reference) and "+pl.Machines[1].Dir+": see differences.html."),
		Findings: []suite.Finding{}, Gaps: []suite.Gap{}}
	for _, p := range []string{html, js} {
		if sum, size, err := suite.FileSHA256(p); err == nil {
			j.Result.Artifacts = append(j.Result.Artifacts, suite.Artifact{Path: filepath.Base(p), Kind: suite.KindFor(p), SHA256: sum, Size: size})
		}
	}
}
