package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/planifie"
	"github.com/maxb1906/socle/v2/console/internal/profile"
	"github.com/maxb1906/socle/v2/winutil"
)

func init() {
	commands["planifier"] = command{run: cmdPlanifier}
}

// schtasks est remplaçable par les tests.
var schtasks planifie.Runner = planifie.Schtasks

func (e *env) planStore() *planifie.Store {
	return &planifie.Store{Dir: filepath.Join(e.layout.Data, "planifie"), Run: schtasks}
}

// cmdPlanifier : mode planifié sans agent (tâche planifiée Windows temporaire).
//
//	geometre planifier creer --profil P --cible local --frequence quotidienne|hebdomadaire [--jour lundi] --heure 03:00 --jusqu-au 2027-01-31 [--compte courant|systeme] [--client X] [--site Y] [--garder 30] [--oui] <nom>
//	geometre planifier lister | supprimer <nom> | executer <nom>
func cmdPlanifier(e *env, args []string) int {
	sub := "lister"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	fs := e.newFlags("planifier")
	var t planifie.Task
	fs.StringVar(&t.Profile, "profil", "", "")
	fs.StringVar(&t.Targets, "cible", "local", "")
	fs.StringVar(&t.Frequency, "frequence", planifie.Weekly, "")
	fs.StringVar(&t.Day, "jour", "", "")
	fs.StringVar(&t.At, "heure", "03:00", "")
	until := fs.String("jusqu-au", "", "")
	fs.StringVar(&t.Account, "compte", planifie.AccountCurrent, "")
	fs.StringVar(&t.Client, "client", "", "")
	fs.StringVar(&t.Site, "site", "", "")
	fs.IntVar(&t.Keep, "garder", 30, "")
	yes := fs.Bool("oui", false, "")
	asJSON := fs.Bool("json", false, "")
	pos, ok := parseInterleaved(fs, args)
	if !ok {
		e.commandHelp(fs, e.stderr)
		return 7
	}
	st := e.planStore()
	now := time.Now()
	switch sub {
	case "lister", "list":
		l := st.List()
		if *asJSON {
			return e.printJSON(l)
		}
		if len(l) == 0 {
			fmt.Fprintln(e.stdout, e.T("planifie.none"))
			return 0
		}
		tw := tabwriter.NewWriter(e.stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, e.T("planifie.header"))
		for _, x := range l {
			state := ""
			if x.Expired(now) {
				state = e.T("planifie.expired")
			}
			when := x.Frequency + " " + x.At
			if x.Frequency == planifie.Weekly {
				when = x.Frequency + " (" + x.Day + ") " + x.At
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", x.Name, x.Profile, x.Targets, when, x.Until.Format("2006-01-02"), state)
		}
		_ = tw.Flush()
		return 0
	case "supprimer", "delete", "executer", "run":
		if len(pos) != 1 {
			e.commandHelp(fs, e.stderr)
			return 7
		}
		var err error
		if sub == "executer" || sub == "run" {
			err = st.RunNow(pos[0])
		} else {
			err = st.Delete(pos[0], now)
		}
		if err != nil {
			return e.planErr(err)
		}
		e.planLog(sub, pos[0], nil)
		key := "planifie.done_delete"
		if sub == "executer" || sub == "run" {
			key = "planifie.done_run"
		}
		fmt.Fprintln(e.stdout, e.T(key, "name", pos[0]))
		return 0
	case "creer", "create":
	default:
		return e.usageErr("cli.unknown_command", "command", "planifier "+sub)
	}
	if len(pos) != 1 || t.Profile == "" || *until == "" {
		return e.usageErr("planifie.usage")
	}
	t.Name = pos[0]
	u, err := time.ParseInLocation("2006-01-02", *until, time.Local)
	if err != nil {
		return e.usageErr("planifie.err.until", "detail", *until)
	}
	t.Until = u
	p := profile.Find(e.profiles(), t.Profile)
	if p == nil {
		return e.usageErr("run.unknown_profile", "profile", t.Profile)
	}
	// Jamais de collecte forensic, de stress ni d'écriture sans technicien.
	if p.Forensic || p.Confirm || p.LocalOnly {
		return e.usageErr("planifie.err.profile_kind", "detail", p.ID)
	}
	for _, s := range p.Steps {
		if v, ok := s.Params["apply"]; ok && v == true {
			return e.usageErr("planifie.err.profile_kind", "detail", p.ID)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return e.fail(err)
	}
	t.Exe, t.Suite = exe, edition.Current().Dir
	t.MaxRun = max(5, p.Duration.Max*3/60)
	if err := t.Validate(now, planifie.Removable(exe), winutil.IsAdmin()); err != nil {
		return e.planErr(err)
	}
	// Simulation → récapitulatif → confirmation → journal.
	fmt.Fprintln(e.stdout, e.T("planifie.summary", "name", t.TaskPath(), "profile", t.Profile, "targets", t.Targets, "until", t.Until.Format("2006-01-02"), "account", t.Account))
	fmt.Fprintln(e.stdout, "  "+exe+" "+strings.Join(t.Args(), " "))
	if !*yes && !e.confirm(e.T("planifie.confirm")) {
		fmt.Fprintln(e.stdout, e.T("planifie.refused"))
		return 6
	}
	if err := st.Create(&t, now); err != nil {
		return e.planErr(err)
	}
	e.planLog("creer", t.Name, &t)
	fmt.Fprintln(e.stdout, e.T("planifie.created", "name", t.TaskPath()))
	return 0
}

func (e *env) planErr(err error) int {
	var pe *planifie.Error
	if errors.As(err, &pe) {
		return e.usageErr(pe.Key, "detail", pe.Detail)
	}
	return e.fail(err)
}

// planLog consigne une action dans <console>-data/planifie/journal.jsonl.
func (e *env) planLog(action, name string, t *planifie.Task) {
	b, _ := json.Marshal(map[string]any{"time": time.Now().UTC(), "action": "planifier." + action, "name": name, "task": t})
	appendLine(filepath.Join(e.layout.Data, "planifie", "journal.jsonl"), b)
}

// rotatePlanned ne garde que les N derniers dossiers d'une planification.
func (e *env) rotatePlanned(name string) {
	t, err := e.planStore().Get(name)
	if err != nil || t.Keep <= 0 {
		return
	}
	n := 0
	for _, d := range dossier.List(e.layout.Dossiers()) {
		if d.Intervention.Planned != name {
			continue
		}
		n++
		if n > t.Keep {
			_ = os.RemoveAll(d.Dir)
		}
	}
}
