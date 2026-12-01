//go:build windows

// Package registry : lecture minimale du registre via syscall (sans x/sys).
package registry

import (
	"syscall"
	"unsafe"
)

// Key est une clé ouverte.
type Key syscall.Handle

// Racines et droits.
const (
	CLASSES_ROOT  Key = Key(syscall.HKEY_CLASSES_ROOT)
	CURRENT_USER  Key = Key(syscall.HKEY_CURRENT_USER)
	LOCAL_MACHINE Key = Key(syscall.HKEY_LOCAL_MACHINE)
	QUERY_VALUE       = syscall.KEY_QUERY_VALUE
	READ              = syscall.KEY_READ
	WOW64_32KEY       = 0x0200
	WOW64_64KEY       = 0x0100
)

// ErrNotExist : clé ou valeur absente.
var ErrNotExist = syscall.ERROR_FILE_NOT_FOUND

// OpenKey ouvre une sous-clé.
func OpenKey(k Key, path string, access uint32) (Key, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.Handle(k), p, 0, access, &h); err != nil {
		return 0, err
	}
	return Key(h), nil
}

// Close ferme la clé.
func (k Key) Close() error { return syscall.RegCloseKey(syscall.Handle(k)) }

// GetStringValue lit une valeur REG_SZ / REG_EXPAND_SZ.
func (k Key) GetStringValue(name string) (string, uint32, error) {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", 0, err
	}
	var typ, size uint32
	if err := syscall.RegQueryValueEx(syscall.Handle(k), n, nil, &typ, nil, &size); err != nil {
		return "", 0, err
	}
	if size == 0 {
		return "", typ, nil
	}
	buf := make([]uint16, size/2+1)
	if err := syscall.RegQueryValueEx(syscall.Handle(k), n, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size); err != nil {
		return "", 0, err
	}
	if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return "", typ, syscall.Errno(13) // ERROR_INVALID_DATA
	}
	return syscall.UTF16ToString(buf), typ, nil
}

// GetIntegerValue lit une valeur REG_DWORD.
func (k Key) GetIntegerValue(name string) (uint64, uint32, error) {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, 0, err
	}
	var typ uint32
	var v uint32
	size := uint32(4)
	if err := syscall.RegQueryValueEx(syscall.Handle(k), n, nil, &typ, (*byte)(unsafe.Pointer(&v)), &size); err != nil {
		return 0, 0, err
	}
	return uint64(v), typ, nil
}
