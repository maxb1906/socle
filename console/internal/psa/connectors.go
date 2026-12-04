package psa

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
)

type multipartBody struct {
	data  []byte
	ctype string
}

// htmlBody : le texte du ticket en HTML simple (GLPI, Halo, Zammad).
func htmlBody(s string) string {
	return "<p>" + strings.ReplaceAll(html.EscapeString(s), "\n", "<br>") + "</p>"
}

// ---- GLPI (API REST historique apirest.php, 9.5 à 11) ----

type glpi struct{ base }

func (g *glpi) session(ctx context.Context) (map[string]string, func(), error) {
	h := map[string]string{"App-Token": g.sec["app_token"], "Authorization": "user_token " + g.sec["user_token"]}
	var r struct {
		SessionToken string `json:"session_token"`
	}
	if err := g.do(ctx, "GET", "/initSession", h, nil, &r); err != nil {
		return nil, nil, err
	}
	sh := map[string]string{"App-Token": g.sec["app_token"], "Session-Token": r.SessionToken}
	return sh, func() { _ = g.do(context.WithoutCancel(ctx), "GET", "/killSession", sh, nil, nil) }, nil
}

func (g *glpi) Check(ctx context.Context) error {
	_, end, err := g.session(ctx)
	if err == nil {
		end()
	}
	return err
}

