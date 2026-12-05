package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/maxb1906/socle/v2/buildinfo"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
	"github.com/maxb1906/socle/v2/winapi"
)

// Bridge distribue les appels du frontend (api.call(méthode, args)) vers les
// méthodes de l'outil et les méthodes intégrées. Il est partagé par les
// runners Wails et WebView2 nu.
type Bridge struct {
	Tool    *Tool
	Host    Host
	Emit    func(event string, data any)
	Journal *safety.Journal

	mu      sync.Mutex
	lang    string
	pending map[string]chan bool
	seq     atomic.Int64
	baseCtx context.Context
}

// NewBridge crée le pont.
func NewBridge(t *Tool, host Host, emit func(string, any)) *Bridge {
	if t.Suite == "" {
		t.Suite = "casse"
	}
	if emit == nil {
		emit = func(string, any) {}
	}
	return &Bridge{Tool: t, Host: host, Emit: emit, lang: i18n.Detect(),
		pending: map[string]chan bool{}, Journal: safety.OpenJournal("", t.Suite, t.ID),
		baseCtx: context.Background()}
}

// Close ferme le journal de session (à appeler à la fermeture de la fenêtre ;
// sous Windows un fichier ouvert ne peut être ni supprimé ni déplacé).
func (b *Bridge) Close() error { return b.Journal.Close() }

// SetBaseContext fixe le contexte parent des appels (annulé à la fermeture).
func (b *Bridge) SetBaseContext(ctx context.Context) { b.baseCtx = ctx }

// Lang renvoie la langue courante.
func (b *Bridge) Lang() string { b.mu.Lock(); defer b.mu.Unlock(); return b.lang }

// Context crée un contexte d'appel GUI.
func (b *Bridge) Context(ctx context.Context) *Context {
	if ctx == nil {
		ctx = b.baseCtx
	}
	c := &Context{Context: ctx, L: i18n.For(b.Lang()), Tool: b.Tool, Journal: b.Journal,
		Emit: b.Emit, Host: b.Host, Out: io.Discard}
	c.Confirm = safety.ConfirmFunc(b.confirm)
	return c
}

func (b *Bridge) confirm(ctx context.Context, s safety.Summary) (bool, error) {
	id := strconv.FormatInt(b.seq.Add(1), 10)
	ch := make(chan bool, 1)
	b.mu.Lock()
	b.pending[id] = ch
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.pending, id); b.mu.Unlock() }()
	b.Emit("safety:confirm", map[string]any{"id": id, "summary": s})
	select {
	case ok := <-ch:
		return ok, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// CallJSON est la forme sérialisée utilisée par les runners : arguments et
// résultat en JSON.
func (b *Bridge) CallJSON(ctx context.Context, method, args string) (string, error) {
	if strings.TrimSpace(args) == "" {
		args = "null"
	}
	res, err := b.Call(ctx, method, json.RawMessage(args))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(res); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// Call exécute une méthode.
func (b *Bridge) Call(ctx context.Context, method string, args json.RawMessage) (res any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("erreur interne (%s) : %v", method, p)
		}
	}()
	c := b.Context(ctx)
	if m, ok := builtins[method]; ok {
		return m(b, c, args)
	}
	if m, ok := b.Tool.Methods[method]; ok {
		return m(c, args)
	}
	return nil, fmt.Errorf("méthode inconnue : %s", method)
}

// Decode décode les arguments JSON d'une méthode (null accepté).
func Decode(args json.RawMessage, v any) error {
	if len(args) == 0 || string(args) == "null" {
		return nil
	}
	return json.Unmarshal(args, v)
}

type builtin func(b *Bridge, c *Context, args json.RawMessage) (any, error)

