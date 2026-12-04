package psa

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

type rec struct {
	mu    sync.Mutex
	calls []string
}

func (r *rec) add(s string) { r.mu.Lock(); r.calls = append(r.calls, s); r.mu.Unlock() }

func server(t *testing.T, h func(w http.ResponseWriter, r *http.Request, body string)) (*httptest.Server, *rec) {
	rc := &rec{}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		rc.add(r.Method + " " + r.URL.Path)
		h(w, r, string(b))
	}))
	t.Cleanup(s.Close)
	return s, rc
}

func conn(t *testing.T, s *httptest.Server, in *Instance, sec map[string]string) Connector {
	in.URL = s.URL + in.URL
	c, err := New(in, func(k string) (string, error) { return sec[k], nil })
	if err != nil {
		t.Fatal(err)
	}
	// Faire confiance au certificat du faux serveur.
	switch x := c.(type) {
	case *glpi:
		x.hc.Transport = s.Client().Transport
	case *zammad:
		x.hc.Transport = s.Client().Transport
	case *halo:
		x.hc.Transport = s.Client().Transport
	case *autotask:
		x.hc.Transport = s.Client().Transport
	}
	return c
}

var tk = Ticket{Title: "Bilan poste PC-01", Body: "3 constats <critiques>\nligne 2", Attachments: []Attachment{{Name: "synthese.pdf", Mime: "application/pdf", Data: []byte("%PDF-1.7")}}}

func TestGLPI(t *testing.T) {
	s, rc := server(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch r.URL.Path {
		case "/apirest.php/initSession":
			if r.Header.Get("Authorization") != "user_token U" || r.Header.Get("App-Token") != "A" {
				w.WriteHeader(401)
				return
			}
			_, _ = io.WriteString(w, `{"session_token":"S"}`)
		case "/apirest.php/Ticket":
			if r.Header.Get("Session-Token") != "S" || !strings.Contains(body, `&lt;critiques&gt;<br>ligne 2`) || !strings.Contains(body, `"itilcategories_id":12`) {
				t.Errorf("ticket : %s", body)
			}
			_, _ = io.WriteString(w, `{"id":4321,"message":""}`)
		case "/apirest.php/ITILFollowup":
			if !strings.Contains(body, `"items_id":77`) {
				t.Errorf("suivi : %s", body)
			}
			_, _ = io.WriteString(w, `{"id":1}`)
		case "/apirest.php/Document":
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") || !strings.Contains(body, `"items_id":`) || !strings.Contains(body, "%PDF-1.7") {
				t.Errorf("document : %s", body)
			}
		}
	})
	c := conn(t, s, &Instance{Type: GLPI, URL: "/apirest.php", Category: "12"}, map[string]string{"app_token": "A", "user_token": "U"})
	ctx := context.Background()
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	sent, err := c.Create(ctx, tk)
	if err != nil || sent.ID != "4321" || !strings.HasSuffix(sent.URL, "/front/ticket.form.php?id=4321") {
		t.Fatalf("create : %+v %v", sent, err)
	}
	if _, err := c.Followup(ctx, "77", tk); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Followup(ctx, "T-77", tk); err == nil {
		t.Error("n° non numérique accepté")
	}
	want := "GET /apirest.php/initSession,GET /apirest.php/killSession,GET /apirest.php/initSession,POST /apirest.php/Ticket,POST /apirest.php/Document,GET /apirest.php/killSession,GET /apirest.php/initSession,POST /apirest.php/ITILFollowup,POST /apirest.php/Document,GET /apirest.php/killSession"
	if got := strings.Join(rc.calls, ","); got != want {
		t.Errorf("appels :\n%s\n%s", got, want)
	}
	bad := conn(t, s, &Instance{Type: GLPI, URL: "/apirest.php"}, map[string]string{"app_token": "A", "user_token": "faux"})
	var pe *Error
	if err := bad.Check(ctx); !errors.As(err, &pe) || pe.Key != "auth" {
		t.Errorf("auth : %v", err)
	}
}

func TestZammad(t *testing.T) {
	s, _ := server(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.Header.Get("Authorization") != "Token token=Z" {
			w.WriteHeader(401)
			return
		}
		var m map[string]any
		_ = json.Unmarshal([]byte(body), &m)
		switch r.URL.Path {
		case "/api/v1/users/me":
			_, _ = io.WriteString(w, `{"id":1}`)
		case "/api/v1/tickets":
			art, _ := m["article"].(map[string]any)
			if m["group"] != "Support" || art == nil || art["attachments"] == nil {
				t.Errorf("ticket : %s", body)
			}
			_, _ = io.WriteString(w, `{"id":9,"number":"31009"}`)
		case "/api/v1/ticket_articles":
			if m["ticket_id"] != float64(9) || m["internal"] != true {
				t.Errorf("article : %s", body)
			}
			_, _ = io.WriteString(w, `{"id":50}`)
		}
	})
	c := conn(t, s, &Instance{Type: Zammad, Queue: "Support", Customer: "it@client.be"}, map[string]string{"token": "Z"})
	ctx := context.Background()
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if sent, err := c.Create(ctx, tk); err != nil || sent.ID != "31009" || !strings.HasSuffix(sent.URL, "#ticket/zoom/9") {
		t.Fatalf("%+v %v", sent, err)
	}
	if _, err := c.Followup(ctx, "9", tk); err != nil {
		t.Fatal(err)
	}
	nocust := conn(t, s, &Instance{Type: Zammad}, map[string]string{"token": "Z"})
	if _, err := nocust.Create(ctx, tk); err == nil {
		t.Error("création sans client acceptée")
	}
}

