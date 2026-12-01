//go:build windows

package winlite

import (
	"errors"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Handle est un handle Windows.
type Handle uintptr

// Errno est une erreur système.
type Errno = syscall.Errno

// Constantes usuelles.
const (
	S_OK                    = 0
	S_FALSE                 = 1
	NO_ERROR                = 0
	ERROR_SUCCESS     Errno = 0
	ERROR_IO_PENDING  Errno = 997
	E_FAIL                  = 0x80004005
	E_INVALIDARG            = 0x80070057
	E_NOINTERFACE           = 0x80004002
	MAX_PATH                = 260
	SW_SHOWNORMAL           = 1
	STD_INPUT_HANDLE        = ^uint32(10 - 1)
	STD_OUTPUT_HANDLE       = ^uint32(11 - 1)
	STD_ERROR_HANDLE        = ^uint32(12 - 1)
	FILE_TYPE_UNKNOWN       = 0
)

// InvalidHandle est la valeur INVALID_HANDLE_VALUE.
const InvalidHandle = ^Handle(0)

// GUID est un identifiant COM.
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// GUIDFromString lit « {xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx} ».
func GUIDFromString(s string) (GUID, error) {
	s = strings.Trim(s, "{}")
	p := strings.Split(s, "-")
	if len(p) != 5 || len(p[0]) != 8 || len(p[1]) != 4 || len(p[2]) != 4 || len(p[3]) != 4 || len(p[4]) != 12 {
		return GUID{}, errors.New("GUID invalide")
	}
	var g GUID
	v, err := strconv.ParseUint(p[0], 16, 32)
	if err != nil {
		return g, err
	}
	g.Data1 = uint32(v)
	v, err = strconv.ParseUint(p[1], 16, 16)
	if err != nil {
		return g, err
	}
	g.Data2 = uint16(v)
	v, err = strconv.ParseUint(p[2], 16, 16)
	if err != nil {
		return g, err
	}
	g.Data3 = uint16(v)
	rest := p[3] + p[4]
	for i := 0; i < 8; i++ {
		b, err := strconv.ParseUint(rest[2*i:2*i+2], 16, 8)
		if err != nil {
			return g, err
		}
		g.Data4[i] = byte(b)
	}
	return g, nil
}

// UTF16PtrFromString convertit en chaîne UTF-16 terminée par zéro.
func UTF16PtrFromString(s string) (*uint16, error) { return syscall.UTF16PtrFromString(s) }

// StringToUTF16Ptr convertit sans erreur (les NUL internes tronquent).
func StringToUTF16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

// UTF16ToString décode une chaîne UTF-16.
func UTF16ToString(s []uint16) string { return syscall.UTF16ToString(s) }

// UTF16PtrToString décode une chaîne UTF-16 terminée par zéro.
func UTF16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for ptr := unsafe.Pointer(p); *(*uint16)(ptr) != 0; n++ {
		ptr = unsafe.Add(ptr, 2)
	}
	return string(utf16.Decode(unsafe.Slice(p, n)))
}

// NewCallback crée un rappel stdcall.
func NewCallback(fn any) uintptr { return syscall.NewCallback(fn) }

// LoadDLL charge une DLL.
func LoadDLL(name string) (*syscall.DLL, error) { return syscall.LoadDLL(name) }

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemDirectoryW = kernel32.NewProc("GetSystemDirectoryW")
	procGetModuleFileNameW  = kernel32.NewProc("GetModuleFileNameW")
	procGetStdHandle        = kernel32.NewProc("GetStdHandle")
	procGetFileType         = kernel32.NewProc("GetFileType")
	procAttachConsole       = kernel32.NewProc("AttachConsole")
	procGetCurrentProcess   = kernel32.NewProc("GetCurrentProcess")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
	systemDir               string
)

func sysDir() string {
	if systemDir != "" {
		return systemDir
	}
	buf := make([]uint16, MAX_PATH)
	n, _, _ := procGetSystemDirectoryW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n > 0 {
		systemDir = syscall.UTF16ToString(buf[:n])
	}
	return systemDir
}

// NewLazySystemDLL charge une DLL depuis System32 uniquement (pas de détournement par le dossier courant).
func NewLazySystemDLL(name string) *syscall.LazyDLL {
	if d := sysDir(); d != "" && !strings.ContainsAny(name, `\/`) {
		return syscall.NewLazyDLL(d + `\` + name)
	}
	return syscall.NewLazyDLL(name)
}

var procCoTaskMemFree = NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree")

// CoTaskMemFree libère une mémoire COM.
func CoTaskMemFree(p unsafe.Pointer) { _, _, _ = procCoTaskMemFree.Call(uintptr(p)) }

// GetModuleFileName renvoie le chemin d'un module.
func GetModuleFileName(module Handle, filename *uint16, size uint32) (uint32, error) {
	n, _, err := procGetModuleFileNameW.Call(uintptr(module), uintptr(unsafe.Pointer(filename)), uintptr(size))
	if n == 0 {
		return 0, err
	}
	return uint32(n), nil
}

// GetStdHandle renvoie un handle standard.
func GetStdHandle(std uint32) (Handle, error) {
	h, _, err := procGetStdHandle.Call(uintptr(std))
	if Handle(h) == InvalidHandle {
		return InvalidHandle, err
	}
	return Handle(h), nil
}

// GetFileType renvoie le type d'un handle.
func GetFileType(h Handle) (uint32, error) {
	t, _, _ := procGetFileType.Call(uintptr(h))
	return uint32(t), nil
}

// AttachConsole se rattache à la console d'un processus.
func AttachConsole(pid uint32) bool {
	r, _, _ := procAttachConsole.Call(uintptr(pid))
	return r != 0
}

// CloseHandle ferme un handle.
func CloseHandle(h Handle) error {
	if r, _, err := procCloseHandle.Call(uintptr(h)); r == 0 {
		return err
	}
	return nil
}

// CurrentProcess renvoie le pseudo-handle du processus courant.
func CurrentProcess() Handle {
	h, _, _ := procGetCurrentProcess.Call()
	return Handle(h)
}

// String formate le GUID « {XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX} ».
func (g GUID) String() string {
	const h = "0123456789ABCDEF"
	b := []byte("{00000000-0000-0000-0000-000000000000}")
	put := func(pos int, v uint64, n int) {
		for i := n - 1; i >= 0; i-- {
			b[pos+i] = h[v&0xF]
			v >>= 4
		}
	}
	put(1, uint64(g.Data1), 8)
	put(10, uint64(g.Data2), 4)
	put(15, uint64(g.Data3), 4)
	put(20, uint64(g.Data4[0])<<8|uint64(g.Data4[1]), 4)
	for i := 0; i < 6; i++ {
		put(25+2*i, uint64(g.Data4[2+i]), 2)
	}
	return string(b)
}
