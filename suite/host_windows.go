//go:build windows

package suite

import (
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/winlite/registry"
)

// osName renvoie par exemple « Windows 11 Pro 24H2 (26100) ».
func osName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer func() { _ = k.Close() }()
	name, _, _ := k.GetStringValue("ProductName")
	build, _, _ := k.GetStringValue("CurrentBuildNumber")
	disp, _, _ := k.GetStringValue("DisplayVersion")
	if n, err := strconv.Atoi(build); err == nil && n >= 22000 {
		// ProductName dit encore « Windows 10 » sur Windows 11.
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	out := strings.TrimSpace(name + " " + disp)
	if build != "" {
		out += " (" + build + ")"
	}
	if out == "" {
		return "Windows"
	}
	return out
}

// domainName renvoie le domaine DNS de la machine ("" hors domaine).
func domainName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer func() { _ = k.Close() }()
	d, _, _ := k.GetStringValue("Domain")
	return d
}
