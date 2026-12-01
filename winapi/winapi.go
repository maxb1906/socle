// Package winapi regroupe les enveloppes de l'API Windows (via
// golang.org/x/sys/windows et syscalls, sans cgo) partagées par les suites.
// Chaque fonction a une implémentation factice hors Windows pour que le code
// appelant compile et se teste sous Linux.
package winapi

import (
	"errors"
	"strings"
	"unicode/utf16"
)

// ErrNotWindows est renvoyée par les implémentations factices.
var ErrNotWindows = errors.New("fonction disponible uniquement sous Windows")

// SystemInfo décrit le système.
type SystemInfo struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`    // libellé lisible
	Build    string `json:"build"` // 10.0.22631
	User     string `json:"user"`
	Elevated bool   `json:"elevated"`
	Server   bool   `json:"server"`
}

// ParseMultiSZ découpe une valeur REG_MULTI_SZ (UTF-16LE) en chaînes.
func ParseMultiSZ(b []byte) []string {
	if len(b) < 2 {
		return nil
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	var out []string
	start := 0
	for i, c := range u {
		if c == 0 {
			if i == start {
				break
			}
			out = append(out, string(utf16.Decode(u[start:i])))
			start = i + 1
		}
	}
	if start < len(u) && u[len(u)-1] != 0 {
		out = append(out, string(utf16.Decode(u[start:])))
	}
	return out
}

// UTF16BytesToString décode des octets UTF-16LE terminés ou non par zéro.
func UTF16BytesToString(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := uint16(b[i]) | uint16(b[i+1])<<8
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

// ProductName construit le libellé Windows à partir des numéros de version.
func ProductName(major, minor, build uint32, server bool) string {
	switch {
	case major == 10 && !server && build >= 22000:
		return "Windows 11"
	case major == 10 && !server:
		return "Windows 10"
	case major == 10 && server && build >= 26100:
		return "Windows Server 2025"
	case major == 10 && server && build >= 20348:
		return "Windows Server 2022"
	case major == 10 && server && build >= 17763:
		return "Windows Server 2019"
	case major == 10 && server:
		return "Windows Server 2016"
	case major == 6 && minor == 3:
		return strings.TrimSpace("Windows 8.1 " + map[bool]string{true: "/ Server 2012 R2"}[server])
	case major == 6 && minor == 1:
		return "Windows 7"
	}
	return "Windows"
}
