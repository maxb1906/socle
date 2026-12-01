//go:build windows

package edgegui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/maxb1906/socle/v2/datadir"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/third_party/webview2/pkg/edge"
	"github.com/maxb1906/socle/v2/third_party/webview2/webviewloader"
	"github.com/maxb1906/socle/v2/uikit"
	"github.com/maxb1906/socle/v2/winapi"
	windows "github.com/maxb1906/socle/v2/winlite"
)

func init() { app.SetGUIRunner(run) }

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	comdlg32             = windows.NewLazySystemDLL("comdlg32.dll")
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pShowWindow          = user32.NewProc("ShowWindow")
	pUpdateWindow        = user32.NewProc("UpdateWindow")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pLoadIconW           = user32.NewProc("LoadIconW")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pMessageBoxW         = user32.NewProc("MessageBoxW")
	pSetProcDpiCtx       = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForWindow     = user32.NewProc("GetDpiForWindow")
	pDragAcceptFiles     = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW      = shell32.NewProc("DragQueryFileW")
	pDragFinish          = shell32.NewProc("DragFinish")
	pSHBrowseForFolderW  = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	pGetOpenFileNameW    = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileNameW    = comdlg32.NewProc("GetSaveFileNameW")
	pCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmGetMinMaxInfo = 0x0024
	wmDropFiles     = 0x0233
	wmApp           = 0x8000
	wsOverlappedWin = 0x00CF0000
	cwUseDefault    = 0x80000000
	wsExAcceptFiles = 0x00000010
	swShow          = 5
)

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

type host struct {
	hwnd    uintptr
	chrome  *edge.Chromium
	bridge  *app.Bridge
	tool    *app.Tool
	mu      sync.Mutex
	pending []string // scripts à exécuter sur le thread UI
	minW    int32
	minH    int32
	ctx     context.Context
}

var theHost *host

// post met un script en file pour le thread UI.
func (h *host) post(script string) {
	h.mu.Lock()
	h.pending = append(h.pending, script)
	h.mu.Unlock()
	_, _, _ = pPostMessageW.Call(h.hwnd, wmApp, 0, 0)
}

func (h *host) drain() {
	h.mu.Lock()
	q := h.pending
	h.pending = nil
	h.mu.Unlock()
	for _, s := range q {
		h.chrome.Eval(s)
	}
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func wndProc(hwnd uintptr, m uint32, wp, lp uintptr) uintptr {
	h := theHost
	switch m {
	case wmSize:
		if h != nil && h.chrome != nil {
			h.chrome.Resize()
		}
	case wmGetMinMaxInfo:
		if h != nil {
			mmi := *(**[10]int32)(unsafe.Pointer(&lp)) // MINMAXINFO fourni par Windows
			mmi[6], mmi[7] = h.minW, h.minH            // ptMinTrackSize
		}
		return 0
	case wmApp:
		if h != nil && h.chrome != nil {
			h.drain()
		}
		return 0
	case wmDropFiles:
		n, _, _ := pDragQueryFileW.Call(wp, 0xFFFFFFFF, 0, 0)
		var paths []string
		for i := uintptr(0); i < n; i++ {
			buf := make([]uint16, 32768)
			l, _, _ := pDragQueryFileW.Call(wp, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			paths = append(paths, windows.UTF16ToString(buf[:l]))
		}
		_, _, _ = pDragFinish.Call(wp)
		if h != nil && h.tool.FileDrop != nil {
			go h.tool.FileDrop(h.bridge.Context(h.ctx), paths)
		}
		return 0
	case wmDestroy:
		_, _, _ = pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(m), wp, lp)
	return r
}

func messageBox(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	x, _ := windows.UTF16PtrFromString(text)
	_, _, _ = pMessageBoxW.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), 0x10)
}

