//go:build windows

package winutil

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procRegSetValueExW = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegSetValueExW")

// SystemRegistry renvoie l'accès au registre Windows (vue 64 bits).
func SystemRegistry() Registry { return sysRegistry{} }

type sysRegistry struct{}

func hkey(r Root) registry.Key {
	switch r {
	case HKCU:
		return registry.CURRENT_USER
	case HKU:
		return registry.USERS
	case HKCR:
		return registry.CLASSES_ROOT
	case HKCC:
		return registry.CURRENT_CONFIG
	}
	return registry.LOCAL_MACHINE
}

func mapErr(err error) error {
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return ErrNotFound
	}
	return err
}

func (sysRegistry) open(root Root, path string, access uint32) (registry.Key, error) {
	k, err := registry.OpenKey(hkey(root), path, access|registry.WOW64_64KEY)
	return k, mapErr(err)
}

func (s sysRegistry) Subkeys(root Root, path string) ([]string, error) {
	k, err := s.open(root, path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	return k.ReadSubKeyNames(-1)
}

func (s sysRegistry) Values(root Root, path string) ([]Value, error) {
	k, err := s.open(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	out := make([]Value, 0, len(names))
	for _, n := range names {
		v, err := readValue(k, n)
		if err == nil {
			out = append(out, v)
		}
	}
	return out, nil
}

func readValue(k registry.Key, name string) (Value, error) {
	size, typ, err := k.GetValue(name, nil)
	if err != nil {
		return Value{}, mapErr(err)
	}
	buf := make([]byte, size)
	if size > 0 {
		if _, _, err := k.GetValue(name, buf); err != nil {
			return Value{}, mapErr(err)
		}
	}
	v := Value{Name: name, Type: ValueType(typ)}
	switch typ {
	case registry.SZ, registry.EXPAND_SZ:
		v.Str, _, err = k.GetStringValue(name)
	case registry.MULTI_SZ:
		v.Strs, _, err = k.GetStringsValue(name)
	case registry.DWORD, registry.QWORD:
		v.Int, _, err = k.GetIntegerValue(name)
	default:
		v.Bin = buf
	}
	if err != nil {
		v.Bin = buf
	}
	return v, nil
}

func (s sysRegistry) Get(root Root, path, name string) (Value, error) {
	k, err := s.open(root, path, registry.QUERY_VALUE)
	if err != nil {
		return Value{}, err
	}
	defer k.Close()
	return readValue(k, name)
}

func (s sysRegistry) Exists(root Root, path string) bool {
	k, err := s.open(root, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func (s sysRegistry) CreateKey(root Root, path string) error {
	k, _, err := registry.CreateKey(hkey(root), path, registry.ALL_ACCESS|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	return k.Close()
}

func (s sysRegistry) Set(root Root, path string, v Value) error {
	k, _, err := registry.CreateKey(hkey(root), path, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	switch v.Type {
	case RegSZ:
		return k.SetStringValue(v.Name, v.Str)
	case RegExpandSZ:
		return k.SetExpandStringValue(v.Name, v.Str)
	case RegMultiSZ:
		return k.SetStringsValue(v.Name, v.Strs)
	case RegDWORD:
		return k.SetDWordValue(v.Name, uint32(v.Int))
	case RegQWORD:
		return k.SetQWordValue(v.Name, v.Int)
	case RegBinary:
		return k.SetBinaryValue(v.Name, v.Bin)
	}
	return setRaw(k, v)
}

// setRaw écrit une valeur d'un type quelconque à partir de ses octets bruts.
func setRaw(k registry.Key, v Value) error {
	name, err := syscall.UTF16PtrFromString(v.Name)
	if err != nil {
		return err
	}
	var p *byte
	if len(v.Bin) > 0 {
		p = &v.Bin[0]
	}
	r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, uintptr(v.Type), uintptr(unsafe.Pointer(p)), uintptr(len(v.Bin)))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func (s sysRegistry) DeleteValue(root Root, path, name string) error {
	k, err := s.open(root, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return mapErr(k.DeleteValue(name))
}

func (s sysRegistry) DeleteTree(root Root, path string) error {
	path = strings.Trim(path, `\`)
	subs, err := s.Subkeys(root, path)
	if err != nil {
		return err
	}
	for _, sub := range subs {
		if err := s.DeleteTree(root, path+`\`+sub); err != nil {
			return err
		}
	}
	parent, leaf := "", path
	if i := strings.LastIndex(path, `\`); i >= 0 {
		parent, leaf = path[:i], path[i+1:]
	}
	pk, err := s.open(root, parent, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	defer pk.Close()
	return mapErr(registry.DeleteKey(pk, leaf))
}
