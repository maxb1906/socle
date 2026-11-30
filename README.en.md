# Socle

Shared Go module for the tools of the **Géomètre** suite (Arpent, Aplomb, Jalon, Relevé, Cadastre, Rodage, Tamis, Scellé, Trousseau) and for the [Géomètre](https://github.com/maxb1906/geometre) console.

[Version française](README.md)

| Package | Purpose |
|---|---|
| [`suite`](suite) | The "suite" contract v1: manifest (`suite info --json`), execution (`suite run`), NDJSON events, `result.json` envelope, JSON schemas, exit codes. `suite.Main` does all the shared work; a tool only provides its manifest and its `Run` function. |
| [`suite/conformance`](suite/conformance) | Conformance kit run in CI by every tool (and by Géomètre); also as a command: [`cmd/suitecheck`](cmd/suitecheck). |
| [`i18n`](i18n) | FR/EN JSON translation catalogs (previously copied between repositories). |
| [`config`](config) | Common `config.yaml` shape (technician, languages, issuer) and its propagation into each tool's configuration. |
| [`journal`](journal) | SHA-256 hash-chained action log (same principle as Scellé). |

**The contract and the suite conventions are described in [CONTRACT.md](CONTRACT.md) (French).** In short: `suite run` never opens a window, streams NDJSON events on stdout, writes only under `--out` and `--data`, honours `--deadline`, writes `result.json`, and exits with 0 (OK), 1 (warnings), 2 (critical), 3 (usage or execution error) or 4 (interrupted).

## Usage

```sh
go get github.com/maxb1906/socle@latest
go run github.com/maxb1906/socle/cmd/suitecheck@latest -tool aplomb -- ./aplomb.exe
```

## Development

```sh
make all     # gofmt, vet (Linux and Windows), tests with the race detector
```

Pure Go, no CGO; dependencies: `golang.org/x/sys` (Windows) and `gopkg.in/yaml.v3`.

## License

[GPL-3.0](LICENSE).