func run(t *app.Tool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// WebView2 exige un thread UI en appartement monothread (STA).
	_, _, _ = pCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
	l := i18n.For(i18n.Detect())
	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		msgText := l.T("webview2.missing", strings.ToLower(t.ID)+".exe")
		messageBox(l.T(t.TitleKey), msgText)
		return errors.New(msgText)
	}
	_, _, _ = pSetProcDpiCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	page, err := InlinePage(uikit.Merge(t.Assets), "index.html")
	if err != nil {
		return err
	}
	page = MarkHost(page)
	h := &host{tool: t, minW: 820, minH: 560}
	theHost = h
	h.bridge = app.NewBridge(t, &dialogs{h: h}, func(ev string, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			return
		}
		h.post(fmt.Sprintf("window.__casseEvent(%s,%s)", jsString(ev), string(b)))
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.ctx = ctx
	h.bridge.SetBaseContext(ctx)
	defer func() { _ = h.bridge.Close() }()
	inst, _, _ := pGetModuleHandleW.Call(0)
	cls, _ := windows.UTF16PtrFromString("CasseEdgeWindow")
	icon, _, _ := pLoadIconW.Call(inst, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("APPICON"))))
	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: inst, Icon: icon, IconSm: icon, Cursor: cursor, ClassName: cls, Background: 6}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx : %w", err)
	}
	title, _ := windows.UTF16PtrFromString(l.T(t.TitleKey))
	w, hgt := t.Width, t.Height
	if w == 0 {
		w, hgt = 1180, 780
	}
	hwnd, _, err := pCreateWindowExW.Call(wsExAcceptFiles, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), wsOverlappedWin,
		cwUseDefault, cwUseDefault, uintptr(w), uintptr(hgt), 0, 0, inst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx : %w", err)
	}
	h.hwnd = hwnd
	if dpi, _, _ := pGetDpiForWindow.Call(hwnd); dpi > 0 {
		h.minW, h.minH = int32(820*dpi/96), int32(560*dpi/96)
	}
	_, _, _ = pDragAcceptFiles.Call(hwnd, 1)
	// La fenêtre est affichée AVANT de créer le contrôle WebView2 (ordre de
	// go-webview2 amont) : un contrôleur créé dans une fenêtre parente
	// encore masquée peut rester invisible, d'où une fenêtre blanche.
	_, _, _ = pShowWindow.Call(hwnd, swShow)
	_, _, _ = pUpdateWindow.Call(hwnd)
	c := edge.NewChromium()
	c.DataPath = datadir.Sub(t.ID, app.DataDir, "webview2")
	c.SetErrorCallback(func(err error) { messageBox(l.T("app.error"), err.Error()) })
	c.MessageCallback = func(message string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		var req struct {
			ID     string `json:"id"`
			Method string `json:"method"`
			Args   string `json:"args"`
		}
		if json.Unmarshal([]byte(message), &req) != nil || req.ID == "" {
			return
		}
		go func() {
			res, err := h.bridge.CallJSON(ctx, req.Method, req.Args)
			if err != nil {
				h.post(fmt.Sprintf("window.__casseReply(%s,false,%s)", jsString(req.ID), jsString(err.Error())))
				return
			}
			h.post(fmt.Sprintf("window.__casseReply(%s,true,%s)", jsString(req.ID), jsString(res)))
		}()
	}
	c.ProcessFailedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
		kind, _ := args.GetProcessFailedKind()
		messageBox(l.T("app.error"), fmt.Sprintf("WebView2 : processus arrêté (type %d)", kind))
	}
	h.chrome = c
	if !c.Embed(hwnd) || !c.Ready() {
		msgText := l.T("webview2.missing", strings.ToLower(t.ID)+".exe")
		messageBox(l.T(t.TitleKey), msgText)
		return errors.New(msgText)
	}
	_ = c.AllowExternalDrag(false)
	c.Init("window.__casseHost=true;")
	if s, err := c.GetSettings(); err == nil {
		// CASSE_DEVTOOLS=1 : outils de développement (F12) pour diagnostiquer
		// la page sur un poste ; désactivés sinon.
		_ = s.PutAreDevToolsEnabled(os.Getenv("CASSE_DEVTOOLS") == "1")
		_ = s.PutIsStatusBarEnabled(false)
		_ = s.PutAreDefaultContextMenusEnabled(false)
		_ = s.PutIsZoomControlEnabled(false)
	}
	c.Resize()
	_ = c.Show() // IsVisible explicite, quel que soit l'état initial du contrôleur
	c.NavigateToString(page)
	if t.OnGUIStart != nil {
		t.OnGUIStart(h.bridge.Context(ctx))
	}
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	c.ShuttingDown()
	return nil
}

