package suite

import (
	"os"
	"runtime"
)

// CurrentHost décrit la machine courante (nom, système, architecture, domaine).
func CurrentHost() Host {
	h := Host{OS: osName(), Arch: runtime.GOARCH, Domain: domainName()}
	h.Name, _ = os.Hostname()
	return h
}