var builtins = map[string]builtin{
	"app.info": func(b *Bridge, c *Context, _ json.RawMessage) (any, error) {
		bi := buildinfo.Get()
		si := winapi.System()
		return map[string]any{
			"tool": b.Tool.ID, "suite": b.Tool.Suite, "title": c.T(b.Tool.TitleKey),
			"build": bi, "lang": c.L.Lang, "langs": i18n.Default.Languages(), "offline": b.Tool.Offline,
			"system": si, "messages": i18n.Default.Messages(c.L.Lang), "journal": b.Journal.Path(),
		}, nil
	},
	"app.setLang": func(b *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var a struct{ Lang string }
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		l := i18n.Normalize(a.Lang)
		if l != "" {
			l = i18n.Available(l)
		}
		if l == "" {
			return nil, fmt.Errorf("langue non prise en charge : %s", a.Lang)
		}
		b.mu.Lock()
		b.lang = l
		b.mu.Unlock()
		return map[string]any{"lang": l, "messages": i18n.Default.Messages(l), "title": i18n.For(l).T(b.Tool.TitleKey)}, nil
	},
	"safety.answer": func(b *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var a struct {
			ID string `json:"id"`
			OK bool   `json:"ok"`
		}
		if err := Decode(args, &a); err != nil {
			return nil, err
		}
		b.mu.Lock()
		ch := b.pending[a.ID]
		b.mu.Unlock()
		if ch == nil {
			return nil, errors.New("aucune confirmation en attente")
		}
		ch <- a.OK
		return true, nil
	},
	"journal.entries": func(b *Bridge, _ *Context, _ json.RawMessage) (any, error) {
		return b.Journal.Entries(), nil
	},
	"report.ticket": func(_ *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var r report.Report
		if err := json.Unmarshal(args, &r); err != nil {
			return nil, err
		}
		return r.Ticket(10), nil
	},
	"report.save": func(b *Bridge, c *Context, args json.RawMessage) (any, error) {
		var a struct {
			Report report.Report `json:"report"`
			Format string        `json:"format"`
			Path   string        `json:"path"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
		ext := map[string]string{"json": ".json", "html": ".html", "ticket": ".txt"}[a.Format]
		if ext == "" {
			return nil, fmt.Errorf("format inconnu : %s", a.Format)
		}
		p := a.Path
		if p == "" {
			if b.Host == nil {
				return nil, errors.New("aucun dialogue disponible")
			}
			name := fmt.Sprintf("%s-%s-%s%s", b.Tool.ID, a.Report.Host.Name, a.Report.StartedAt.Local().Format("20060102-1504"), ext)
			var err error
			p, err = b.Host.SaveFile(c.T("app.export"), name, []FileFilter{{Name: strings.ToUpper(a.Format), Pattern: "*" + ext}})
			if err != nil || p == "" {
				return nil, err
			}
		}
		var err error
		switch a.Format {
		case "json":
			err = a.Report.SaveFiles(p, "", "")
		case "html":
			err = a.Report.SaveFiles("", p, "")
		default:
			err = a.Report.SaveFiles("", "", p)
		}
		if err != nil {
			return nil, err
		}
		return p, nil
	},
	"dialog.open": func(b *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var a struct {
			Title    string       `json:"title"`
			Filters  []FileFilter `json:"filters"`
			Multiple bool         `json:"multiple"`
		}
		if err := Decode(args, &a); err != nil || b.Host == nil {
			return nil, err
		}
		return b.Host.OpenFiles(a.Title, a.Filters, a.Multiple)
	},
	"dialog.save": func(b *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var a struct {
			Title   string       `json:"title"`
			Name    string       `json:"name"`
			Filters []FileFilter `json:"filters"`
		}
		if err := Decode(args, &a); err != nil || b.Host == nil {
			return nil, err
		}
		return b.Host.SaveFile(a.Title, a.Name, a.Filters)
	},
	"dialog.folder": func(b *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var a struct {
			Title string `json:"title"`
		}
		if err := Decode(args, &a); err != nil || b.Host == nil {
			return nil, err
		}
		return b.Host.PickFolder(a.Title)
	},
	"shell.open": func(b *Bridge, _ *Context, args json.RawMessage) (any, error) {
		var a struct {
			Path string `json:"path"`
		}
		if err := Decode(args, &a); err != nil || b.Host == nil {
			return nil, err
		}
		if _, err := os.Stat(a.Path); err != nil {
			return nil, err
		}
		return nil, b.Host.OpenPath(a.Path)
	},
}
