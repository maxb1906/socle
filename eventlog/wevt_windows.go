//go:build windows

package eventlog

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wevtapi                      = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtQuery                 = wevtapi.NewProc("EvtQuery")
	procEvtNext                  = wevtapi.NewProc("EvtNext")
	procEvtRender                = wevtapi.NewProc("EvtRender")
	procEvtClose                 = wevtapi.NewProc("EvtClose")
	procEvtOpenChannelConfig     = wevtapi.NewProc("EvtOpenChannelConfig")
	procEvtGetChannelConfigProp  = wevtapi.NewProc("EvtGetChannelConfigProperty")
	procEvtSetChannelConfigProp  = wevtapi.NewProc("EvtSetChannelConfigProperty")
	procEvtSaveChannelConfig     = wevtapi.NewProc("EvtSaveChannelConfig")
	procEvtOpenPublisherMetadata = wevtapi.NewProc("EvtOpenPublisherMetadata")
	procEvtFormatMessage         = wevtapi.NewProc("EvtFormatMessage")
)

const (
	evtQueryChannelPath      = 0x1
	evtQueryFilePath         = 0x2
	evtQueryReverseDirection = 0x200
	evtQueryTolerateErrors   = 0x1000
	evtRenderEventXML        = 1
	evtFormatMessageEvent    = 1
	evtChannelConfigEnabled  = 0
	evtVarTypeBoolean        = 13
	errNoMoreItems           = 259
	errInsufficientBuffer    = 122
)

type evtVariant struct {
	Value uint64
	Count uint32
	Type  uint32
}

// Windows est le lecteur réel.
type Windows struct {
	// WithMessages rend le message localisé (plus lent).
	WithMessages bool
}

// New renvoie le lecteur du système.
func New() Reader { return &Windows{WithMessages: true} }

func evtClose(h uintptr) {
	if h != 0 {
		_, _, _ = procEvtClose.Call(h)
	}
}

// Read implémente Reader.
func (w *Windows) Read(q Query) ([]Event, error) {
	if err := procEvtQuery.Find(); err != nil {
		return nil, err
	}
	path, flags := q.Channel, uintptr(evtQueryChannelPath)
	if q.File != "" {
		path, flags = q.File, evtQueryFilePath
	}
	if !q.Oldest {
		flags |= evtQueryReverseDirection
	}
	flags |= evtQueryTolerateErrors
	xp := q.XPath
	if xp == "" {
		xp = "*"
	}
	max := q.Max
	if max <= 0 {
		max = 500
	}
	p16, _ := windows.UTF16PtrFromString(path)
	x16, _ := windows.UTF16PtrFromString(xp)
	h, _, err := procEvtQuery.Call(0, uintptr(unsafe.Pointer(p16)), uintptr(unsafe.Pointer(x16)), flags)
	if h == 0 {
		return nil, err
	}
	defer evtClose(h)
	var out []Event
	handles := make([]uintptr, 32)
	pubCache := map[string]uintptr{}
	defer func() {
		for _, p := range pubCache {
			evtClose(p)
		}
	}()
	for len(out) < max {
		var n uint32
		r, _, err := procEvtNext.Call(h, uintptr(len(handles)), uintptr(unsafe.Pointer(&handles[0])), 2000, 0, uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			if errors.Is(err, windows.Errno(errNoMoreItems)) {
				break
			}
			return out, err
		}
		for i := 0; i < int(n); i++ {
			xmlb, rerr := renderXML(handles[i])
			if rerr == nil {
				if e, perr := ParseXML(xmlb); perr == nil {
					if w.WithMessages && e.Message == "" {
						e.Message = w.formatMessage(handles[i], e.Provider, pubCache)
					}
					out = append(out, e)
				}
			}
			evtClose(handles[i])
		}
	}
	return Filter(out, q), nil
}

func renderXML(h uintptr) ([]byte, error) {
	var used, props uint32
	buf := make([]uint16, 4096)
	for {
		r, _, err := procEvtRender.Call(0, h, evtRenderEventXML, uintptr(len(buf)*2), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		if r != 0 {
			return []byte(windows.UTF16ToString(buf[:used/2])), nil
		}
		if errors.Is(err, windows.Errno(errInsufficientBuffer)) && int(used/2) > len(buf) {
			buf = make([]uint16, used/2+1)
			continue
		}
		return nil, err
	}
}

func (w *Windows) formatMessage(ev uintptr, provider string, cache map[string]uintptr) string {
	pm, ok := cache[provider]
	if !ok {
		p16, _ := windows.UTF16PtrFromString(provider)
		pm, _, _ = procEvtOpenPublisherMetadata.Call(0, uintptr(unsafe.Pointer(p16)), 0, 0, 0)
		cache[provider] = pm
	}
	if pm == 0 {
		return ""
	}
	var used uint32
	buf := make([]uint16, 2048)
	r, _, err := procEvtFormatMessage.Call(pm, ev, 0, 0, 0, evtFormatMessageEvent, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)))
	if r == 0 && errors.Is(err, windows.Errno(errInsufficientBuffer)) && int(used) > len(buf) {
		buf = make([]uint16, used)
		r, _, _ = procEvtFormatMessage.Call(pm, ev, 0, 0, 0, evtFormatMessageEvent, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)))
	}
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// ChannelEnabled implémente Reader.
func (w *Windows) ChannelEnabled(channel string) (bool, error) {
	c16, _ := windows.UTF16PtrFromString(channel)
	h, _, err := procEvtOpenChannelConfig.Call(0, uintptr(unsafe.Pointer(c16)), 0)
	if h == 0 {
		return false, err
	}
	defer evtClose(h)
	var v evtVariant
	var used uint32
	r, _, err := procEvtGetChannelConfigProp.Call(h, evtChannelConfigEnabled, 0, unsafe.Sizeof(v), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&used)))
	if r == 0 {
		return false, err
	}
	return uint32(v.Value) != 0, nil
}

// SetChannelEnabled implémente Reader (droits administrateur requis).
func (w *Windows) SetChannelEnabled(channel string, enabled bool) error {
	c16, _ := windows.UTF16PtrFromString(channel)
	h, _, err := procEvtOpenChannelConfig.Call(0, uintptr(unsafe.Pointer(c16)), 0)
	if h == 0 {
		return err
	}
	defer evtClose(h)
	v := evtVariant{Type: evtVarTypeBoolean}
	if enabled {
		v.Value = 1
	}
	if r, _, err := procEvtSetChannelConfigProp.Call(h, evtChannelConfigEnabled, 0, uintptr(unsafe.Pointer(&v))); r == 0 {
		return err
	}
	if r, _, err := procEvtSaveChannelConfig.Call(h, 0); r == 0 {
		return err
	}
	return nil
}
