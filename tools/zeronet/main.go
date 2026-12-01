// Commande zeronet garantit que l'arbre de dépendances de Feuillet ne
// contient aucune pile réseau (cadrage §5.4) : ni "net", ni "net/…", ni
// golang.org/x/net, ni crypto/tls. Contrôlé pour Windows et Linux, amd64 et arm64.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var targets = []string{"./feuillet/...", "./pkg/report", "./pkg/safety", "./pkg/i18n", "./pkg/app", "./pkg/uikit", "./pkg/app/edgegui", "./pkg/winapi", "./pkg/winlite/...", "./third_party/webview2/..."}

func forbidden(p string) bool {
	return p == "net" || strings.HasPrefix(p, "net/") || strings.HasPrefix(p, "golang.org/x/net") ||
		p == "crypto/tls" || p == "crypto/x509" || strings.HasPrefix(p, "golang.org/x/sys/windows") || strings.HasPrefix(p, "github.com/wailsapp/wails")
}

func main() {
	failed := false
	for _, goos := range []string{"windows", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			args := append([]string{"list", "-deps", "-tags", "desktop,production"}, targets...)
			cmd := exec.Command("go", args...)
			cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=0")
			out, err := cmd.Output()
			if err != nil {
				fmt.Fprintf(os.Stderr, "go list (%s/%s) : %v\n", goos, arch, err)
				os.Exit(2)
			}
			for _, p := range strings.Fields(string(out)) {
				if forbidden(p) {
					fmt.Fprintf(os.Stderr, "✗ %s/%s : paquet réseau interdit dans Feuillet : %s\n", goos, arch, p)
					who := exec.Command("go", "list", "-f", `{{.ImportPath}}: {{join .Imports " "}}`, "-deps", targets[0])
					who.Env = cmd.Env
					o, _ := who.Output()
					for _, l := range strings.Split(string(o), "\n") {
						if strings.Contains(" "+l+" ", " "+p+" ") {
							fmt.Fprintf(os.Stderr, "   importé par %s\n", strings.SplitN(l, ":", 2)[0])
						}
					}
					failed = true
				}
			}
		}
	}
	if failed {
		os.Exit(1)
	}
	fmt.Println("✓ Feuillet : aucun paquet réseau (net, net/*, x/net, crypto/tls, crypto/x509, wails) dans l'arbre de dépendances")
}
