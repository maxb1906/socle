# Socle — module partagé de la suite (Go pur, sans CGO).

.PHONY: all test vet fmt fmt-check

all: fmt-check vet test

test:
	CGO_ENABLED=1 go test -race ./...

vet:
	go vet ./...
	GOOS=windows go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "Fichiers non formatés :"; echo "$$out"; exit 1; fi
