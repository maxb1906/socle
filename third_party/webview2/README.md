# third_party/webview2

Fork allégé de [github.com/wailsapp/go-webview2](https://github.com/wailsapp/go-webview2) v1.0.22 (licence MIT,
voir `LICENSE`), lui-même dérivé de jchv/go-webview2.

Modifications pour Feuillet (aucune pile réseau autorisée, cadrage §5.4) :

- `pkg/edge/ICoreWebView2WebResourceResponse.go` : `net/http.StatusText` remplacé par une fonction locale ;
- `golang.org/x/sys/windows` (qui importe `net`) remplacé par `github.com/maxb1906/socle/v2/winlite` (API Windows minimale sur `syscall`) ;
- variantes « native_webview2loader » (DLL Microsoft embarquée) supprimées : seul le chargeur écrit en Go est conservé ;
- chemins d'import réécrits vers `github.com/maxb1906/socle/v2/third_party/webview2` ;
- fichiers de test supprimés ;
- ajout de `pkg/edge/ready_casse.go` (`Chromium.Ready()`).

Le reste est inchangé. Utilisé uniquement par `pkg/app/edgegui`. Exclu de `go vet`, `golangci-lint` et `go test` (code amont, Windows uniquement).
