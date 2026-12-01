package winutil

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/eventlog"
)

// Event est un événement de journal Windows, réduit à ce dont les outils ont
// besoin. Data contient les champs EventData/UserData par nom ; les champs
// sans nom sont nommés param1, param2…
type Event struct {
	Channel  string            `json:"channel"`
	Provider string            `json:"provider"`
	ID       int               `json:"id"`
	Level    int               `json:"level"`
	Time     time.Time         `json:"time"`
	Computer string            `json:"computer,omitempty"`
	Data     map[string]string `json:"data,omitempty"`
}

// Int lit un champ numérique (0 si absent ou invalide). Accepte 0x… .
func (e Event) Int(name string) int64 {
	s := strings.TrimSpace(e.Data[name])
	if s == "" {
		return 0
	}
	if strings.HasPrefix(strings.ToLower(s), "0x") {
		n, _ := strconv.ParseUint(s[2:], 16, 64)
		return int64(n)
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		f, _ := strconv.ParseFloat(s, 64)
		return int64(f)
	}
	return n
}

// EventQuery décrit une requête sur un journal.
type EventQuery struct {
	Channel   string
	Providers []string
	IDs       []int
	Since     time.Time // zéro = pas de limite
	Max       int       // 0 = 500
}

// EventSource interroge les journaux d'événements. Les événements sont
// renvoyés du plus récent au plus ancien.
type EventSource interface {
	Query(q EventQuery) ([]Event, error)
}

// XPath construit le filtre XPath d'une requête EvtQuery.
func (q EventQuery) XPath(now time.Time) string {
	var conds []string
	if len(q.Providers) > 0 {
		var ps []string
		for _, p := range q.Providers {
			ps = append(ps, fmt.Sprintf("@Name='%s'", strings.ReplaceAll(p, "'", "")))
		}
		conds = append(conds, "Provider["+strings.Join(ps, " or ")+"]")
	}
	if len(q.IDs) > 0 {
		var ids []string
		for _, id := range q.IDs {
			ids = append(ids, fmt.Sprintf("EventID=%d", id))
		}
		conds = append(conds, "("+strings.Join(ids, " or ")+")")
	}
	if !q.Since.IsZero() {
		ms := now.Sub(q.Since).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		conds = append(conds, fmt.Sprintf("TimeCreated[timediff(@SystemTime) <= %d]", ms))
	}
	if len(conds) == 0 {
		return "*"
	}
	return "*[System[" + strings.Join(conds, " and ") + "]]"
}

// FromEventlog convertit un événement du lecteur commun (socle/eventlog).
func FromEventlog(e eventlog.Event) Event {
	ev := Event{Channel: e.Channel, Provider: e.Provider, ID: e.EventID, Level: e.Level, Time: e.Time, Computer: e.Computer, Data: map[string]string{}}
	for k, v := range e.Data {
		ev.Data[k] = v
	}
	return ev
}

// ParseEventXML analyse le XML rendu par EvtRender (EvtRenderEventXml), avec
// l'analyseur commun des suites (socle/eventlog).
func ParseEventXML(data []byte) (Event, error) {
	e, err := eventlog.ParseXML(data)
	if err != nil {
		return Event{}, err
	}
	return FromEventlog(e), nil
}

// FakeEvents est une source d'événements en mémoire pour les tests.
type FakeEvents struct {
	Events []Event
	Err    map[string]error // erreur par canal
}

// Query filtre les événements comme le ferait EvtQuery.
func (f *FakeEvents) Query(q EventQuery) ([]Event, error) {
	if err := f.Err[q.Channel]; err != nil {
		return nil, err
	}
	var out []Event
	for _, e := range f.Events {
		if e.Channel != q.Channel {
			continue
		}
		if len(q.IDs) > 0 && !containsInt(q.IDs, e.ID) {
			continue
		}
		if len(q.Providers) > 0 && !containsFold(q.Providers, e.Provider) {
			continue
		}
		if !q.Since.IsZero() && e.Time.Before(q.Since) {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	max := q.Max
	if max <= 0 {
		max = 500
	}
	if len(out) > max {
		out = out[:max]
	}
	return out, nil
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func containsFold(s []string, v string) bool {
	for _, x := range s {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}
