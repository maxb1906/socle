// Package psa envoie le résumé d'un dossier d'intervention vers l'outil de
// ticketing (GLPI, Zammad, HaloPSA, Autotask) : création d'un ticket ou ajout
// d'un suivi. Aucune lecture ni synchronisation ; HTTPS obligatoire ; jamais
// d'envoi sans configuration explicite et confirmation (commande « ticket »).
package psa

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Types de connecteurs.
const (
	GLPI     = "glpi"
	Zammad   = "zammad"
	Halo     = "halopsa"
	Autotask = "autotask"
)

// MaxAttachment borne la taille d'une pièce jointe.
const MaxAttachment = 20 << 20

// Attachment est une pièce jointe.
type Attachment struct {
	Name string
	Mime string
	Data []byte
}

// Ticket est le contenu envoyé.
type Ticket struct {
	Title       string
	Body        string
	Attachments []Attachment
}

// Sent est la réponse d'un envoi.
type Sent struct {
	ID  string `json:"id"`            // n° du ticket créé ou complété
	URL string `json:"url,omitempty"` // lien vers le ticket, si connu
}

// Connector est un outil de ticketing.
type Connector interface {
	// Check vérifie l'authentification, sans écriture.
	Check(ctx context.Context) error
	// Create crée un ticket.
	Create(ctx context.Context, t Ticket) (Sent, error)
	// Followup ajoute un suivi au ticket id.
	Followup(ctx context.Context, id string, t Ticket) (Sent, error)
}

// Instance est une instance configurée dans psa.yaml.
type Instance struct {
	Name         string `yaml:"-" json:"name"`
	Type         string `yaml:"type" json:"type"`
	URL          string `yaml:"url" json:"url"`
	Queue        string `yaml:"file,omitempty" json:"file,omitempty"`                   // file/groupe/queue par défaut
	Category     string `yaml:"categorie,omitempty" json:"categorie,omitempty"`         // catégorie (GLPI itilcategories_id, Halo tickettype_id)
	Customer     string `yaml:"client,omitempty" json:"client,omitempty"`               // client par défaut (Zammad customer, Halo client_id, Autotask companyID)
	Priority     string `yaml:"priorite,omitempty" json:"priorite,omitempty"`           // Autotask
	Status       string `yaml:"statut,omitempty" json:"statut,omitempty"`               // Autotask
	CAFile       string `yaml:"ca_file,omitempty" json:"ca_file,omitempty"`             // CA supplémentaire (PEM)
	InsecureHTTP bool   `yaml:"insecure_http,omitempty" json:"insecure_http,omitempty"` // laboratoire uniquement
}

// Secrets nécessaires par type (clés du coffre).
var Secrets = map[string][]string{
	GLPI:     {"app_token", "user_token"},
	Zammad:   {"token"},
	Halo:     {"client_id", "client_secret"},
	Autotask: {"integration_code", "username", "secret"},
}

// Config est le contenu de <console>-data/psa.yaml.
type Config struct {
	Instances map[string]*Instance `yaml:"instances"`
}

// LoadConfig lit psa.yaml (absent : configuration vide).
func LoadConfig(path string) (*Config, error) {
	c := &Config{Instances: map[string]*Instance{}}
	b, err := os.ReadFile(path) //nolint:gosec // G304 : fichier de configuration de la console
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	if c.Instances == nil {
		c.Instances = map[string]*Instance{}
	}
	for n, in := range c.Instances {
		if in == nil {
			return nil, fmt.Errorf("%s : instance %q vide", filepath.Base(path), n)
		}
		in.Name = n
	}
	return c, nil
}

