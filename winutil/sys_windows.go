//go:build windows

package winutil

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modkernel32                = windows.NewLazySystemDLL("kernel32.dll")
	modshell32                 = windows.NewLazySystemDLL("shell32.dll")
	moduser32                  = windows.NewLazySystemDLL("user32.dll")
	procGetConsoleProcessList  = modkernel32.NewProc("GetConsoleProcessList")
	procFreeConsole            = modkernel32.NewProc("FreeConsole")
	procGetConsoleWindow       = modkernel32.NewProc("GetConsoleWindow")
	procGetTickCount64         = modkernel32.NewProc("GetTickCount64")
	procGlobalMemoryStatusEx   = modkernel32.NewProc("GlobalMemoryStatusEx")
	procShellExecuteExW        = modshell32.NewProc("ShellExecuteExW")
	procShowWindow             = moduser32.NewProc("ShowWindow")
	procRegLoadKeyW            = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegLoadKeyW")
	procRegUnLoadKeyW          = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegUnLoadKeyW")
	procSHGetKnownFolderPathTk = modshell32.NewProc("SHGetKnownFolderPath")
)

// DetachConsoleIfOwned masque et libère la console quand elle a été créée
// uniquement pour ce processus (lancement par double-clic en mode GUI). Une
// console partagée (lancement depuis cmd ou PowerShell) est laissée intacte.
func DetachConsoleIfOwned() {
	var pids [4]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n != 1 {
		return
	}
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
		procShowWindow.Call(hwnd, 0) // SW_HIDE
	}
	procFreeConsole.Call()
}

type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	errCancelled          = syscall.Errno(1223)
)

// ErrElevationCancelled signale un refus de l'invite UAC.
var ErrElevationCancelled = errors.New("élévation refusée par l'utilisateur")

// RunElevated relance un exécutable avec élévation UAC (verbe « runas »),
// sans fenêtre de console, et attend sa fin. Renvoie le code de sortie.
func RunElevated(exe string, args []string) (int, error) {
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(JoinArgs(args))
	info := shellExecuteInfo{fMask: seeMaskNoCloseProcess | seeMaskNoAsync, lpVerb: verb, lpFile: file, lpParameters: params, nShow: 0}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errors.Is(e, errCancelled) {
			return -1, ErrElevationCancelled
		}
		return -1, e
	}
	if info.hProcess == 0 {
		return -1, fmt.Errorf("processus élevé introuvable")
	}
	defer windows.CloseHandle(info.hProcess)
	if _, err := windows.WaitForSingleObject(info.hProcess, windows.INFINITE); err != nil {
		return -1, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return -1, err
	}
	return int(code), nil
}

// RelaunchElevated relance l'exe courant élevé sans attendre (bouton
// « Relancer en administrateur » des interfaces).
func RelaunchElevated(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(JoinArgs(args))
	info := shellExecuteInfo{lpVerb: verb, lpFile: file, lpParameters: params, nShow: 1}
	info.cbSize = uint32(unsafe.Sizeof(info))
	if r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if errors.Is(e, errCancelled) {
			return ErrElevationCancelled
		}
		return e
	}
	return nil
}

// ShellOpen ouvre un fichier ou un dossier avec l'application associée.
func ShellOpen(path string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(path)
	info := shellExecuteInfo{lpVerb: verb, lpFile: file, nShow: 1}
	info.cbSize = uint32(unsafe.Sizeof(info))
	if r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return e
	}
	return nil
}

// EnablePrivilege active un privilège (SeBackupPrivilege…) sur le jeton du
// processus.
func EnablePrivilege(name string) error {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	if err := windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil); err != nil {
		return err
	}
	if errors.Is(windows.GetLastError(), windows.ERROR_NOT_ALL_ASSIGNED) {
		return fmt.Errorf("privilège %s non accordé", name)
	}
	return nil
}

// LoadHive charge une ruche (NTUSER.DAT) sous HKU\<name>. Nécessite les
// privilèges SeBackup et SeRestore (administrateur).
func LoadHive(name, file string) error {
	for _, p := range []string{"SeBackupPrivilege", "SeRestorePrivilege"} {
		if err := EnablePrivilege(p); err != nil {
			return err
		}
	}
	n, _ := syscall.UTF16PtrFromString(name)
	f, _ := syscall.UTF16PtrFromString(file)
	if r, _, _ := procRegLoadKeyW.Call(uintptr(windows.HKEY_USERS), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(f))); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// UnloadHive décharge une ruche chargée par LoadHive (plusieurs essais, le
