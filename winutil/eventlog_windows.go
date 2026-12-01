//go:build windows

package winutil

import (
	"errors"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modwevtapi    = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtQuery  = modwevtapi.NewProc("EvtQuery")
	procEvtNext   = modwevtapi.NewProc("EvtNext")
	procEvtRender = modwevtapi.NewProc("EvtRender")
	procEvtClose  = modwevtapi.NewProc("EvtClose")
)

const (
	evtQueryChannelPath      = 0x1
	evtQueryReverseDirection = 0x200
	evtRenderEventXML        = 1
	errNoMoreItems           = syscall.Errno(259)
	errInsufficientBuffer    = syscall.Errno(122)
	errChannelNotFound       = syscall.Errno(15007)
)

// ErrChannelNotFound signale un journal absent ou désactivé.
var ErrChannelNotFound = errors.New("journal introuvable")

// SystemEvents renvoie la source d'événements Windows (wevtapi).
func SystemEvents() EventSource { return sysEvents{} }

type sysEvents struct{}

func evtClose(h uintptr) {
	if h != 0 {
		procEvtClose.Call(h)
	}
}

func (sysEvents) Query(q EventQuery) ([]Event, error) {
	ch, err := syscall.UTF16PtrFromString(q.Channel)
	if err != nil {
		return nil, err
	}
	xp, err := syscall.UTF16PtrFromString(q.XPath(time.Now()))
	if err != nil {
		return nil, err
	}
	h, _, e := procEvtQuery.Call(0, uintptr(unsafe.Pointer(ch)), uintptr(unsafe.Pointer(xp)), evtQueryChannelPath|evtQueryReverseDirection)
	if h == 0 {
		if errors.Is(e, errChannelNotFound) {
			return nil, ErrChannelNotFound
		}
		return nil, e
	}
	defer evtClose(h)
	max := q.Max
	if max <= 0 {
		max = 500
	}
	var out []Event
	handles := make([]uintptr, 32)
	buf := make([]uint16, 8192)
	for len(out) < max {
		var returned uint32
		r, _, e := procEvtNext.Call(h, uintptr(len(handles)), uintptr(unsafe.Pointer(&handles[0])), 5000, 0, uintptr(unsafe.Pointer(&returned)))
		if r == 0 {
			if errors.Is(e, errNoMoreItems) {
				break
			}
			return out, e
		}
		for i := 0; i < int(returned); i++ {
			if len(out) < max {
				if ev, err := renderEvent(handles[i], &buf); err == nil {
					ev.Channel = q.Channel
					out = append(out, ev)
				}
			}
			evtClose(handles[i])
		}
	}
	return out, nil
}

func renderEvent(h uintptr, buf *[]uint16) (Event, error) {
	for attempt := 0; attempt < 2; attempt++ {
		var used, props uint32
		r, _, e := procEvtRender.Call(0, h, evtRenderEventXML, uintptr(len(*buf)*2), uintptr(unsafe.Pointer(&(*buf)[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		if r == 0 {
			if errors.Is(e, errInsufficientBuffer) {
				*buf = make([]uint16, used/2+1)
				continue
			}
			return Event{}, e
		}
		return ParseEventXML([]byte(windows.UTF16ToString((*buf)[:used/2])))
	}
	return Event{}, errInsufficientBuffer
}