func (g *glpi) attach(ctx context.Context, h map[string]string, itemtype, id string, t Ticket) error {
	for _, a := range t.Attachments {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		manifest := fmt.Sprintf(`{"input":{"name":%q,"_filename":[%q],"itemtype":%q,"items_id":%s}}`, a.Name, a.Name, itemtype, id)
		_ = w.WriteField("uploadManifest", manifest)
		ph := textproto.MIMEHeader{}
		ph.Set("Content-Disposition", fmt.Sprintf(`form-data; name="filename[0]"; filename=%q`, a.Name))
		ph.Set("Content-Type", a.Mime)
		p, _ := w.CreatePart(ph)
		_, _ = p.Write(a.Data)
		_ = w.Close()
		if err := g.do(ctx, "POST", "/Document", h, &multipartBody{buf.Bytes(), w.FormDataContentType()}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (g *glpi) Create(ctx context.Context, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	h, end, err := g.session(ctx)
	if err != nil {
		return Sent{}, err
	}
	defer end()
	in := map[string]any{"name": t.Title, "content": htmlBody(t.Body), "type": 1}
	if g.in.Category != "" {
		in["itilcategories_id"] = atoiOr(g.in.Category)
	}
	if g.in.Customer != "" {
		in["entities_id"] = atoiOr(g.in.Customer)
	}
	var r struct {
		ID any `json:"id"`
	}
	if err := g.do(ctx, "POST", "/Ticket", h, map[string]any{"input": in}, &r); err != nil {
		return Sent{}, err
	}
	id := jsonID(r.ID)
	s := Sent{ID: id, URL: strings.TrimSuffix(g.url, "/apirest.php") + "/front/ticket.form.php?id=" + id}
	return s, g.attach(ctx, h, "Ticket", id, t)
}

func (g *glpi) Followup(ctx context.Context, id string, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	if _, err := strconv.Atoi(id); err != nil {
		return Sent{}, perr("config", "n° de ticket GLPI numérique attendu : %q", id)
	}
	h, end, err := g.session(ctx)
	if err != nil {
		return Sent{}, err
	}
	defer end()
	in := map[string]any{"itemtype": "Ticket", "items_id": atoiOr(id), "content": htmlBody(t.Title + "\n\n" + t.Body)}
	if err := g.do(ctx, "POST", "/ITILFollowup", h, map[string]any{"input": in}, nil); err != nil {
		return Sent{}, err
	}
	s := Sent{ID: id, URL: strings.TrimSuffix(g.url, "/apirest.php") + "/front/ticket.form.php?id=" + id}
	return s, g.attach(ctx, h, "Ticket", id, t)
}

func atoiOr(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return s
}

// ---- Zammad (/api/v1, jeton d'accès) ----

type zammad struct{ base }

func (z *zammad) hdr() map[string]string {
	return map[string]string{"Authorization": "Token token=" + z.sec["token"]}
}

func (z *zammad) Check(ctx context.Context) error {
	return z.do(ctx, "GET", "/api/v1/users/me", z.hdr(), nil, nil)
}

func (z *zammad) article(t Ticket, id string) map[string]any {
	a := map[string]any{"subject": t.Title, "body": htmlBody(t.Body), "content_type": "text/html", "type": "note", "internal": true}
	if id != "" {
		a["ticket_id"] = atoiOr(id)
	}
	var att []map[string]string
	for _, x := range t.Attachments {
		att = append(att, map[string]string{"filename": x.Name, "mime-type": x.Mime, "data": base64.StdEncoding.EncodeToString(x.Data)})
	}
	if len(att) > 0 {
		a["attachments"] = att
	}
	return a
}

func (z *zammad) Create(ctx context.Context, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	if z.in.Customer == "" || z.in.Queue == "" {
		return Sent{}, perr("config", "Zammad : « client » (customer) et « file » (group) requis pour créer un ticket")
	}
	body := map[string]any{"title": t.Title, "group": z.in.Queue, "customer": z.in.Customer, "article": z.article(t, "")}
	var r struct {
		ID     any `json:"id"`
		Number any `json:"number"`
	}
	if err := z.do(ctx, "POST", "/api/v1/tickets", z.hdr(), body, &r); err != nil {
		return Sent{}, err
	}
	id := jsonID(r.ID)
	return Sent{ID: firstNonEmpty(jsonID(r.Number), id), URL: z.url + "/#ticket/zoom/" + id}, nil
}

func (z *zammad) Followup(ctx context.Context, id string, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	if err := z.do(ctx, "POST", "/api/v1/ticket_articles", z.hdr(), z.article(t, id), nil); err != nil {
		return Sent{}, err
	}
	return Sent{ID: id, URL: z.url + "/#ticket/zoom/" + id}, nil
}

// ---- HaloPSA (OAuth2 client credentials) ----

type halo struct{ base }

func (h *halo) token(ctx context.Context) (map[string]string, error) {
	f := url.Values{"grant_type": {"client_credentials"}, "client_id": {h.sec["client_id"]}, "client_secret": {h.sec["client_secret"]}, "scope": {"all"}}
	var r struct {
		AccessToken string `json:"access_token"`
	}
	if err := h.do(ctx, "POST", "/auth/token", nil, f, &r); err != nil {
		return nil, err
	}
	if r.AccessToken == "" {
		return nil, perr("auth", "jeton absent")
	}
	return map[string]string{"Authorization": "Bearer " + r.AccessToken}, nil
}

func (h *halo) Check(ctx context.Context) error {
	_, err := h.token(ctx)
	return err
}

func (h *halo) attach(ctx context.Context, hdr map[string]string, id string, t Ticket) error {
	var docs []map[string]any
	for _, a := range t.Attachments {
		docs = append(docs, map[string]any{"ticket_id": atoiOr(id), "filename": a.Name, "data_base64": base64.StdEncoding.EncodeToString(a.Data)})
	}
	if len(docs) == 0 {
		return nil
	}
	return h.do(ctx, "POST", "/api/Attachment", hdr, docs, nil)
}

func (h *halo) Create(ctx context.Context, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	hdr, err := h.token(ctx)
	if err != nil {
		return Sent{}, err
	}
	tk := map[string]any{"summary": t.Title, "details_html": htmlBody(t.Body)}
	if h.in.Customer != "" {
		tk["client_id"] = atoiOr(h.in.Customer)
	}
	if h.in.Category != "" {
		tk["tickettype_id"] = atoiOr(h.in.Category)
	}
	if h.in.Queue != "" {
		tk["team"] = h.in.Queue
	}
	var r []struct {
		ID any `json:"id"`
	}
	if err := h.do(ctx, "POST", "/api/Tickets", hdr, []any{tk}, &r); err != nil {
		return Sent{}, err
	}
	if len(r) == 0 {
		return Sent{}, perr("http", "réponse sans ticket")
	}
	id := jsonID(r[0].ID)
	return Sent{ID: id, URL: h.url + "/ticket?id=" + id}, h.attach(ctx, hdr, id, t)
}

func (h *halo) Followup(ctx context.Context, id string, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	hdr, err := h.token(ctx)
	if err != nil {
		return Sent{}, err
	}
	act := map[string]any{"ticket_id": atoiOr(id), "outcome": "Note", "note_html": htmlBody(t.Title + "\n\n" + t.Body), "hiddenfromuser": true}
	if err := h.do(ctx, "POST", "/api/Actions", hdr, []any{act}, nil); err != nil {
		return Sent{}, err
	}
	return Sent{ID: id, URL: h.url + "/ticket?id=" + id}, h.attach(ctx, hdr, id, t)
}

// ---- Autotask (REST ATServicesRest/V1.0) ----

type autotask struct{ base }

func (a *autotask) hdr() map[string]string {
	return map[string]string{"ApiIntegrationcode": a.sec["integration_code"], "UserName": a.sec["username"], "Secret": a.sec["secret"]}
}

func (a *autotask) Check(ctx context.Context) error {
	return a.do(ctx, "GET", "/ATServicesRest/V1.0/Version", a.hdr(), nil, nil)
}

func (a *autotask) attach(ctx context.Context, id string, t Ticket) error {
	for _, x := range t.Attachments {
		body := map[string]any{"title": x.Name, "fullPath": x.Name, "attachmentType": "FILE_ATTACHMENT", "publish": 1, "data": base64.StdEncoding.EncodeToString(x.Data)}
		if err := a.do(ctx, "POST", "/ATServicesRest/V1.0/Tickets/"+url.PathEscape(id)+"/Attachments", a.hdr(), body, nil); err != nil {
			return err
		}
	}
	return nil
}

func (a *autotask) Create(ctx context.Context, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	if a.in.Customer == "" || a.in.Queue == "" {
		return Sent{}, perr("config", "Autotask : « client » (companyID) et « file » (queueID) requis pour créer un ticket")
	}
	body := map[string]any{"title": t.Title, "description": t.Body, "companyID": atoiOr(a.in.Customer), "queueID": atoiOr(a.in.Queue),
		"status": atoiOr(firstNonEmpty(a.in.Status, "1")), "priority": atoiOr(firstNonEmpty(a.in.Priority, "2"))}
	var r struct {
		ItemID any `json:"itemId"`
	}
	if err := a.do(ctx, "POST", "/ATServicesRest/V1.0/Tickets", a.hdr(), body, &r); err != nil {
		return Sent{}, err
	}
	id := jsonID(r.ItemID)
	return Sent{ID: id}, a.attach(ctx, id, t)
}

func (a *autotask) Followup(ctx context.Context, id string, t Ticket) (Sent, error) {
	if err := checkAttachments(t); err != nil {
		return Sent{}, err
	}
	body := map[string]any{"title": t.Title, "description": t.Body, "noteType": 1, "publish": 1}
	if err := a.do(ctx, "POST", "/ATServicesRest/V1.0/Tickets/"+url.PathEscape(id)+"/Notes", a.hdr(), body, nil); err != nil {
		return Sent{}, err
	}
	return Sent{ID: id}, a.attach(ctx, id, t)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
