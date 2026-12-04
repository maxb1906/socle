//go:build windows

package secret

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var entropy = []byte("socle/console/psa")

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func out(d *windows.DataBlob) []byte {
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(d.Data))) }()
	return append([]byte(nil), unsafe.Slice(d.Data, d.Size)...)
}

func protect(plain []byte) ([]byte, error) {
	var d windows.DataBlob
	if err := windows.CryptProtectData(blob(plain), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &d); err != nil {
		return nil, err
	}
	return out(&d), nil
}

func unprotect(enc []byte) ([]byte, error) {
	var d windows.DataBlob
	if err := windows.CryptUnprotectData(blob(enc), nil, blob(entropy), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &d); err != nil {
		return nil, err
	}
	return out(&d), nil
}
