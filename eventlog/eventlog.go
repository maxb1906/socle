// Package eventlog lit les journaux d'événements Windows (canaux ou fichiers
// .evtx) via wevtapi.dll, sans cgo. Le décodage XML des événements est pur
// Go et testé sous Linux. Partagé par Presse (PrintService), Mire (TDR) et
// Loupe (Établi).
package eventlog

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Event est un événement décodé.
type Event struct {
	Provider  string            `json:"provider"`
	EventID   int               `json:"event_id"`
	Level     int               `json:"level"`
	Time      time.Time         `json:"time"`
	Computer  string            `json:"computer,omitempty"`
	Channel   string            `json:"channel"`
	RecordID  uint64            `json:"record_id"`
	Data      map[string]string `json:"data,omitempty"`   // EventData nommées
	Values    []string          `json:"values,omitempty"` // EventData/UserData dans l'ordre
	Message   string            `json:"message,omitempty"`
	UserID    string            `json:"user_id,omitempty"`
	ProcessID int               `json:"process_id,omitempty"`
}

// LevelName renvoie le libellé du niveau (1 critique … 5 détaillé).
func (e Event) LevelName() string {
	switch e.Level {
	case 1:
		return "critical"
	case 2:
		return "error"
	case 3:
		return "warning"
	case 0, 4:
		return "information"
	case 5:
		return "verbose"
	}
	return strconv.Itoa(e.Level)
}

// Query décrit une requête.
type Query struct {
	Channel string    // canal, ex. "Microsoft-Windows-PrintService/Operational"
	File    string    // ou fichier .evtx (prioritaire si non vide)
	XPath   string    // filtre XPath ("*" par défaut)
	Max     int       // nombre maximal d'événements (défaut 500)
	Oldest  bool      // ordre chronologique (défaut : plus récents d'abord)
	Since   time.Time // filtre complémentaire côté Go
}

// Reader lit des événements.
type Reader interface {
	Read(q Query) ([]Event, error)
	// ChannelEnabled indique si un canal est activé (ex. PrintService/Operational).
	ChannelEnabled(channel string) (bool, error)
	// SetChannelEnabled active/désactive un canal (droits administrateur).
	SetChannelEnabled(channel string, enabled bool) error
}

// BuildXPath construit un filtre sur fournisseur, identifiants et ancienneté.
func BuildXPath(provider string, ids []int, since time.Duration) string {
	var conds []string
	if provider != "" {
		conds = append(conds, fmt.Sprintf("Provider[@Name='%s']", strings.ReplaceAll(provider, "'", "")))
	}
	if len(ids) > 0 {
		var o []string
		for _, id := range ids {
			o = append(o, fmt.Sprintf("EventID=%d", id))
		}
		conds = append(conds, "("+strings.Join(o, " or ")+")")
	}
	if since > 0 {
		conds = append(conds, fmt.Sprintf("TimeCreated[timediff(@SystemTime) <= %d]", since.Milliseconds()))
	}
	if len(conds) == 0 {
		return "*"
	}
	return "*[System[" + strings.Join(conds, " and ") + "]]"
}

type xmlEvent struct {
	System struct {
		Provider struct {
			Name string `xml:"Name,attr"`
		} `xml:"Provider"`
		EventID     string `xml:"EventID"`
		Level       int    `xml:"Level"`
		TimeCreated struct {
			SystemTime string `xml:"SystemTime,attr"`
		} `xml:"TimeCreated"`
		EventRecordID uint64 `xml:"EventRecordID"`
		Execution     struct {
			ProcessID int `xml:"ProcessID,attr"`
		} `xml:"Execution"`
		Channel  string `xml:"Channel"`
		Computer string `xml:"Computer"`
		Security struct {
			UserID string `xml:"UserID,attr"`
		} `xml:"Security"`
	} `xml:"System"`
	EventData struct {
		Data []struct {
			Name  string `xml:"Name,attr"`
			Value string `xml:",chardata"`
		} `xml:"Data"`
		Binary string `xml:"Binary"`
	} `xml:"EventData"`
	UserData struct {
		Inner []byte `xml:",innerxml"`
	} `xml:"UserData"`
	RenderingInfo struct {
		Message string `xml:"Message"`
	} `xml:"RenderingInfo"`
}

