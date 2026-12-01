//go:build windows

package discovery

import (
	"encoding/binary"
	"fmt"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetIPNetTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetIpNetTable")

// mibIPNetRow suit MIB_IPNETROW (IPv4).
type mibIPNetRow struct {
	Index       uint32
	PhysAddrLen uint32
	PhysAddr    [8]byte
	Addr        uint32
	Type        uint32
}

func arpTable() ([]ARPEntry, error) {
	var size uint32
	_, _, _ = procGetIPNetTable.Call(0, uintptr(unsafe.Pointer(&size)), 1)
	if size == 0 {
		return nil, nil
	}
	buf := make([]byte, size)
	r, _, _ := procGetIPNetTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1)
	if r != 0 {
		return nil, fmt.Errorf("GetIpNetTable : %d", r)
	}
	n := binary.LittleEndian.Uint32(buf)
	rowSize := unsafe.Sizeof(mibIPNetRow{})
	var out []ARPEntry
	for i := uint32(0); i < n; i++ {
		off := 4 + uintptr(i)*rowSize
		if off+rowSize > uintptr(len(buf)) {
			break
		}
		row := (*mibIPNetRow)(unsafe.Pointer(&buf[off]))
		if row.Type == 2 || row.PhysAddrLen != 6 { // invalide
			continue
		}
		var ip [4]byte
		binary.LittleEndian.PutUint32(ip[:], row.Addr)
		out = append(out, ARPEntry{IP: net.IP(ip[:]).String(), MAC: net.HardwareAddr(row.PhysAddr[:6]).String()})
	}
	return out, nil
}