// dialogs implémente app.Host avec les dialogues Windows classiques.
type dialogs struct{ h *host }

type openFileName struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	FnHook        uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

func filterString(f []app.FileFilter) *uint16 {
	var s []uint16
	add := func(x string) { s = append(s, utf16z(x)...) }
	for _, x := range f {
		add(x.Name + " (" + x.Pattern + ")")
		add(x.Pattern)
	}
	if len(f) == 0 {
		add("*.*")
		add("*.*")
	}
	s = append(s, 0)
	return &s[0]
}

func dialogThread(fn func()) {
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = pCoInitializeEx.Call(0, 0x2) // apartment-threaded
		fn()
		close(done)
	}()
	<-done
}

func (d *dialogs) OpenFiles(title string, f []app.FileFilter, multiple bool) ([]string, error) {
	var out []string
	dialogThread(func() {
		buf := make([]uint16, 65536)
		ofn := openFileName{Owner: d.h.hwnd, Filter: filterString(f), File: &buf[0], MaxFile: uint32(len(buf)),
			Title: windows.StringToUTF16Ptr(title), Flags: 0x00080000 | 0x00001000 | 0x00000800 | 0x00000008} // EXPLORER|FILEMUSTEXIST|PATHMUSTEXIST|NOCHANGEDIR
		if multiple {
			ofn.Flags |= 0x00000200 // ALLOWMULTISELECT
		}
		ofn.StructSize = uint32(unsafe.Sizeof(ofn))
		if r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
			return
		}
		// Sélection multiple : dossier\0fichier1\0fichier2\0\0
		var parts []string
		start := 0
		for i, c := range buf {
			if c == 0 {
				if i == start {
					break
				}
				parts = append(parts, windows.UTF16ToString(buf[start:i]))
				start = i + 1
			}
		}
		if len(parts) == 1 {
			out = parts
		} else if len(parts) > 1 {
			for _, p := range parts[1:] {
				out = append(out, filepath.Join(parts[0], p))
			}
		}
	})
	return out, nil
}

func (d *dialogs) SaveFile(title, name string, f []app.FileFilter) (string, error) {
	var out string
	dialogThread(func() {
		buf := make([]uint16, 32768)
		copy(buf, utf16z(name))
		ext := ""
		if len(f) > 0 {
			ext = strings.TrimPrefix(strings.Split(f[0].Pattern, ";")[0], "*.")
		}
		ofn := openFileName{Owner: d.h.hwnd, Filter: filterString(f), File: &buf[0], MaxFile: uint32(len(buf)),
			Title: windows.StringToUTF16Ptr(title), Flags: 0x00080000 | 0x00000002 | 0x00000800 | 0x00000008, DefExt: windows.StringToUTF16Ptr(ext)} // OVERWRITEPROMPT
		ofn.StructSize = uint32(unsafe.Sizeof(ofn))
		if r, _, _ := pGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r != 0 {
			out = windows.UTF16ToString(buf)
		}
	})
	return out, nil
}

type browseInfo struct {
	Owner       uintptr
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Fn          uintptr
	LParam      uintptr
	Image       int32
}

func (d *dialogs) PickFolder(title string) (string, error) {
	var out string
	dialogThread(func() {
		name := make([]uint16, 260)
		bi := browseInfo{Owner: d.h.hwnd, DisplayName: &name[0], Title: windows.StringToUTF16Ptr(title), Flags: 0x0001 | 0x0040} // RETURNONLYFSDIRS|NEWDIALOGSTYLE
		pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
		if pidl == 0 {
			return
		}
		buf := make([]uint16, 32768)
		if r, _, _ := pSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
			out = windows.UTF16ToString(buf)
		}
		windows.CoTaskMemFree(*(*unsafe.Pointer)(unsafe.Pointer(&pidl))) // pidl alloué par le shell
	})
	return out, nil
}

func (d *dialogs) OpenPath(p string) error { return winapi.OpenPath(p) }

// utf16z convertit en UTF-16 terminé par zéro (NUL internes supprimés).
func utf16z(x string) []uint16 {
	u, _ := syscall.UTF16FromString(strings.ReplaceAll(x, "\x00", ""))
	return u
}
