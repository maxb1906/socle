// Commande zeronet garantit que les paquets du socle importés par Feuillet
// (produit « zéro réseau ») ne contiennent aucune pile réseau : ni "net", ni
// "net/…", ni golang.org/x/net, ni crypto/tls, ni crypto/x509, ni
// golang.org/x/sys/windows (qui importe net), ni Wails. Contrôlé pour Windows
// et Linux, amd64 et arm64. Feuillet exécute le même contrôle sur son propre
// arbre (dépôt feuillet).
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Paquets du socle autorisés dans l'arbre de Feuillet.
var targets = []string{"./report", "./safety", "./i18n", "./app", "./uikit", "./app/edgegui", "./winapi", "./winlite/...",
	"./third_party/webview2/...", "./suite", "./buildinfo", "./datadir", "./detect", "./crash"}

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
					fmt.Fprintf(os.Stderr, "✗ %s/%s : paquet réseau interdit (arbre de Feuillet) : %s\n", goos, arch, p)
					who := exec.Command("go", append([]string{"list", "-f", `{{.ImportPath}}: {{join .Imports " "}}`, "-deps"}, targets...)...)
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
	fmt.Println("✓ socle (paquets de Feuillet) : aucun paquet réseau (net, net/*, x/net, crypto/tls, crypto/x509, x/sys/windows, wails)")
}
