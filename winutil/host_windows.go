//go:build windows

package winutil

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

// HideWindow lance la commande sans fenêtre de console.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// Host renvoie les informations du poste.
func Host() HostInfo {
	h := HostInfo{Arch: runtime.GOARCH}
	h.Name, _ = os.Hostname()
	reg := SystemRegistry()
	const cv = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	product, _ := GetString(reg, HKLM, cv, "ProductName")
	display, _ := GetString(reg, HKLM, cv, "DisplayVersion")
	if display == "" {
		display, _ = GetString(reg, HKLM, cv, "ReleaseId")
	}
	b, _ := GetString(reg, HKLM, cv, "CurrentBuild")
	h.Build, _ = strconv.Atoi(b)
	ubr, _ := GetInt(reg, HKLM, cv, "UBR")
	h.UBR = int(ubr)
	h.Edition, _ = GetString(reg, HKLM, cv, "EditionID")
	h.OS = OSName(product, display, h.Build, h.UBR)
	h.Domain, _ = JoinInfo()
	h.User = CurrentUser()
	h.Admin = IsAdmin()
	return h
}

// Types de jonction renvoyés par NetGetJoinInformation.
const (
	JoinUnknown   = 0
	JoinUnjoined  = 1
	JoinWorkgroup = 2
	JoinDomain    = 3
)

// JoinInfo renvoie le nom du domaine (ou du groupe de travail) et le type
// de jonction (JoinDomain, JoinWorkgroup…).
func JoinInfo() (string, int) {
	var name *uint16
	var typ uint32
	if err := windows.NetGetJoinInformation(nil, &name, &typ); err != nil {
		return "", JoinUnknown
	}
	defer func() { _ = windows.NetApiBufferFree((*byte)(unsafe.Pointer(name))) }()
	return windows.UTF16PtrToString(name), int(typ)
}

// CurrentUser renvoie DOMAINE\utilisateur.
func CurrentUser() string {
	n := uint32(256)
	buf := make([]uint16, n)
	if err := windows.GetUserNameEx(windows.NameSamCompatible, &buf[0], &n); err != nil {
		return os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
	}
	return windows.UTF16ToString(buf[:n])
}

// IsAdmin indique si le processus est élevé.
func IsAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
