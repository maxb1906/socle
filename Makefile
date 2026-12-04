# Socle v2 — module partagé des suites Géomètre, Casse et Établi (Go pur, sans CGO).
# third_party/ : fork WebView2 propre à Windows, exclu des commandes Linux.

PKGS     = $$(go list ./... | grep -v /third_party/)
LINTDIRS = $$(go list -f '{{.Dir}}' ./... | grep -v /third_party/ | sed "s|^$$PWD|.|")

.PHONY: all test vet fmt fmt-check lint zeronet windows constats

all: fmt-check vet test lint zeronet windows

test:
	CGO_ENABLED=1 go test -race $(PKGS)

vet:
	go vet $(PKGS)
	GOOS=windows GOARCH=amd64 go vet -tags desktop,production $(PKGS)
	GOOS=windows GOARCH=arm64 go vet -tags desktop,production $(PKGS)

lint:
	golangci-lint run $(LINTDIRS)
	GOOS=windows golangci-lint run --build-tags desktop,production $(LINTDIRS)

# Paquets importés par Feuillet : aucune pile réseau.
zeronet:
	go run ./tools/zeronet

# Tous les paquets (fork WebView2 compris) compilent pour Windows.
windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags desktop,production ./...
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -tags desktop,production ./...

fmt:
	gofmt -w $$(go list -f '{{.Dir}}' ./... | grep -v /third_party/)

fmt-check:
	@out=$$(gofmt -l $$(go list -f '{{.Dir}}' ./... | grep -v /third_party/)); if [ -n "$$out" ]; then echo "Fichiers non formatés :"; echo "$$out"; exit 1; fi

# Pages de référence des constats (site statique, hors ligne) : dist/constats.
constats:
	go run ./tools/refconstats -out dist/constats -catalogues referentiel/constats $(CATALOGUES)