// ParseXML décode le XML d'un événement (format EvtRenderEventXml).
func ParseXML(b []byte) (Event, error) {
	var x xmlEvent
	if err := xml.Unmarshal(b, &x); err != nil {
		return Event{}, err
	}
	e := Event{Provider: x.System.Provider.Name, Level: x.System.Level, Channel: x.System.Channel,
		Computer: x.System.Computer, RecordID: x.System.EventRecordID, UserID: x.System.Security.UserID,
		ProcessID: x.System.Execution.ProcessID, Message: strings.TrimSpace(x.RenderingInfo.Message)}
	e.EventID, _ = strconv.Atoi(strings.TrimSpace(x.System.EventID))
	if t, err := time.Parse(time.RFC3339Nano, x.System.TimeCreated.SystemTime); err == nil {
		e.Time = t
	}
	unnamed := 0
	for _, d := range x.EventData.Data {
		v := strings.TrimSpace(d.Value)
		e.Values = append(e.Values, v)
		name := d.Name
		if name == "" {
			// Champ sans nom : param1, param2… (forme attendue par Loupe).
			unnamed++
			name = "param" + strconv.Itoa(unnamed)
		}
		if e.Data == nil {
			e.Data = map[string]string{}
		}
		e.Data[name] = v
	}
	if x.EventData.Binary != "" {
		if e.Data == nil {
			e.Data = map[string]string{}
		}
		e.Data["Binary"] = x.EventData.Binary
	}
	if len(x.UserData.Inner) > 0 {
		parseUserData(x.UserData.Inner, &e)
	}
	return e, nil
}

// parseUserData aplatit les feuilles de UserData (ex. PrintService 307 :
// Param1…Param8) dans Data et Values.
func parseUserData(inner []byte, e *Event) {
	d := xml.NewDecoder(strings.NewReader(string(inner)))
	var stack []string
	var text strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			text.Reset()
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			if len(stack) >= 2 { // feuille sous l'élément racine
				v := strings.TrimSpace(text.String())
				if e.Data == nil {
					e.Data = map[string]string{}
				}
				if _, exists := e.Data[t.Name.Local]; !exists && v != "" {
					e.Data[t.Name.Local] = v
					e.Values = append(e.Values, v)
				}
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			text.Reset()
		}
	}
}

// Filter applique Since côté Go et limite le nombre d'événements.
func Filter(evs []Event, q Query) []Event {
	out := evs[:0]
	for _, e := range evs {
		if !q.Since.IsZero() && e.Time.Before(q.Since) {
			continue
		}
		out = append(out, e)
		if q.Max > 0 && len(out) >= q.Max {
			break
		}
	}
	return out
}

// Fake est un lecteur factice pour les tests.
type Fake struct {
	Events   map[string][]Event // par canal
	Enabled  map[string]bool
	SetCalls []string
}

// Read implémente Reader.
func (f *Fake) Read(q Query) ([]Event, error) {
	return Filter(append([]Event(nil), f.Events[q.Channel]...), q), nil
}

// ChannelEnabled implémente Reader.
func (f *Fake) ChannelEnabled(c string) (bool, error) { return f.Enabled[c], nil }

// SetChannelEnabled implémente Reader.
func (f *Fake) SetChannelEnabled(c string, en bool) error {
	if f.Enabled == nil {
		f.Enabled = map[string]bool{}
	}
	f.Enabled[c] = en
	f.SetCalls = append(f.SetCalls, fmt.Sprintf("%s=%v", c, en))
	return nil
}
