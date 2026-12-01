//go:build !windows

package eventlog

import "github.com/maxb1906/socle/v2/winapi"

type unsupported struct{}

// New renvoie un lecteur qui échoue hors Windows.
func New() Reader { return unsupported{} }

func (unsupported) Read(Query) ([]Event, error)         { return nil, winapi.ErrNotWindows }
func (unsupported) ChannelEnabled(string) (bool, error) { return false, winapi.ErrNotWindows }
func (unsupported) SetChannelEnabled(string, bool) error {
	return winapi.ErrNotWindows
}