// temps que les poignées se ferment).
func UnloadHive(name string) error {
	n, _ := syscall.UTF16PtrFromString(name)
	var last error
	for i := 0; i < 10; i++ {
		r, _, _ := procRegUnLoadKeyW.Call(uintptr(windows.HKEY_USERS), uintptr(unsafe.Pointer(n)))
		if r == 0 {
			return nil
		}
		last = syscall.Errno(r)
		time.Sleep(300 * time.Millisecond)
	}
	return last
}

// Uptime renvoie le temps écoulé depuis le démarrage du noyau. Avec le
// démarrage rapide, il inclut les périodes d'arrêt « hybride ».
func Uptime() time.Duration {
	r, _, _ := procGetTickCount64.Call()
	return time.Duration(r) * time.Millisecond
}

// MemoryStatus décrit la mémoire du poste.
type MemoryStatus struct {
	LoadPercent  uint32
	TotalPhys    uint64
	AvailPhys    uint64
	TotalCommit  uint64 // limite d'engagement (RAM + fichier d'échange)
	AvailCommit  uint64
	TotalVirtual uint64
}

// GlobalMemory renvoie l'état de la mémoire.
func GlobalMemory() (MemoryStatus, error) {
	var m struct {
		Length, MemoryLoad                     uint32
		TotalPhys, AvailPhys                   uint64
		TotalPageFile, AvailPageFile           uint64
		TotalVirtual, AvailVirtual, AvailExtnd uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, e := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return MemoryStatus{}, e
	}
	return MemoryStatus{LoadPercent: m.MemoryLoad, TotalPhys: m.TotalPhys, AvailPhys: m.AvailPhys, TotalCommit: m.TotalPageFile, AvailCommit: m.AvailPageFile, TotalVirtual: m.TotalVirtual}, nil
}

// FileVersion contient les informations de version d'un exécutable.
type FileVersion struct {
	Company     string
	Product     string
	FileVersion string
	Description string
}

// GetFileVersion lit les ressources de version d'un fichier PE.
func GetFileVersion(path string) (FileVersion, error) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return FileVersion{}, err
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return FileVersion{}, err
	}
	var trans *[2]uint16
	var tl uint32
	lang := "040904b0"
	if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&trans), &tl) == nil && tl >= 4 {
		lang = fmt.Sprintf("%04x%04x", trans[0], trans[1])
	}
	get := func(k string) string {
		var p *uint16
		var l uint32
		if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\StringFileInfo\`+lang+`\`+k, unsafe.Pointer(&p), &l) != nil || l == 0 {
			return ""
		}
		return strings.TrimSpace(windows.UTF16PtrToString(p))
	}
	fv := FileVersion{Company: get("CompanyName"), Product: get("ProductName"), FileVersion: get("FileVersion"), Description: get("FileDescription")}
	var fixed *windows.VS_FIXEDFILEINFO
	var fl uint32
	if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&fixed), &fl) == nil && fl > 0 {
		fv.FileVersion = fmt.Sprintf("%d.%d.%d.%d", fixed.FileVersionMS>>16, fixed.FileVersionMS&0xffff, fixed.FileVersionLS>>16, fixed.FileVersionLS&0xffff)
	}
	return fv, nil
}

// KnownFolderForToken résout un dossier connu (GUID) pour le jeton donné
// (0 = utilisateur courant). Les dossiers sont toujours résolus par GUID,
// jamais par nom (Windows dans une autre langue, dossiers redirigés).
func KnownFolderForToken(id *windows.KNOWNFOLDERID, token windows.Token) (string, error) {
	var p *uint16
	r, _, _ := procSHGetKnownFolderPathTk.Call(uintptr(unsafe.Pointer(id)), 0, uintptr(token), uintptr(unsafe.Pointer(&p)))
	if r != 0 {
		return "", syscall.Errno(r)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p), nil
}
