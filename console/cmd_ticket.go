package console

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/dossier"
	"github.com/maxb1906/socle/v2/console/internal/psa"
	"github.com/maxb1906/socle/v2/console/internal/registre"
	"github.com/maxb1906/socle/v2/console/internal/secret"
)

func init() {
	commands["ticket"] = command{run: cmdTicket}
}

func (e *env) psaSecrets() *secret.Store {
	return &secret.Store{Path: filepath.Join(e.layout.Data, "psa-secrets.dat"), EnvPrefix: strings.ToUpper(edition.Current().ID) + "_PSA"}
}

// cmdTicket : envoi du résumé d'un dossier vers l'outil de ticketing.
//
//	casse ticket config [--psa <nom> --secret <clé>]
//	casse ticket tester --psa <nom>
//	casse ticket envoyer --psa <nom> [--dossier <id>] [--ticket <n°>] [--joindre-pdf] [--oui]
func cmdTicket(e *env, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return e.usageErr("psa.usage")
	}
	sub, args := args[0], args[1:]
	fs := e.newFlags("ticket")
	name := fs.String("psa", "", "")
	dos := fs.String("dossier", "", "")
	num := fs.String("ticket", "", "")
	pdf := fs.Bool("joindre-pdf", false, "")
	key := fs.String("secret", "", "")
	yes := fs.Bool("oui", false, "")
	if _, ok := parseInterleaved(fs, args); !ok {
		e.commandHelp(fs, e.stderr)
		return 7
	}
	cfgPath := filepath.Join(e.layout.Data, "psa.yaml")
	cfg, err := psa.LoadConfig(cfgPath)
	if err != nil {
		return e.fail(err)
	}
	st := e.psaSecrets()
	if sub == "config" && *name == "" {
		if len(cfg.Instances) == 0 {
			fmt.Fprintln(e.stdout, e.T("psa.no_config", "path", cfgPath))
			return 0
		}
		for _, n := range cfg.Names() {
			in := cfg.Instances[n]
			var miss []string
			for _, k := range psa.Secrets[in.Type] {
				if v, err := st.Get(n, k); err != nil || v == "" {
					miss = append(miss, k)
				}
			}
			state := e.T("psa.secrets_ok")
			if len(miss) > 0 {
				state = e.T("psa.secrets_missing", "keys", strings.Join(miss, ", "))
			}
			fmt.Fprintf(e.stdout, "%-20s %-9s %s — %s\n", n, in.Type, in.URL, state)
		}
		return 0
	}
	in := cfg.Instances[*name]
	if in == nil {
		return e.usageErr("psa.unknown", "name", *name, "path", cfgPath)
	}
	switch sub {
	case "config":
		if *key == "" {
			return e.usageErr("psa.usage")
		}
		v, err := e.readSecret(e.T("psa.secret_prompt", "key", *key, "name", in.Name))
		if err != nil {
			return e.fail(err)
		}
		if err := st.Set(in.Name, *key, strings.TrimSpace(v)); err != nil {
			return e.fail(err)
		}
		fmt.Fprintln(e.stdout, e.T("psa.secret_saved", "key", *key, "name", in.Name))
		return 0
	case "tester", "test", "envoyer", "send":
	default:
		return e.usageErr("cli.unknown_command", "command", "ticket "+sub)
	}
	conn, err := psa.New(in, func(k string) (string, error) { return st.Get(in.Name, k) })
	if err != nil {
		return e.psaErr(err)
	}
	if sub == "tester" || sub == "test" {
		if err := conn.Check(e.ctx); err != nil {
			return e.psaErr(err)
		}
		fmt.Fprintln(e.stdout, e.T("psa.check_ok", "name", in.Name, "url", in.URL))
		return 0
	}
	// Dossier : celui demandé, sinon le plus récent.
	entries, _ := registre.Index(e.layout.Dossiers())
	var d *registre.Entry
	if *dos != "" {
		d = registre.Find(entries, *dos)
	} else if len(entries) > 0 {
		d = &entries[0]
	}
	if d == nil {
		return e.usageErr("psa.no_dossier", "id", *dos)
	}
	raw, err := os.ReadFile(filepath.Join(d.Dir, dossier.FileTicket))
	if err != nil {
		return e.fail(err)
	}
	title, body, _ := strings.Cut(strings.TrimSpace(string(raw)), "\n")
	tk := psa.Ticket{Title: strings.TrimSpace(title), Body: strings.TrimSpace(body)}
	h := sha256.New()
	h.Write(raw)
	if *pdf {
		b, err := os.ReadFile(filepath.Join(d.Dir, dossier.FilePDF))
		if err != nil {
			return e.usageErr("psa.no_pdf", "dir", d.Dir)
		}
		tk.Attachments = append(tk.Attachments, psa.Attachment{Name: dossier.FilePDF, Mime: "application/pdf", Data: b})
		h.Write(b)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	// Simulation → récapitulatif → confirmation → envoi → journal.
	action := e.T("psa.action_create")
	if *num != "" {
		action = e.T("psa.action_followup", "ticket", *num)
	}
	fmt.Fprintln(e.stdout, e.T("psa.preview", "name", in.Name, "type", in.Type, "url", in.URL, "action", action, "dossier", d.ID))
	fmt.Fprintln(e.stdout, "  "+tk.Title)
	for _, l := range strings.Split(tk.Body, "\n") {
		fmt.Fprintln(e.stdout, "  "+l)
	}
	for _, a := range tk.Attachments {
		fmt.Fprintf(e.stdout, "  + %s (%d Ko)\n", a.Name, (len(a.Data)+1023)/1024)
	}
	if in.InsecureHTTP {
		fmt.Fprintln(e.stderr, e.T("psa.insecure_warning"))
	}
	if !*yes && !e.confirm(e.T("psa.confirm")) {
		fmt.Fprintln(e.stdout, e.T("psa.refused"))
		return 6
	}
	var sent psa.Sent
	if *num != "" {
		sent, err = conn.Followup(e.ctx, *num, tk)
	} else {
		sent, err = conn.Create(e.ctx, tk)
	}
	// Journal, même en cas d'échec partiel (ticket créé, pièce jointe refusée).
	rec := map[string]any{"time": time.Now().UTC(), "action": "ticket." + sub, "instance": in.Name, "type": in.Type, "url": in.URL,
		"dossier": d.ID, "dir": d.Dir, "ticket": sent.ID, "followup": *num != "", "sha256": sum, "insecure_http": in.InsecureHTTP}
	if err != nil {
		rec["error"] = err.Error()
	}
	b, _ := json.Marshal(rec)
	appendLine(filepath.Join(e.layout.Data, "psa", "journal.jsonl"), b)
	if err != nil {
		if sent.ID != "" {
			fmt.Fprintln(e.stderr, e.T("psa.partial", "ticket", sent.ID))
		}
		return e.psaErr(err)
	}
	fmt.Fprintln(e.stdout, e.T("psa.sent", "ticket", sent.ID, "url", sent.URL))
	return 0
}

func (e *env) psaErr(err error) int {
	var pe *psa.Error
	if errors.As(err, &pe) {
		fmt.Fprintln(e.stderr, e.T("psa.err."+pe.Key, "detail", pe.Detail))
		if pe.Key == "config" || pe.Key == "insecure" {
			return 7
		}
		return 3
	}
	return e.fail(err)
}
