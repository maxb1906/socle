//go:build windows

package winutil

import (
	"errors"
	"syscall"
	"time"

	"github.com/maxb1906/socle/v2/eventlog"
)

// errChannelNotFound : ERROR_EVT_CHANNEL_NOT_FOUND.
const errChannelNotFound = syscall.Errno(15007)

// ErrChannelNotFound signale un journal absent ou désactivé.
var ErrChannelNotFound = errors.New("journal introuvable")

// SystemEvents renvoie la source d'événements Windows : le lecteur commun
// des suites (socle/eventlog, wevtapi), partagé avec Presse et Mire.
func SystemEvents() EventSource { return sysEvents{r: eventlog.New()} }

type sysEvents struct{ r eventlog.Reader }

func (s sysEvents) Query(q EventQuery) ([]Event, error) {
	max := q.Max
	if max <= 0 {
		max = 500
	}
	evs, err := s.r.Read(eventlog.Query{Channel: q.Channel, XPath: q.XPath(time.Now()), Max: max})
	if err != nil {
		if errors.Is(err, errChannelNotFound) {
			return nil, ErrChannelNotFound
		}
		return nil, err
	}
	out := make([]Event, 0, len(evs))
	for _, e := range evs {
		out = append(out, FromEventlog(e))
	}
	return out, nil
}