func TestHalo(t *testing.T) {
	s, rc := server(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch r.URL.Path {
		case "/auth/token":
			if !strings.Contains(body, "client_secret=CS") || !strings.Contains(body, "grant_type=client_credentials") {
				w.WriteHeader(401)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"T"}`)
		default:
			if r.Header.Get("Authorization") != "Bearer T" {
				w.WriteHeader(401)
				return
			}
			if r.URL.Path == "/api/Tickets" {
				if !strings.HasPrefix(body, "[") || !strings.Contains(body, `"client_id":5`) {
					t.Errorf("ticket : %s", body)
				}
				_, _ = io.WriteString(w, `[{"id":1200}]`)
			}
			if r.URL.Path == "/api/Actions" && !strings.Contains(body, `"ticket_id":1200`) {
				t.Errorf("action : %s", body)
			}
		}
	})
	c := conn(t, s, &Instance{Type: Halo, Customer: "5"}, map[string]string{"client_id": "C", "client_secret": "CS"})
	ctx := context.Background()
	if sent, err := c.Create(ctx, tk); err != nil || sent.ID != "1200" {
		t.Fatalf("%+v %v", sent, err)
	}
	if _, err := c.Followup(ctx, "1200", Ticket{Title: "x", Body: "y"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rc.calls, ","); got != "POST /auth/token,POST /api/Tickets,POST /api/Attachment,POST /auth/token,POST /api/Actions" {
		t.Errorf("appels : %s", got)
	}
}

func TestAutotask(t *testing.T) {
	s, rc := server(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.Header.Get("Secret") != "S" || r.Header.Get("ApiIntegrationcode") != "I" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/ATServicesRest/V1.0/Tickets":
			if !strings.Contains(body, `"queueID":29683`) || !strings.Contains(body, `"companyID":0`) {
				t.Errorf("ticket : %s", body)
			}
			_, _ = io.WriteString(w, `{"itemId":555}`)
		case "/ATServicesRest/V1.0/Tickets/555/Notes":
			_, _ = io.WriteString(w, `{"itemId":1}`)
		case "/ATServicesRest/V1.0/Tickets/404/Notes":
			w.WriteHeader(404)
		}
	})
	c := conn(t, s, &Instance{Type: Autotask, Customer: "0", Queue: "29683"}, map[string]string{"integration_code": "I", "username": "u@x", "secret": "S"})
	ctx := context.Background()
	if sent, err := c.Create(ctx, tk); err != nil || sent.ID != "555" {
		t.Fatalf("%+v %v", sent, err)
	}
	if _, err := c.Followup(ctx, "555", Ticket{Title: "x"}); err != nil {
		t.Fatal(err)
	}
	var pe *Error
	if _, err := c.Followup(ctx, "404", Ticket{Title: "x"}); !errors.As(err, &pe) || pe.Key != "not_found" {
		t.Errorf("404 : %v", err)
	}
	if !strings.Contains(strings.Join(rc.calls, ","), "POST /ATServicesRest/V1.0/Tickets/555/Attachments") {
		t.Errorf("pièce jointe : %v", rc.calls)
	}
}

func TestNewRules(t *testing.T) {
	sec := func(string) (string, error) { return "x", nil }
	var pe *Error
	if _, err := New(&Instance{Type: GLPI, URL: "http://glpi.local/apirest.php"}, sec); !errors.As(err, &pe) || pe.Key != "insecure" {
		t.Errorf("http accepté : %v", err)
	}
	if _, err := New(&Instance{Type: GLPI, URL: "http://glpi.local/apirest.php", InsecureHTTP: true}, sec); err != nil {
		t.Errorf("insecure_http : %v", err)
	}
	if _, err := New(&Instance{Type: "connectwise", URL: "https://x"}, sec); err == nil {
		t.Error("type inconnu accepté")
	}
	if _, err := New(&Instance{Type: Zammad, URL: "https://x"}, func(string) (string, error) { return "", nil }); err == nil {
		t.Error("secret manquant accepté")
	}
	big := Ticket{Attachments: []Attachment{{Name: "a", Data: make([]byte, MaxAttachment+1)}}}
	if err := checkAttachments(big); !errors.As(err, &pe) || pe.Key != "too_large" {
		t.Errorf("taille : %v", err)
	}
	// Redirection vers un autre hôte refusée.
	s, _ := server(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		http.Redirect(w, r, "https://ailleurs.example/", http.StatusFound)
	})
	c := conn(t, s, &Instance{Type: Zammad}, map[string]string{"token": "Z"})
	if err := c.Check(context.Background()); !errors.As(err, &pe) || pe.Key != "http" || !strings.Contains(pe.Detail, "redirection") {
		t.Errorf("redirection : %v", err)
	}
}

func TestLoadConfig(t *testing.T) {
	p := t.TempDir() + "/psa.yaml"
	c, err := LoadConfig(p)
	if err != nil || len(c.Instances) != 0 {
		t.Fatal(c, err)
	}
	_ = writeFile(p, "instances:\n  glpi-commune:\n    type: glpi\n    url: https://glpi.commune.be/apirest.php\n    categorie: \"12\"\n")
	c, err = LoadConfig(p)
	if err != nil || c.Instances["glpi-commune"].Name != "glpi-commune" || c.Instances["glpi-commune"].Category != "12" {
		t.Fatalf("%+v %v", c, err)
	}
}

func writeFile(p, s string) error { return os.WriteFile(p, []byte(s), 0o600) }
