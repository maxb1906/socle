package console

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/console/internal/testkit"
)

func TestTicketSend(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.URL.Path+" "+string(b))
		if r.Header.Get("Authorization") != "Token token=secret" {
			w.WriteHeader(401)
			return
		}
		_, _ = io.WriteString(w, `{"id":9,"number":"31009"}`)
	}))
	defer srv.Close()
	tools, data := testkit.Suite(t), t.TempDir()
	c := func(stdin string, args ...string) (int, string) {
		var out, errb bytes.Buffer
		code := run(context.Background(), append([]string{"--lang", "fr", "--data", data, "--tools", tools}, args...), strings.NewReader(stdin), &out, &errb)
		return code, out.String() + errb.String()
	}
	if code, out := c("", "ticket", "config"); code != 0 || !strings.Contains(out, "psa.yaml") {
		t.Fatalf("config vide : %d %s", code, out)
	}
	_ = os.WriteFile(filepath.Join(data, "psa.yaml"), []byte("instances:\n  zam:\n    type: zammad\n    url: "+srv.URL+"\n    insecure_http: true\n    file: Support\n    client: it@client.be\n"), 0o600)
	t.Setenv(strings.ToUpper(edition.Current().ID)+"_PSA_ZAM_TOKEN", "secret")
	if code, out := c("", "ticket", "tester", "--psa", "zam"); code != 0 {
		t.Fatalf("tester : %d %s", code, out)
	}
	if code, out := c("", "ticket", "envoyer", "--psa", "zam"); code != 7 || !strings.Contains(out, "Aucun dossier") {
		t.Fatalf("sans dossier : %d %s", code, out)
	}
	if code, out := c("", "run", "--profile", "bilan-poste", "--yes", "--no-pdf", "--client", "ACME"); code != 2 {
		t.Fatalf("run : %d %s", code, out)
	}
	n := len(got)
	if code, out := c("n\n", "ticket", "envoyer", "--psa", "zam"); code != 6 || len(got) != n {
		t.Fatalf("refus : %d %s", code, out)
	}
	if code, out := c("", "ticket", "envoyer", "--psa", "zam", "--joindre-pdf", "--oui"); code != 7 {
		t.Fatalf("pdf absent : %d %s", code, out)
	}
	code, out := c("", "ticket", "envoyer", "--psa", "zam", "--oui")
	if code != 0 || !strings.Contains(out, "ticket 31009") || len(got) != n+1 || !strings.Contains(got[n], `"group":"Support"`) {
		t.Fatalf("envoi : %d %s %q", code, out, got)
	}
	j, _ := os.ReadFile(filepath.Join(data, "psa", "journal.jsonl"))
	if !strings.Contains(string(j), `"ticket":"31009"`) || !strings.Contains(string(j), `"sha256"`) {
		t.Fatalf("journal : %s", j)
	}
	t.Setenv(strings.ToUpper(edition.Current().ID)+"_PSA_ZAM_TOKEN", "faux")
	if code, out := c("", "ticket", "tester", "--psa", "zam"); code != 3 || !strings.Contains(out, "Authentification refusée") {
		t.Fatalf("auth : %d %s", code, out)
	}
}