// Names renvoie les noms d'instances triés.
func (c *Config) Names() []string {
	var n []string
	for k := range c.Instances {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// Error est une erreur typée (clé de traduction psa.err.*).
type Error struct {
	Key    string // auth, forbidden, not_found, network, http, config, insecure, too_large
	Detail string
}

func (e *Error) Error() string { return "psa." + e.Key + " : " + e.Detail }

func perr(key, f string, a ...any) error { return &Error{Key: key, Detail: fmt.Sprintf(f, a...)} }

// SecretFunc fournit un secret de l'instance.
type SecretFunc func(key string) (string, error)

// New construit le connecteur d'une instance.
func New(in *Instance, secret SecretFunc) (Connector, error) {
	u, err := url.Parse(strings.TrimRight(in.URL, "/"))
	if err != nil || u.Host == "" {
		return nil, perr("config", "url %q", in.URL)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !in.InsecureHTTP) {
		return nil, perr("insecure", "%s", in.URL)
	}
	keys, ok := Secrets[in.Type]
	if !ok {
		return nil, perr("config", "type %q (glpi, zammad, halopsa, autotask)", in.Type)
	}
	sec := map[string]string{}
	for _, k := range keys {
		v, err := secret(k)
		if err != nil {
			return nil, err
		}
		if v == "" {
			return nil, perr("config", "secret %s manquant (ticket config --psa %s)", k, in.Name)
		}
		sec[k] = v
	}
	hc, err := httpClient(u.Host, in.CAFile)
	if err != nil {
		return nil, err
	}
	b := base{url: u.String(), hc: hc, in: in, sec: sec}
	switch in.Type {
	case GLPI:
		return &glpi{base: b}, nil
	case Zammad:
		return &zammad{base: b}, nil
	case Halo:
		return &halo{base: b}, nil
	default:
		return &autotask{base: b}, nil
	}
}

// httpClient : TLS vérifié (CA facultative), 30 s, aucune redirection.
func httpClient(host, caFile string) (*http.Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	if caFile != "" {
		pem, err := os.ReadFile(caFile) //nolint:gosec // G304 : CA choisie par le technicien
		if err != nil {
			return nil, perr("config", "ca_file : %v", err)
		}
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, perr("config", "ca_file : aucun certificat PEM")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Transport: tr, Timeout: 30 * time.Second,
		CheckRedirect: func(r *http.Request, _ []*http.Request) error {
			return perr("http", "redirection refusée vers %s (hôte attendu %s)", r.URL.Host, host)
		}}, nil
}

type base struct {
	url string
	hc  *http.Client
	in  *Instance
	sec map[string]string
}

// do envoie une requête JSON et décode la réponse dans out.
func (b *base) do(ctx context.Context, method, path string, hdr map[string]string, body, out any) error {
	var rd io.Reader
	ct := "application/json"
	switch v := body.(type) {
	case nil:
	case *multipartBody:
		rd, ct = bytes.NewReader(v.data), v.ctype
	case url.Values:
		rd, ct = strings.NewReader(v.Encode()), "application/x-www-form-urlencoded"
	default:
		var js bytes.Buffer
		enc := json.NewEncoder(&js)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			return err
		}
		rd = &js
	}
	req, err := http.NewRequestWithContext(ctx, method, b.url+path, rd)
	if err != nil {
		return err
	}
	if rd != nil {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "suite-console")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := b.hc.Do(req)
	if err != nil {
		var pe *Error
		if errors.As(err, &pe) {
			return pe
		}
		return perr("network", "%v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		switch resp.StatusCode {
		case 401:
			return perr("auth", "%s", msg)
		case 403:
			return perr("forbidden", "%s", msg)
		case 404:
			return perr("not_found", "%s %s", method, path)
		default:
			return perr("http", "%d %s", resp.StatusCode, msg)
		}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return perr("http", "réponse illisible : %v", err)
		}
	}
	return nil
}

func checkAttachments(t Ticket) error {
	for _, a := range t.Attachments {
		if len(a.Data) > MaxAttachment {
			return perr("too_large", "%s (%d Mo)", a.Name, len(a.Data)>>20)
		}
	}
	return nil
}

// jsonID lit un identifiant JSON (nombre ou chaîne).
func jsonID(v any) string {
	switch x := v.(type) {
	case float64:
		return fmt.Sprintf("%.0f", x)
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
