//go:build windows

package winapi

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"

	windows "github.com/maxb1906/socle/v2/winlite"
)

// Ce fichier n'utilise que syscall/winlite (pas x/sys/windows, qui importe
// « net ») : winapi est une dépendance de Feuillet, garanti sans réseau.

var (
	procRtlGetVersion = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlGetVersion")
	procShellExecuteW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")
)

type osVersionInfoEx struct {
	Size                               uint32
	Major, Minor, Build, Platform      uint32
	CSDVersion                         [128]uint16
	ServicePackMajor, ServicePackMinor uint16
	SuiteMask                          uint16
	ProductType                        byte
	Reserved                           byte
}

// System renvoie les informations du poste.
func System() SystemInfo {
	si := SystemInfo{}
	si.Hostname, _ = os.Hostname()
	var v osVersionInfoEx
	v.Size = uint32(unsafe.Sizeof(v))
	_, _, _ = procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	si.Server = v.ProductType != 1 // VER_NT_WORKSTATION
	si.Build = fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Build)
	si.OS = ProductName(v.Major, v.Minor, v.Build, si.Server) + " (" + si.Build + ")"
	si.User = os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
	si.Elevated = IsElevated()
	return si
}

// IsElevated indique si le processus a un jeton élevé (TokenElevation).
func IsElevated() bool {
	p, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var tok syscall.Token
	if err := syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &tok); err != nil {
		return false
	}
	defer func() { _ = tok.Close() }()
	var elev uint32
	var n uint32
	const tokenElevation = 20
	if err := syscall.GetTokenInformation(tok, tokenElevation, (*byte)(unsafe.Pointer(&elev)), 4, &n); err != nil {
		return false
	}
	return elev != 0
}

// OpenPath ouvre un fichier ou un dossier avec l'application associée.
func OpenPath(path string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, err := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, windows.SW_SHOWNORMAL)
	if r <= 32 {
		return err
	}
	return nil
}
