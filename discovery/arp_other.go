//go:build !windows

package discovery

import (
	"os"
	"strings"
)

func arpTable() ([]ARPEntry, error) {
	b, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return nil, err
	}
	return parseProcARP(string(b)), nil
}

func parseProcARP(s string) []ARPEntry {
	var out []ARPEntry
	for i, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if i == 0 || len(f) < 4 || f[3] == "00:00:00:00:00:00" {
			continue
		}
		out = append(out, ARPEntry{IP: f[0], MAC: f[3]})
	}
	return out
}
