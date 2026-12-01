//go:build !windows

package winutil

import "errors"

// ErrChannelNotFound signale un journal absent ou désactivé.
var ErrChannelNotFound = errors.New("journal introuvable")

// SystemEvents renvoie, hors Windows, une source qui refuse toute requête.
func SystemEvents() EventSource { return noEvents{} }

type noEvents struct{}

func (noEvents) Query(EventQuery) ([]Event, error) { return nil, ErrNotWindows }
